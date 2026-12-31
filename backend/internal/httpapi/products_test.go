package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shopsphere/internal/catalog"
)

type fakeCatalog struct {
	got *catalog.Query
	err error
}

func (f fakeCatalog) List(_ context.Context, q catalog.Query) (catalog.Page, error) {
	if f.got != nil {
		*f.got = q
	}
	return catalog.Page{}, f.err
}

func TestListProductsEndpoint(t *testing.T) {
	var got catalog.Query
	tests := []struct {
		url        string
		err        error
		wantStatus int
		wantBody   string
		wantQuery  catalog.Query
	}{
		{"/api/v1/products", nil, http.StatusOK, `{"items":[]}`, catalog.Query{Limit: 20}},
		{"/api/v1/products?category=phones&limit=5&cursor=abc", nil, http.StatusOK, `{"items":[]}`,
			catalog.Query{Category: "phones", Cursor: "abc", Limit: 5}},
		{"/api/v1/products?q=red+mug&sort=price_asc&min_price_paise=100&max_price_paise=900&in_stock=true", nil, http.StatusOK, `{"items":[]}`,
			catalog.Query{Text: "red mug", Sort: "price_asc", MinPrice: 100, MaxPrice: 900, InStock: true, Limit: 20}},
		{"/api/v1/products?in_stock=maybe", nil, http.StatusBadRequest, "in_stock", catalog.Query{}},
		{"/api/v1/products?min_price_paise=abc", catalog.ErrInvalidQuery, http.StatusBadRequest, "invalid", catalog.Query{MinPrice: -1, Limit: 20}},
		{"/api/v1/products?limit=ten", catalog.ErrInvalidLimit, http.StatusBadRequest, "limit", catalog.Query{Limit: -1}},
		{"/api/v1/products", catalog.ErrCategoryNotFound, http.StatusNotFound, "category", catalog.Query{Limit: 20}},
		{"/api/v1/products", errors.New("secret detail"), http.StatusInternalServerError, "internal error", catalog.Query{Limit: 20}},
	}

	for _, tt := range tests {
		got = catalog.Query{}
		rec := httptest.NewRecorder()
		options := testOptions(fakeAccounts{})
		options.Catalog = fakeCatalog{got: &got, err: tt.err}
		NewRouter(options).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))

		if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("%s: got %d %s", tt.url, rec.Code, rec.Body)
		}
		if got != tt.wantQuery {
			t.Errorf("%s: query = %+v, want %+v", tt.url, got, tt.wantQuery)
		}
	}
}

func (f fakeCatalog) Product(_ context.Context, slug string) (catalog.Detail, error) {
	return catalog.Detail{Slug: slug}, f.err
}

func (f fakeCatalog) Categories(context.Context) ([]*catalog.Category, error) {
	child := &catalog.Category{Name: "Men", Slug: "men"}
	return []*catalog.Category{{Name: "Fashion", Slug: "fashion", Children: []*catalog.Category{child}}}, f.err
}

func TestProductAndCategoryEndpoints(t *testing.T) {
	tests := []struct {
		url        string
		err        error
		wantStatus int
		wantBody   string
	}{
		{"/api/v1/products/red-mug", nil, http.StatusOK, `"slug":"red-mug","brand":"","description":"","breadcrumb":[],"images":[],"skus":[]`},
		{"/api/v1/products/red-mug", catalog.ErrProductNotFound, http.StatusNotFound, "product not found"},
		{"/api/v1/products/red-mug", errors.New("secret detail"), http.StatusInternalServerError, "internal error"},
		{"/api/v1/categories", nil, http.StatusOK, `{"items":[{"name":"Fashion","slug":"fashion","children":[{"name":"Men","slug":"men","children":[]}]}]}`},
		{"/api/v1/categories", errors.New("secret detail"), http.StatusInternalServerError, "internal error"},
	}

	for _, tt := range tests {
		rec := httptest.NewRecorder()
		options := testOptions(fakeAccounts{})
		options.Catalog = fakeCatalog{err: tt.err}
		NewRouter(options).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))

		if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("%s: got %d %s", tt.url, rec.Code, rec.Body)
		}
	}
}
