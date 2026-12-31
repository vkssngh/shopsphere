package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shopsphere/internal/auth"
)

const testOrigin = "http://localhost:15173"

func testOptions(accounts Accounts) Options {
	return Options{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version:        "test",
		DB:             fakeDB{},
		Accounts:       accounts,
		Catalog:        fakeCatalog{},
		AllowedOrigins: []string{testOrigin},
	}
}

func testRouter(accounts Accounts) http.Handler { return NewRouter(testOptions(accounts)) }

// browserPost is what our own web page would send.
func browserPost(path, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testOrigin)
	req.Header.Set(csrfHeader, "1")
	return req
}

func TestCSRFProtection(t *testing.T) {
	router := testRouter(fakeAccounts{})

	for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/refresh", "/api/v1/auth/logout"} {
		for name, change := range map[string]func(http.Header){
			"other origin": func(h http.Header) { h.Set("Origin", "https://evil.example") },
			"no origin":    func(h http.Header) { h.Del("Origin") },
			"no header":    func(h http.Header) { h.Del(csrfHeader) },
			"form post":    func(h http.Header) { h.Set("Content-Type", "text/plain") },
		} {
			req := browserPost(path, `{}`)
			change(req.Header)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			want := http.StatusForbidden // A6
			if name == "form post" {
				want = http.StatusUnsupportedMediaType
			}
			if rec.Code != want || rec.Header().Get("Set-Cookie") != "" {
				t.Errorf("%s %s: status %d, cookie %q", path, name, rec.Code, rec.Header().Get("Set-Cookie"))
			}
		}
	}
}

func TestRefreshAndLogoutCookies(t *testing.T) {
	tests := []struct {
		path       string
		err        error
		wantStatus int
		wantCookie []string // parts of Set-Cookie; nil means no cookie at all
	}{
		{"refresh", nil, http.StatusOK,
			[]string{"refresh_token=new-token", "Path=/api/v1/auth", "HttpOnly", "Secure", "SameSite=Strict"}},
		{"refresh", auth.ErrRefreshRace, http.StatusConflict, nil},
		{"refresh", auth.ErrSessionInvalid, http.StatusUnauthorized, nil},
		{"logout", nil, http.StatusNoContent, []string{"refresh_token=;", "Max-Age=0"}},
	}

	for _, tt := range tests {
		rec := httptest.NewRecorder()
		testRouter(fakeAccounts{err: tt.err}).ServeHTTP(rec, browserPost("/api/v1/auth/"+tt.path, ""))

		cookie := rec.Header().Get("Set-Cookie")
		if rec.Code != tt.wantStatus {
			t.Errorf("%s %v: status %d, want %d", tt.path, tt.err, rec.Code, tt.wantStatus)
		}
		if tt.wantCookie == nil && cookie != "" {
			t.Errorf("%s %v: unexpected cookie %q", tt.path, tt.err, cookie)
		}
		for _, part := range tt.wantCookie {
			if !strings.Contains(cookie, part) {
				t.Errorf("%s: cookie %q lacks %q", tt.path, cookie, part)
			}
		}
		if strings.Contains(rec.Body.String(), "new-token") {
			t.Error("the refresh token is in the body, where JavaScript can read it")
		}
	}
}
