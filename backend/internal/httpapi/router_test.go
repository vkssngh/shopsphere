package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeDB stands in for the connection pool.
type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestReadyWhenDatabaseIsDown(t *testing.T) {
	options := testOptions(fakeAccounts{})
	options.DB = fakeDB{err: errors.New("secret detail")}
	router := NewRouter(options)

	for path, want := range map[string]int{"/readyz": http.StatusServiceUnavailable, "/healthz": http.StatusOK} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != want {
			t.Errorf("%s status = %d, want %d", path, rec.Code, want)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("%s leaks the error: %s", path, rec.Body.String())
		}
	}
}

func TestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"health is ok", http.MethodGet, "/healthz", http.StatusOK, `{"status":"ok"}`},
		{"ready", http.MethodGet, "/readyz", http.StatusOK, `{"status":"ok"}`},
		{"version", http.MethodGet, "/version", http.StatusOK, `{"version":"1.2.3"}`},
		{"wrong method", http.MethodPost, "/version", http.StatusMethodNotAllowed, ""},
		{"unknown path", http.MethodGet, "/nope", http.StatusNotFound, "404 page not found"},
	}

	options := testOptions(fakeAccounts{})
	options.Version = "1.2.3"
	router := NewRouter(options)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
		})
	}
}
