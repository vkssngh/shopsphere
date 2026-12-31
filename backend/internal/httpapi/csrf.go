package httpapi

import (
	"mime"
	"net/http"
	"slices"
)

// csrfHeader must be on every request that uses or sets the refresh cookie.
// Another website cannot add a custom header without a CORS permission.
const csrfHeader = "X-CSRF-Protection"

// requireSameSite rejects requests that another website could have made the
// browser send (AD-24). SameSite=Strict on the cookie is the first layer.
func (h *Handler) requireSameSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Browsers set Origin themselves; a page cannot fake it.
		if !slices.Contains(h.allowedOrigins, r.Header.Get("Origin")) || r.Header.Get(csrfHeader) == "" {
			h.writeJSON(w, http.StatusForbidden, errorResponse{Error: "request refused"})
			return
		}
		// An HTML form cannot send this content type.
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			h.writeJSON(w, http.StatusUnsupportedMediaType, errorResponse{Error: "Content-Type must be application/json"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
