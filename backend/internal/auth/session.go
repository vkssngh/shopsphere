package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// RefreshGrace is how long a just-rotated token is treated as an honest race
// (two tabs) instead of theft (AD-24).
const RefreshGrace = 10 * time.Second

var (
	// ErrSessionInvalid means: log in again.
	ErrSessionInvalid = errors.New("session is not valid, please log in again")
	// ErrRefreshRace means another request rotated the token a moment ago.
	ErrRefreshRace = errors.New("token was just refreshed, retry")
)

// SessionLimits says how long a login lives.
type SessionLimits struct {
	Idle time.Duration // ends if not used for this long
	Max  time.Duration // ends after this long, however much it is used
}

// Rotation is what a Store returns after swapping a refresh token.
type Rotation struct {
	User      User
	SessionID string
	ExpiresAt time.Time // of the new refresh token
}

// newRefreshToken returns a random token for the browser and the hash that is
// stored. The token has 256 random bits, so a fast hash is enough.
func newRefreshToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("read random bytes: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	return token, hashRefreshToken(token), nil
}

func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Refresh swaps a refresh token for a new one and a new access token. Each
// refresh token works only once.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	if refreshToken == "" {
		return Session{}, ErrSessionInvalid
	}
	next, nextHash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	rotation, err := s.store.Rotate(ctx, hashRefreshToken(refreshToken), nextHash, s.limits.Idle)
	if err != nil {
		return Session{}, err
	}
	access, err := s.tokens.Issue(rotation.User, rotation.SessionID)
	if err != nil {
		return Session{}, err
	}
	return Session{User: rotation.User, AccessToken: access, RefreshToken: next, ExpiresAt: rotation.ExpiresAt}, nil
}

// Logout ends the login that the token belongs to. An unknown token is not an
// error: the caller is logged out either way.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return s.store.RevokeSession(ctx, hashRefreshToken(refreshToken))
}
