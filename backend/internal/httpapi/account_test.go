package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shopsphere/internal/auth"
)

func TestProtectedRoutes(t *testing.T) {
	const body = `{"current_password":"old-password","new_password":"new-password"}`

	tests := []struct {
		name, method, path, authorization string
		err                               error
		wantStatus                        int
	}{
		{"no token", "GET", "/api/v1/me", "", nil, 401},
		{"not bearer", "GET", "/api/v1/me", "Basic customer", nil, 401},
		{"bad token", "GET", "/api/v1/me", "Bearer nonsense", nil, 401},
		{"me", "GET", "/api/v1/me", "Bearer customer", nil, 200},
		{"disabled account", "GET", "/api/v1/me", "Bearer customer", auth.ErrSessionInvalid, 401},
		{"password without token", "POST", "/api/v1/auth/password", "", nil, 401},
		{"password changed", "POST", "/api/v1/auth/password", "Bearer customer", nil, 204},
		{"wrong password", "POST", "/api/v1/auth/password", "Bearer customer", auth.ErrWrongPassword, 422},
		{"logout all", "POST", "/api/v1/auth/logout-all", "Bearer customer", nil, 204},
		{"logout all without token", "POST", "/api/v1/auth/logout-all", "", nil, 401},
		{"admin as customer", "GET", "/api/v1/admin/ping", "Bearer customer", nil, 403},
		{"admin as admin", "GET", "/api/v1/admin/ping", "Bearer admin", nil, 200},
		{"admin without token", "GET", "/api/v1/admin/ping", "", nil, 401},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", tt.authorization)
			rec := httptest.NewRecorder()

			testRouter(fakeAccounts{err: tt.err}).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantStatus == http.StatusNoContent && !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
				t.Error("the refresh cookie was not cleared")
			}
		})
	}
}
