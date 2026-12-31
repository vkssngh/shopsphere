package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"shopsphere/internal/auth"
)

type fakeAccounts struct{ err error }

func (f fakeAccounts) Register(_ context.Context, email, _ string) (auth.User, error) {
	return auth.User{ID: "u1", Email: email, Role: "customer"}, f.err
}

func (f fakeAccounts) Login(_ context.Context, email, _ string) (auth.Session, error) {
	if f.err != nil {
		return auth.Session{}, f.err
	}
	return auth.Session{User: auth.User{ID: "u1", Email: email}, AccessToken: "token-abc",
		RefreshToken: "new-token", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (f fakeAccounts) Refresh(ctx context.Context, _ string) (auth.Session, error) {
	return f.Login(ctx, "a@example.com", "")
}

func (f fakeAccounts) Logout(context.Context, string) error { return f.err }

// Authenticate accepts the "tokens" customer and admin.
func (f fakeAccounts) Authenticate(token string) (auth.Claims, error) {
	if token != "customer" && token != "admin" {
		return auth.Claims{}, auth.ErrInvalidToken
	}
	return auth.Claims{Role: token}, nil
}

func (f fakeAccounts) Me(context.Context, string) (auth.User, error) {
	return auth.User{ID: "u1"}, f.err
}

func (f fakeAccounts) ChangePassword(context.Context, string, string, string) error { return f.err }

func (f fakeAccounts) LogoutAll(context.Context, string) error { return f.err }

func TestLoginEndpoint(t *testing.T) {
	for _, tt := range []struct {
		err        error
		wantStatus int
		wantBody   string
	}{
		{nil, http.StatusOK, `"access_token":"token-abc","token_type":"Bearer","expires_in":900`},
		{auth.ErrInvalidCredentials, http.StatusUnauthorized, `invalid email or password`},
		{errors.New("secret detail"), http.StatusInternalServerError, `internal error`},
	} {
		router := testRouter(fakeAccounts{err: tt.err})
		req := browserPost("/api/v1/auth/login", `{"email":"a@example.com","password":"12345678"}`)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("err %v: got %d %s", tt.err, rec.Code, rec.Body)
		}
		if tt.err == nil && rec.Header().Get("Cache-Control") != "no-store" {
			t.Error("token response may be cached")
		}
	}
}

func TestRegisterEndpoint(t *testing.T) {
	const good = `{"email":"a@example.com","password":"12345678"}`
	const jsonType = "application/json"

	tests := []struct {
		name, contentType, body string
		err                     error
		wantStatus              int
	}{
		{"created", jsonType, good, nil, http.StatusCreated},
		{"taken", jsonType, good, auth.ErrEmailTaken, http.StatusConflict},
		{"invalid email", jsonType, good, auth.ErrInvalidEmail, http.StatusUnprocessableEntity},
		{"database error", jsonType, good, errors.New("secret detail"), http.StatusInternalServerError},
		{"form post", "application/x-www-form-urlencoded", good, nil, http.StatusUnsupportedMediaType},
		{"broken json", jsonType, `{`, nil, http.StatusBadRequest},
		{"extra field", jsonType, `{"email":"a@b.com","password":"12345678","role":"admin"}`, nil, http.StatusBadRequest},
		{"two objects", jsonType, good + good, nil, http.StatusBadRequest},
		{"too large", jsonType, `{"email":"` + strings.Repeat("a", 5000) + `"}`, nil, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := testRouter(fakeAccounts{err: tt.err})

			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", tt.contentType)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if body := rec.Body.String(); strings.Contains(body, "secret") || strings.Contains(body, "12345678") {
				t.Errorf("response leaks data: %s", body)
			}
		})
	}
}
