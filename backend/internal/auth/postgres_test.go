package auth

import (
	"context"
	"errors"
	"os"
	"testing"

	"shopsphere/internal/database"
)

func TestCreateUser(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	pool, err := database.Open(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	const email = "store-test@example.com"
	store := NewPostgresStore(pool)
	user, err := store.CreateUser(ctx, email, "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	// The cart is removed with the user (ON DELETE CASCADE).
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", user.ID) })

	var carts int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM carts WHERE user_id = $1", user.ID).Scan(&carts); err != nil {
		t.Fatal(err)
	}
	if carts != 1 || user.Role != "customer" {
		t.Errorf("carts = %d, role = %q; want 1 cart and customer", carts, user.Role)
	}

	if _, err := store.CreateUser(ctx, "STORE-test@example.com", "hash"); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("same email in another case: err = %v, want ErrEmailTaken", err)
	}

	found, err := store.FindCredentials(ctx, "Store-Test@Example.com")
	if err != nil || found.User.ID != user.ID || found.PasswordHash != "hash" || found.Disabled {
		t.Errorf("FindCredentials = %+v, err %v", found, err)
	}
	if _, err := store.FindCredentials(ctx, "nobody@example.com"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown email: err = %v, want ErrUserNotFound", err)
	}
}
