// Package auth handles accounts and passwords.
package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128
	// Each hash uses 19 MiB, so only a few may run at the same time.
	maxParallelHashes = 4
)

// Errors a caller can act on.
var (
	ErrInvalidEmail    = errors.New("invalid email")
	ErrInvalidPassword = errors.New("password must be 8 to 128 characters")
	ErrEmailTaken      = errors.New("email already registered")
)

// User is an account, without its password hash.
type User struct {
	ID    string
	Email string
	Role  string
}

// Store saves accounts. PostgresStore is the real one; tests use a fake.
type Store interface {
	// CreateUser returns ErrEmailTaken if the email is in use.
	CreateUser(ctx context.Context, email, passwordHash string) (User, error)
	// FindCredentials ignores the case of email. It returns ErrUserNotFound.
	FindCredentials(ctx context.Context, email string) (Credentials, error)
	// CreateSession starts a login and returns its ID and token expiry.
	CreateSession(ctx context.Context, userID, passwordHash string, tokenHash []byte, limits SessionLimits) (string, time.Time, error)
	// Rotate returns ErrSessionInvalid or ErrRefreshRace when it refuses.
	Rotate(ctx context.Context, oldHash, newHash []byte, idle time.Duration) (Rotation, error)
	RevokeSession(ctx context.Context, tokenHash []byte) error
	FindByID(ctx context.Context, userID string) (Credentials, error)
	// SetPassword replaces oldHash and ends every login. It returns
	// ErrWrongPassword if the password is no longer oldHash.
	SetPassword(ctx context.Context, userID, oldHash, newHash string) error
	RevokeAll(ctx context.Context, userID string) error
}

// Service holds the rules for accounts.
type Service struct {
	store     Store
	tokens    *Tokens
	limits    SessionLimits
	hashSlots chan struct{} // a semaphore
	dummyHash string        // used when the email is unknown
}

// NewService returns a Service that saves into store.
func NewService(store Store, tokens *Tokens, limits SessionLimits) *Service {
	// hashPassword fails only if the system has no random numbers, and since
	// Go 1.24 that stops the program inside crypto/rand.
	dummy, _ := hashPassword("dummy password")
	return &Service{
		store:     store,
		tokens:    tokens,
		limits:    limits,
		hashSlots: make(chan struct{}, maxParallelHashes),
		dummyHash: dummy,
	}
}

// acquireHashSlot waits for a free slot, or gives up when ctx ends.
func (s *Service) acquireHashSlot(ctx context.Context) error {
	select {
	case s.hashSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) checkPassword(ctx context.Context, password, hash string) (bool, error) {
	if err := s.acquireHashSlot(ctx); err != nil {
		return false, err
	}
	defer func() { <-s.hashSlots }()
	return verifyPassword(password, hash)
}

func validPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= minPasswordLength && n <= maxPasswordLength
}

func (s *Service) newHash(ctx context.Context, password string) (string, error) {
	if err := s.acquireHashSlot(ctx); err != nil {
		return "", err
	}
	defer func() { <-s.hashSlots }()
	return hashPassword(password)
}

// Register creates a customer account.
func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	email = strings.TrimSpace(email)
	// ParseAddress also accepts "Name <a@b.com>", so compare the result.
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return User{}, ErrInvalidEmail
	}
	if !validPassword(password) {
		return User{}, ErrInvalidPassword
	}

	hash, err := s.newHash(ctx, password)
	if err != nil {
		return User{}, err
	}

	return s.store.CreateUser(ctx, email, hash)
}
