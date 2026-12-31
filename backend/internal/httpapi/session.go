package httpapi

import (
	"errors"
	"net/http"
	"time"

	"shopsphere/internal/auth"
)

const refreshCookie = "refresh_token"

// setRefreshCookie gives the browser the refresh token. maxAge -1 deletes it.
func setRefreshCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    value,
		Path:     "/api/v1/auth", // not sent to any other endpoint
		MaxAge:   maxAge,
		HttpOnly: true, // JavaScript cannot read it
		Secure:   true, // HTTPS only (browsers also allow it on localhost)
		SameSite: http.SameSiteStrictMode,
	})
}

func cookieValue(r *http.Request) string {
	c, err := r.Cookie(refreshCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// writeSession sends a new access token in the body and the refresh token in a cookie.
func (h *Handler) writeSession(w http.ResponseWriter, s auth.Session) {
	// A token must not be kept by any cache on the way.
	w.Header().Set("Cache-Control", "no-store")
	setRefreshCookie(w, s.RefreshToken, int(time.Until(s.ExpiresAt).Seconds()))
	h.writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: s.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(auth.AccessTokenLifetime.Seconds()),
		User:        userResponse{ID: s.User.ID, Email: s.User.Email, Role: s.User.Role},
	})
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	session, err := h.accounts.Refresh(r.Context(), cookieValue(r))
	switch {
	case errors.Is(err, auth.ErrRefreshRace):
		// No Set-Cookie here: it could erase the cookie the winner just got.
		h.writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	case errors.Is(err, auth.ErrSessionInvalid):
		h.writeJSON(w, http.StatusUnauthorized, errorResponse{Error: err.Error()})
	case err != nil:
		h.logger.Error("refresh", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	default:
		h.writeSession(w, session)
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.accounts.Logout(r.Context(), cookieValue(r)); err != nil {
		// Keep the cookie, so the browser can try again.
		h.logger.Error("logout", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
		return
	}
	setRefreshCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
