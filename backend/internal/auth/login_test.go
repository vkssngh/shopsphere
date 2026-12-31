package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLogin(t *testing.T) {
	tokens := NewTokens("test-secret-that-is-at-least-32-bytes")
	store := &fakeStore{}
	service := NewService(store, tokens, SessionLimits{Idle: time.Hour, Max: time.Hour})
	ctx := context.Background()

	if _, err := service.Register(ctx, "a@example.com", "right-password"); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, email, password string
		disabled              bool
		wantErr               error
	}{
		{"ok", "a@example.com", "right-password", false, nil},
		{"wrong password", "a@example.com", "wrong-password", false, ErrInvalidCredentials},
		{"unknown email", "b@example.com", "right-password", false, ErrInvalidCredentials},
		{"disabled account", "a@example.com", "right-password", true, ErrInvalidCredentials},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store.disabled, store.sessions = tt.disabled, 0

			session, err := service.Login(ctx, tt.email, tt.password)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if store.sessions != 0 || session.AccessToken != "" {
					t.Error("a failed login created a session or a token")
				}
				return
			}
			claims, err := tokens.Verify(session.AccessToken)
			if err != nil || claims.Subject != "1" || claims.SessionID != "session-1" {
				t.Errorf("claims = %+v, err = %v", claims, err)
			}
		})
	}
}
