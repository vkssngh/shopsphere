package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	email, hash string
	disabled    bool
	sessions    int
}

func (f *fakeStore) CreateUser(_ context.Context, email, hash string) (User, error) {
	f.email, f.hash = email, hash
	return User{ID: "1", Email: email, Role: "customer"}, nil
}

func (f *fakeStore) FindCredentials(_ context.Context, email string) (Credentials, error) {
	if !strings.EqualFold(email, f.email) {
		return Credentials{}, ErrUserNotFound
	}
	user := User{ID: "1", Email: f.email, Role: "customer"}
	return Credentials{User: user, PasswordHash: f.hash, Disabled: f.disabled}, nil
}

func (f *fakeStore) CreateSession(context.Context, string, string, []byte, SessionLimits) (string, time.Time, error) {
	f.sessions++
	return "session-1", time.Now().Add(time.Hour), nil
}

func (f *fakeStore) Rotate(context.Context, []byte, []byte, time.Duration) (Rotation, error) {
	return Rotation{}, ErrSessionInvalid
}

func (f *fakeStore) RevokeSession(context.Context, []byte) error { return nil }

func (f *fakeStore) FindByID(_ context.Context, userID string) (Credentials, error) {
	if userID != "1" {
		return Credentials{}, ErrUserNotFound
	}
	return Credentials{User: User{ID: "1", Email: f.email}, PasswordHash: f.hash, Disabled: f.disabled}, nil
}

func (f *fakeStore) SetPassword(_ context.Context, _, _, newHash string) error {
	f.hash = newHash
	return nil
}

func (f *fakeStore) RevokeAll(context.Context, string) error { return nil }

func TestPasswordHash(t *testing.T) {
	first, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := hashPassword("correct horse")
	if first == second {
		t.Error("same password gave the same hash: the salt is not random")
	}
	if ok, err := verifyPassword("correct horse", first); !ok || err != nil {
		t.Errorf("right password: ok=%v err=%v", ok, err)
	}
	if ok, err := verifyPassword("wrong horse", first); ok || err != nil {
		t.Errorf("wrong password: ok=%v err=%v", ok, err)
	}
	if _, err := verifyPassword("x", "plain-text"); !errors.Is(err, ErrBadHash) {
		t.Errorf("bad hash: err=%v", err)
	}
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name, email, password string
		wantErr               error
	}{
		{"ok", "  a@example.com ", "12345678", nil},
		{"no at sign", "example.com", "12345678", ErrInvalidEmail},
		{"with display name", "A <a@example.com>", "12345678", ErrInvalidEmail},
		{"short password", "a@example.com", "1234567", ErrInvalidPassword},
		{"long password", "a@example.com", strings.Repeat("x", 129), ErrInvalidPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			_, err := NewService(store, NewTokens("unused"), SessionLimits{}).Register(context.Background(), tt.email, tt.password)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if store.hash != "" {
					t.Error("invalid input reached the store")
				}
				return
			}
			if store.email != "a@example.com" {
				t.Errorf("email = %q, want it trimmed", store.email)
			}
			if strings.Contains(store.hash, tt.password) {
				t.Error("the password was stored as plain text")
			}
		})
	}
}
