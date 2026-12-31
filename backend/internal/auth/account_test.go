package auth

import (
	"context"
	"errors"
	"testing"
)

func TestChangePassword(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, NewTokens("unused"), SessionLimits{})
	ctx := context.Background()
	if _, err := service.Register(ctx, "a@example.com", "old-password"); err != nil {
		t.Fatal(err)
	}
	oldHash := store.hash

	tests := []struct {
		name, userID, current, next string
		disabled                    bool
		wantErr                     error
	}{
		{"wrong current", "1", "bad-password", "new-password", false, ErrWrongPassword},
		{"new too short", "1", "old-password", "short", false, ErrInvalidPassword},
		{"disabled account", "1", "old-password", "new-password", true, ErrSessionInvalid},
		{"unknown user", "2", "old-password", "new-password", false, ErrSessionInvalid},
		{"ok", "1", "old-password", "new-password", false, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store.disabled = tt.disabled
			err := service.ChangePassword(ctx, tt.userID, tt.current, tt.next)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if changed := store.hash != oldHash; changed != (tt.wantErr == nil) {
				t.Errorf("password changed = %v", changed)
			}
		})
	}
	if ok, err := verifyPassword("new-password", store.hash); !ok || err != nil {
		t.Errorf("new password does not match: ok=%v err=%v", ok, err)
	}
}
