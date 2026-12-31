package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"shopsphere/internal/auth"
)

const maxBodyBytes = 4 << 10 // 4 KiB

// Accounts is what the auth handlers need. *auth.Service is one.
type Accounts interface {
	Register(ctx context.Context, email, password string) (auth.User, error)
	Login(ctx context.Context, email, password string) (auth.Session, error)
	Refresh(ctx context.Context, refreshToken string) (auth.Session, error)
	Logout(ctx context.Context, refreshToken string) error
	Authenticate(accessToken string) (auth.Claims, error)
	Me(ctx context.Context, userID string) (auth.User, error)
	ChangePassword(ctx context.Context, userID, current, next string) error
	LogoutAll(ctx context.Context, userID string) error
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type loginResponse struct {
	AccessToken string       `json:"access_token"`
	TokenType   string       `json:"token_type"`
	ExpiresIn   int          `json:"expires_in"` // seconds
	User        userResponse `json:"user"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if status, msg := readJSON(w, r, &req); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: msg})
		return
	}

	user, err := h.accounts.Register(r.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidEmail), errors.Is(err, auth.ErrInvalidPassword):
		h.writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error()})
	case errors.Is(err, auth.ErrEmailTaken):
		h.writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	case err != nil:
		// Never log the request body: it holds the password.
		h.logger.Error("register", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	default:
		h.writeJSON(w, http.StatusCreated, userResponse{ID: user.ID, Email: user.Email, Role: user.Role})
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if status, msg := readJSON(w, r, &req); status != 0 {
		h.writeJSON(w, status, errorResponse{Error: msg})
		return
	}

	session, err := h.accounts.Login(r.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		h.writeJSON(w, http.StatusUnauthorized, errorResponse{Error: err.Error()})
	case err != nil:
		h.logger.Error("login", "error", err)
		h.writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	default:
		h.writeSession(w, session)
	}
}

// readJSON fills dst from the body. A status of 0 means it worked.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) (int, string) {
	return readJSONLimit(w, r, dst, maxBodyBytes)
}

// readJSONLimit is readJSON for a body of at most limit bytes.
func readJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) (int, string) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return http.StatusUnsupportedMediaType, "Content-Type must be application/json"
	}

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields() // for example "role": "admin"
	if err := dec.Decode(dst); err != nil {
		return http.StatusBadRequest, "invalid JSON body"
	}
	// Nothing may follow the object.
	if _, err := dec.Token(); err != io.EOF {
		return http.StatusBadRequest, "invalid JSON body"
	}
	return 0, ""
}
