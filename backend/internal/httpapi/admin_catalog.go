package httpapi

import (
	"context"
	"errors"
	"net/http"

	"shopsphere/internal/catalog"
	"shopsphere/internal/inventory"

	"github.com/go-chi/chi/v5"
)

// A description may be 5000 characters, more than other bodies.
const maxProductBodyBytes = 32 << 10

// CatalogAdmin is what the admin handlers need. *catalog.Admin is one.
type CatalogAdmin interface {
	Product(ctx context.Context, id string) (catalog.AdminProduct, error)
	CreateProduct(ctx context.Context, p catalog.NewProduct) (catalog.AdminProduct, error)
	UpdateProduct(ctx context.Context, id string, c catalog.ProductChange) (catalog.AdminProduct, error)
	CreateSKU(ctx context.Context, productID string, k catalog.NewSKU) (catalog.AdminProduct, error)
	UpdateSKU(ctx context.Context, skuID string, c catalog.SKUChange) (catalog.AdminProduct, error)
}

// Inventory changes stock. *inventory.Service is one.
type Inventory interface {
	Adjust(ctx context.Context, a inventory.Adjustment) (inventory.Stock, error)
}

type adminSKUResponse struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	PricePaise int64  `json:"price_paise"`
	IsActive   bool   `json:"is_active"`
	OnHand     int    `json:"on_hand"`
	Reserved   int    `json:"reserved"`
}

type adminProductResponse struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Slug        string             `json:"slug"`
	Brand       string             `json:"brand"`
	Description string             `json:"description"`
	Category    string             `json:"category"`
	TaxClass    string             `json:"tax_class"`
	IsActive    bool               `json:"is_active"`
	SKUs        []adminSKUResponse `json:"skus"`
}

type stockResponse struct {
	SKUID    string `json:"sku_id"`
	OnHand   int    `json:"on_hand"`
	Reserved int    `json:"reserved"`
	Replayed bool   `json:"replayed"`
}

func (h *Handler) adminGetProduct(w http.ResponseWriter, r *http.Request) {
	p, err := h.admin.Product(r.Context(), chi.URLParam(r, "id"))
	h.writeAdminProduct(w, http.StatusOK, p, err)
}

func (h *Handler) adminCreateProduct(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Brand       string `json:"brand"`
		Description string `json:"description"`
		Category    string `json:"category"`
		TaxClass    string `json:"tax_class"`
	}
	if status, message := readJSONLimit(w, r, &body, maxProductBodyBytes); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: message})
		return
	}
	p, err := h.admin.CreateProduct(r.Context(), catalog.NewProduct{
		Name: body.Name, Slug: body.Slug, Brand: body.Brand, Description: body.Description,
		Category: body.Category, TaxClass: body.TaxClass,
	})
	h.writeAdminProduct(w, http.StatusCreated, p, err)
}

func (h *Handler) adminUpdateProduct(w http.ResponseWriter, r *http.Request) {
	// Pointers tell "not sent" (nil) apart from false or "".
	var body struct {
		Name        *string `json:"name"`
		Brand       *string `json:"brand"`
		Description *string `json:"description"`
		Category    *string `json:"category"`
		IsActive    *bool   `json:"is_active"`
	}
	if status, message := readJSONLimit(w, r, &body, maxProductBodyBytes); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: message})
		return
	}
	p, err := h.admin.UpdateProduct(r.Context(), chi.URLParam(r, "id"), catalog.ProductChange{
		Name: body.Name, Brand: body.Brand, Description: body.Description,
		Category: body.Category, IsActive: body.IsActive,
	})
	h.writeAdminProduct(w, http.StatusOK, p, err)
}

func (h *Handler) adminCreateSKU(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code       string `json:"code"`
		Name       string `json:"name"`
		PricePaise int64  `json:"price_paise"` // 499.99 is not an integer: 400
	}
	if status, message := readJSON(w, r, &body); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: message})
		return
	}
	p, err := h.admin.CreateSKU(r.Context(), chi.URLParam(r, "id"),
		catalog.NewSKU{Code: body.Code, Name: body.Name, PricePaise: body.PricePaise})
	h.writeAdminProduct(w, http.StatusCreated, p, err)
}

func (h *Handler) adminUpdateSKU(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       *string `json:"name"`
		PricePaise *int64  `json:"price_paise"`
		IsActive   *bool   `json:"is_active"`
	}
	if status, message := readJSON(w, r, &body); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: message})
		return
	}
	p, err := h.admin.UpdateSKU(r.Context(), chi.URLParam(r, "id"),
		catalog.SKUChange{Name: body.Name, PricePaise: body.PricePaise, IsActive: body.IsActive})
	h.writeAdminProduct(w, http.StatusOK, p, err)
}

func (h *Handler) adminAdjustStock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	if status, message := readJSON(w, r, &body); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: message})
		return
	}
	stock, err := h.inventory.Adjust(r.Context(), inventory.Adjustment{
		SKUID: chi.URLParam(r, "id"), Delta: body.Delta, Reason: body.Reason,
		RequestID: r.Header.Get("Idempotency-Key"),
		ActorID:   claimsFrom(r.Context()).Subject,
	})
	switch {
	case errors.Is(err, inventory.ErrInvalidKey):
		h.writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case errors.Is(err, inventory.ErrSKUNotFound):
		h.writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	case errors.Is(err, inventory.ErrRequestReused):
		h.writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	case errors.Is(err, inventory.ErrInvalidChange), errors.Is(err, inventory.ErrStockLimit):
		h.writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error()})
	case err != nil:
		h.logger.Error("adjust stock", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	default:
		h.writeJSON(w, http.StatusOK, stockResponse{
			SKUID: stock.SKUID, OnHand: stock.OnHand, Reserved: stock.Reserved, Replayed: stock.Replayed,
		})
	}
}

// writeAdminProduct answers every admin request that returns a product.
func (h *Handler) writeAdminProduct(w http.ResponseWriter, status int, p catalog.AdminProduct, err error) {
	var invalid catalog.InvalidError
	switch {
	case errors.As(err, &invalid):
		h.writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: invalid.Error()})
	case errors.Is(err, catalog.ErrProductNotFound), errors.Is(err, catalog.ErrSKUNotFound):
		h.writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	case errors.Is(err, catalog.ErrDuplicate):
		h.writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	case err != nil:
		h.logger.Error("admin catalog", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	default:
		res := adminProductResponse{
			ID: p.ID, Name: p.Name, Slug: p.Slug, Brand: p.Brand, Description: p.Description,
			Category: p.Category, TaxClass: p.TaxClass, IsActive: p.IsActive,
			SKUs: make([]adminSKUResponse, 0, len(p.SKUs)),
		}
		for _, k := range p.SKUs {
			res.SKUs = append(res.SKUs, adminSKUResponse{
				ID: k.ID, Code: k.Code, Name: k.Name, PricePaise: k.PricePaise,
				IsActive: k.IsActive, OnHand: k.OnHand, Reserved: k.Reserved,
			})
		}
		h.writeJSON(w, status, res)
	}
}
