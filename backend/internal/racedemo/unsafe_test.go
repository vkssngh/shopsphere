//go:build racedemo

// This test is meant to fail, so it only runs when you ask for it:
//
//	go test -race -tags racedemo ./internal/racedemo

package racedemo

import "testing"

func TestUnsafeCounter(t *testing.T) {
	if got := Hammer(&UnsafeCounter{}, 1000); got != 1000 {
		t.Errorf("count = %d, want 1000", got)
	}
}
