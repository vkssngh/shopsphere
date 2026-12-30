package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// These tests need a real PostgreSQL. Without TEST_DATABASE_URL they are skipped.
func TestPoolIsLimited(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	pool, err := Open(ctx, url, 1)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer pool.Close()

	// Take the only connection and keep it.
	first, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}

	// A second caller has to wait, and gives up when its context ends.
	shortCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err := pool.Acquire(shortCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second Acquire err = %v, want deadline exceeded", err)
	}

	// After Release the connection is available again.
	first.Release()
	var one int
	if err := pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("query after release: got %d, err %v", one, err)
	}
}
