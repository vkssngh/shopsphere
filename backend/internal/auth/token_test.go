package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokens(t *testing.T) {
	tokens := NewTokens("test-secret-that-is-at-least-32-bytes")
	user := User{ID: "u1", Role: "customer"}

	good, err := tokens.Issue(user, "s1")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tokens.Verify(good)
	if err != nil || claims.Subject != "u1" || claims.Role != "customer" || claims.SessionID != "s1" {
		t.Fatalf("claims = %+v, err = %v", claims, err)
	}

	expired := NewTokens("test-secret-that-is-at-least-32-bytes")
	expired.now = func() time.Time { return time.Now().Add(-16 * time.Minute) }
	old, _ := expired.Issue(user, "s1")

	forged, _ := NewTokens("another-secret-that-is-32-bytes-long").Issue(user, "s1")

	// "alg": "none" means "no signature". It must never be accepted.
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)

	// The payload of one token with the signature of another.
	admin, _ := tokens.Issue(User{ID: "u1", Role: "admin"}, "s1")
	mixed := admin[:strings.LastIndex(admin, ".")] + good[strings.LastIndex(good, "."):]

	for name, token := range map[string]string{
		"expired": old, "other secret": forged, "no signature": unsigned,
		"changed payload": mixed, "garbage": "abc",
	} {
		if _, err := tokens.Verify(token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
}
