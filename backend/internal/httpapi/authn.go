package httpapi

import (
	"context"
	"net/http"
	"strings"

	"shopsphere/internal/auth"
)

// claimsKey is a private type, so no other package can overwrite the value.
type claimsKey struct{}

// requireAuth lets a request through only with a valid access token, and puts
// the token's claims into the request context.
func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if ok {
			claims, err := h.accounts.Authenticate(token)
			if err == nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims)))
				return
			}
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		h.writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "login required"})
	})
}

// requireRole must be used after requireAuth. The role comes from the token, so
// a change takes up to 15 minutes. Sensitive actions must check the database.
func (h *Handler) requireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if claimsFrom(r.Context()).Role != role {
				h.writeJSON(w, http.StatusForbidden, errorResponse{Error: "not allowed"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// claimsFrom returns the claims that requireAuth stored.
func claimsFrom(ctx context.Context) auth.Claims {
	claims, _ := ctx.Value(claimsKey{}).(auth.Claims)
	return claims
}
