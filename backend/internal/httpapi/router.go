// Package httpapi holds the HTTP routes, handlers and middleware.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const (
	requestTimeout = 5 * time.Second
	readyTimeout   = 2 * time.Second
)

// Pinger reports whether a dependency answers. *pgxpool.Pool is one.
type Pinger interface {
	Ping(ctx context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

type versionResponse struct {
	Version string `json:"version"`
}

// Handler holds what the handlers depend on.
type Handler struct {
	logger    *slog.Logger
	version   string
	db        Pinger
	accounts  Accounts
	catalog   Catalog
	admin     CatalogAdmin
	inventory Inventory
	// Web pages that may use the refresh cookie.
	allowedOrigins []string
}

// Options is everything the router depends on. Named fields are easier to read
// than a long list of parameters.
type Options struct {
	Logger         *slog.Logger
	Version        string
	DB             Pinger
	Accounts       Accounts
	Catalog        Catalog
	Admin          CatalogAdmin
	Inventory      Inventory
	AllowedOrigins []string
}

// NewRouter returns the handler for every route of the API.
func NewRouter(o Options) http.Handler {
	h := &Handler{logger: o.Logger, version: o.Version, db: o.DB, accounts: o.Accounts,
		catalog: o.Catalog, admin: o.Admin, inventory: o.Inventory, allowedOrigins: o.AllowedOrigins}

	r := chi.NewRouter()
	// Order matters: the first middleware is the outermost one.
	r.Use(middleware.RequestID)
	r.Use(requestLogger(o.Logger))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(requestTimeout))

	r.Get("/healthz", h.health)
	r.Get("/readyz", h.ready)
	r.Get("/version", h.showVersion)
	r.Get("/api/v1/products", h.listProducts)
	r.Get("/api/v1/products/{slug}", h.getProduct)
	r.Get("/api/v1/categories", h.listCategories)
	r.Post("/api/v1/auth/register", h.register)
	// Endpoints that need an access token.
	r.Group(func(r chi.Router) {
		r.Use(h.requireAuth)
		r.Get("/api/v1/me", h.me)
		r.Post("/api/v1/auth/password", h.changePassword)
		r.Post("/api/v1/auth/logout-all", h.logoutAll)

		r.Route("/api/v1/admin", func(r chi.Router) {
			r.Use(h.requireRole("admin"))
			r.Get("/ping", h.adminPing)
			r.Post("/products", h.adminCreateProduct)
			r.Get("/products/{id}", h.adminGetProduct)
			r.Patch("/products/{id}", h.adminUpdateProduct)
			r.Post("/products/{id}/skus", h.adminCreateSKU)
			r.Patch("/skus/{id}", h.adminUpdateSKU)
			r.Post("/skus/{id}/stock", h.adminAdjustStock)
		})
	})

	// Endpoints that set or use the refresh cookie.
	r.Group(func(r chi.Router) {
		r.Use(h.requireSameSite)
		r.Post("/api/v1/auth/login", h.login)
		r.Post("/api/v1/auth/refresh", h.refresh)
		r.Post("/api/v1/auth/logout", h.logout)
	})

	return r
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// ready says whether the API can do real work, which needs the database.
func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		// The details go to the log, not to the caller.
		h.logger.Error("database ping", "error", err)
		h.writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
		return
	}
	h.writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (h *Handler) showVersion(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, http.StatusOK, versionResponse{Version: h.version})
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		// The status is already sent, so logging is all that is left.
		h.logger.Error("write json", "error", err)
	}
}
