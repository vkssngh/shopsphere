package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shopsphere/internal/catalog"
	"shopsphere/internal/inventory"
)

type fakeAdmin struct{ err error }

func (f fakeAdmin) Product(context.Context, string) (catalog.AdminProduct, error) {
	return catalog.AdminProduct{}, f.err
}
func (f fakeAdmin) CreateProduct(context.Context, catalog.NewProduct) (catalog.AdminProduct, error) {
	return catalog.AdminProduct{}, f.err
}
func (f fakeAdmin) UpdateProduct(context.Context, string, catalog.ProductChange) (catalog.AdminProduct, error) {
	return catalog.AdminProduct{}, f.err
}
func (f fakeAdmin) CreateSKU(context.Context, string, catalog.NewSKU) (catalog.AdminProduct, error) {
	return catalog.AdminProduct{}, f.err
}
func (f fakeAdmin) UpdateSKU(context.Context, string, catalog.SKUChange) (catalog.AdminProduct, error) {
	return catalog.AdminProduct{}, f.err
}
func (f fakeAdmin) Adjust(context.Context, inventory.Adjustment) (inventory.Stock, error) {
	return inventory.Stock{}, f.err
}

func TestAdminCatalogEndpoints(t *testing.T) {
	routes := []struct{ method, path, body string }{
		{"GET", "/api/v1/admin/products/x", ""},
		{"POST", "/api/v1/admin/products", `{}`},
		{"PATCH", "/api/v1/admin/products/x", `{}`},
		{"POST", "/api/v1/admin/products/x/skus", `{}`},
		{"PATCH", "/api/v1/admin/skus/x", `{}`},
		{"POST", "/api/v1/admin/skus/x/stock", `{}`},
	}
	serve := func(method, path, body, token string, err error) *httptest.ResponseRecorder {
		options := testOptions(fakeAccounts{})
		options.Admin, options.Inventory = fakeAdmin{err}, fakeAdmin{err}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		NewRouter(options).ServeHTTP(rec, req)
		return rec
	}

	// The important one: no route is open to guests or customers.
	for _, r := range routes {
		for token, want := range map[string]int{"": http.StatusUnauthorized, "customer": http.StatusForbidden} {
			if rec := serve(r.method, r.path, r.body, token, nil); rec.Code != want {
				t.Errorf("%s %s as %q: %d, want %d", r.method, r.path, token, rec.Code, want)
			}
		}
	}

	tests := []struct {
		route      int
		body       string
		err        error
		wantStatus int
	}{
		{0, "", nil, http.StatusOK},
		{1, `{}`, nil, http.StatusCreated},
		{1, `{}`, catalog.InvalidError("name: bad"), http.StatusUnprocessableEntity},
		{1, `{}`, catalog.ErrDuplicate, http.StatusConflict},
		{2, `{}`, catalog.ErrProductNotFound, http.StatusNotFound},
		{2, `{"slug":"new"}`, nil, http.StatusBadRequest}, // the slug cannot be changed
		{3, `{"price_paise":499.99}`, nil, http.StatusBadRequest},
		{4, `{}`, catalog.ErrSKUNotFound, http.StatusNotFound},
		{4, `{}`, errors.New("secret detail"), http.StatusInternalServerError},
		{5, `{}`, nil, http.StatusOK},
		{5, `{}`, inventory.ErrInvalidKey, http.StatusBadRequest},
		{5, `{}`, inventory.ErrRequestReused, http.StatusConflict},
		{5, `{}`, inventory.ErrStockLimit, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		r := routes[tt.route]
		rec := serve(r.method, r.path, tt.body, "admin", tt.err)
		if rec.Code != tt.wantStatus || strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("%s %s %s: got %d %s, want %d", r.method, r.path, tt.body, rec.Code, rec.Body, tt.wantStatus)
		}
	}
}
