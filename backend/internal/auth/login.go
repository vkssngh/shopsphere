package auth

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrInvalidCredentials is the only answer to a failed login, so that nobody
// can find out which emails are registered.
var ErrInvalidCredentials = errors.New("invalid email or password")

// ErrUserNotFound is returned by a Store that has no such email.
var ErrUserNotFound = errors.New("user not found")

// Credentials is what a Store knows about a user who is logging in.
type Credentials struct {
	User         User
	PasswordHash string
	Disabled     bool
}

// Session is the result of a successful login.
type Session struct {
	User         User
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time // of the refresh token
}

// Login checks the password and starts a new session.
func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	// A huge password would only waste CPU.
	if len(password) > maxPasswordLength*4 {
		return Session{}, ErrInvalidCredentials
	}

	found, err := s.store.FindCredentials(ctx, strings.TrimSpace(email))
	unknown := errors.Is(err, ErrUserNotFound)
	if err != nil && !unknown {
		return Session{}, err
	}

	// An unknown email is checked against a dummy hash. Without this it would
	// answer much faster, and the timing would show which emails exist.
	hash := found.PasswordHash
	if unknown {
		hash = s.dummyHash
	}
	ok, err := s.checkPassword(ctx, password, hash)
	if err != nil {
		return Session{}, err
	}
	if !ok || unknown || found.Disabled {
		return Session{}, ErrInvalidCredentials
	}

	refresh, refreshHash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	sessionID, expiresAt, err := s.store.CreateSession(ctx, found.User.ID, found.PasswordHash, refreshHash, s.limits)
	if err != nil {
		return Session{}, err
	}
	access, err := s.tokens.Issue(found.User, sessionID)
	if err != nil {
		return Session{}, err
	}
	return Session{User: found.User, AccessToken: access, RefreshToken: refresh, ExpiresAt: expiresAt}, nil
}
