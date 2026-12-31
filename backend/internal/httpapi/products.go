package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"shopsphere/internal/catalog"

	"github.com/go-chi/chi/v5"
)

// Catalog is what the product handlers need. *catalog.Service is one.
type Catalog interface {
	List(ctx context.Context, q catalog.Query) (catalog.Page, error)
	Product(ctx context.Context, slug string) (catalog.Detail, error)
	Categories(ctx context.Context) ([]*catalog.Category, error)
}

type productResponse struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Brand         string `json:"brand"`
	Category      string `json:"category"`
	MinPricePaise int64  `json:"min_price_paise"`
	InStock       bool   `json:"in_stock"`
}

type productListResponse struct {
	Items      []productResponse `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

// listProducts is public: browsing needs no login.
func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	q := catalog.Query{
		Text: params.Get("q"), Category: params.Get("category"), Sort: params.Get("sort"),
		Cursor: params.Get("cursor"), Limit: catalog.DefaultLimit,
	}
	// A value that cannot be read becomes -1, which the service rejects.
	number := func(name string, fallback int64) int64 {
		raw := params.Get(name)
		if raw == "" {
			return fallback
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return -1
		}
		return n
	}
	q.Limit = int(number("limit", catalog.DefaultLimit))
	q.MinPrice = number("min_price_paise", 0)
	q.MaxPrice = number("max_price_paise", 0)
	switch params.Get("in_stock") {
	case "", "false":
	case "true":
		q.InStock = true
	default:
		h.writeJSON(w, http.StatusBadRequest, errorResponse{Error: "in_stock must be true or false"})
		return
	}

	page, err := h.catalog.List(r.Context(), q)
	switch {
	case errors.Is(err, catalog.ErrInvalidCursor), errors.Is(err, catalog.ErrInvalidLimit), errors.Is(err, catalog.ErrInvalidQuery):
		h.writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case errors.Is(err, catalog.ErrCategoryNotFound):
		h.writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	case err != nil:
		h.logger.Error("list products", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	default:
		// An empty slice is sent as [], a nil slice would be sent as null.
		items := make([]productResponse, 0, len(page.Items))
		for _, p := range page.Items {
			items = append(items, productResponse{
				ID: p.ID, Name: p.Name, Slug: p.Slug, Brand: p.Brand, Category: p.Category,
				MinPricePaise: p.MinPricePaise, InStock: p.InStock,
			})
		}
		h.writeJSON(w, http.StatusOK, productListResponse{Items: items, NextCursor: page.NextCursor})
	}
}

type categoryRefResponse struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type skuResponse struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	PricePaise int64  `json:"price_paise"`
	InStock    bool   `json:"in_stock"`
}

type productDetailResponse struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Slug        string                `json:"slug"`
	Brand       string                `json:"brand"`
	Description string                `json:"description"`
	Breadcrumb  []categoryRefResponse `json:"breadcrumb"`
	Images      []string              `json:"images"`
	SKUs        []skuResponse         `json:"skus"`
}

type categoryResponse struct {
	Name     string             `json:"name"`
	Slug     string             `json:"slug"`
	Children []categoryResponse `json:"children"`
}

type categoryListResponse struct {
	Items []categoryResponse `json:"items"`
}

// getProduct is public.
func (h *Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	d, err := h.catalog.Product(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, catalog.ErrProductNotFound) {
		h.writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
		return
	}
	if err != nil {
		h.logger.Error("get product", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
		return
	}
	// make, so that an empty list is sent as [] and not as null.
	res := productDetailResponse{
		ID: d.ID, Name: d.Name, Slug: d.Slug, Brand: d.Brand, Description: d.Description,
		Breadcrumb: make([]categoryRefResponse, 0, len(d.Breadcrumb)),
		Images:     append(make([]string, 0, len(d.Images)), d.Images...),
		SKUs:       make([]skuResponse, 0, len(d.SKUs)),
	}
	for _, c := range d.Breadcrumb {
		res.Breadcrumb = append(res.Breadcrumb, categoryRefResponse{Name: c.Name, Slug: c.Slug})
	}
	for _, k := range d.SKUs {
		res.SKUs = append(res.SKUs, skuResponse{ID: k.ID, Code: k.Code, Name: k.Name, PricePaise: k.PricePaise, InStock: k.InStock})
	}
	h.writeJSON(w, http.StatusOK, res)
}

// listCategories is public.
func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	tree, err := h.catalog.Categories(r.Context())
	if err != nil {
		h.logger.Error("list categories", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
		return
	}
	h.writeJSON(w, http.StatusOK, categoryListResponse{Items: categoryResponses(tree)})
}

// categoryResponses calls itself, once for each level of the tree.
func categoryResponses(categories []*catalog.Category) []categoryResponse {
	res := make([]categoryResponse, 0, len(categories))
	for _, c := range categories {
		res = append(res, categoryResponse{Name: c.Name, Slug: c.Slug, Children: categoryResponses(c.Children)})
	}
	return res
}
