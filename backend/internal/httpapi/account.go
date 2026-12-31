package httpapi

import (
	"errors"
	"net/http"

	"shopsphere/internal/auth"
)

type passwordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	// The user ID comes from the signed token, never from the request.
	user, err := h.accounts.Me(r.Context(), claimsFrom(r.Context()).Subject)
	if err != nil {
		h.writeAccountError(w, "me", err)
		return
	}
	h.writeJSON(w, http.StatusOK, userResponse{ID: user.ID, Email: user.Email, Role: user.Role})
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if status, msg := readJSON(w, r, &req); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: msg})
		return
	}
	err := h.accounts.ChangePassword(r.Context(), claimsFrom(r.Context()).Subject, req.CurrentPassword, req.NewPassword)
	if err != nil {
		h.writeAccountError(w, "change password", err)
		return
	}
	setRefreshCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := h.accounts.LogoutAll(r.Context(), claimsFrom(r.Context()).Subject); err != nil {
		h.writeAccountError(w, "logout all", err)
		return
	}
	setRefreshCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// adminPing exists only to show the role check until real admin APIs arrive.
func (h *Handler) adminPing(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (h *Handler) writeAccountError(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, auth.ErrSessionInvalid):
		h.writeJSON(w, http.StatusUnauthorized, errorResponse{Error: err.Error()})
	// Not 401: the client would think its access token expired.
	case errors.Is(err, auth.ErrWrongPassword), errors.Is(err, auth.ErrInvalidPassword):
		h.writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error()})
	default:
		h.logger.Error(what, "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	}
}
