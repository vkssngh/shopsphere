package auth

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopsphere/internal/database"
)

// The AD-24 test cases, against a real PostgreSQL.

type sessionTest struct {
	t       *testing.T
	pool    *pgxpool.Pool
	store   *PostgresStore
	service *Service
	userID  string
}

const testEmail, testPassword = "session-test@example.com", "right-password"

func newSessionTest(t *testing.T) *sessionTest {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := database.Open(context.Background(), url, 12)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	store := NewPostgresStore(pool)
	service := NewService(store, NewTokens("test-secret-that-is-at-least-32-bytes"),
		SessionLimits{Idle: 7 * 24 * time.Hour, Max: 30 * 24 * time.Hour})
	user, err := service.Register(context.Background(), testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", user.ID) })
	return &sessionTest{t: t, pool: pool, store: store, service: service, userID: user.ID}
}

func (st *sessionTest) login() string {
	st.t.Helper()
	session, err := st.service.Login(context.Background(), testEmail, testPassword)
	if err != nil {
		st.t.Fatal(err)
	}
	return session.RefreshToken
}

func (st *sessionTest) refresh(token string) (string, error) {
	session, err := st.service.Refresh(context.Background(), token)
	return session.RefreshToken, err
}

// exec changes this user's rows, for example to pretend that time has passed.
func (st *sessionTest) exec(sql string) {
	st.t.Helper()
	if _, err := st.pool.Exec(context.Background(), sql, st.userID); err != nil {
		st.t.Fatal(err)
	}
}

const families = `(SELECT id FROM token_families WHERE user_id = $1)`

func (st *sessionTest) wantErr(token string, want error) {
	st.t.Helper()
	if _, err := st.refresh(token); !errors.Is(err, want) {
		st.t.Errorf("err = %v, want %v", err, want)
	}
}

func TestA1ParallelRefresh(t *testing.T) {
	st := newSessionTest(t)
	token := st.login()

	var wg sync.WaitGroup
	results := make(chan error, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.refresh(token)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	var ok, race int
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrRefreshRace):
			race++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	var active int
	if err := st.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM refresh_tokens WHERE status = 'active' AND family_id IN `+families,
		st.userID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if ok != 1 || race != 9 || active != 1 {
		t.Errorf("ok=%d race=%d active=%d, want 1, 9, 1", ok, race, active)
	}
}

func TestA2AndA3Reuse(t *testing.T) {
	st := newSessionTest(t)
	old := st.login()
	current, err := st.refresh(old)
	if err != nil {
		t.Fatal(err)
	}

	st.exec(`UPDATE refresh_tokens SET rotated_at = rotated_at - interval '5 seconds'
	         WHERE status = 'rotated' AND family_id IN ` + families)
	st.wantErr(old, ErrRefreshRace) // A2

	st.exec(`UPDATE refresh_tokens SET rotated_at = rotated_at - interval '6 seconds'
	         WHERE status = 'rotated' AND family_id IN ` + families)
	st.wantErr(old, ErrSessionInvalid)     // A3
	st.wantErr(current, ErrSessionInvalid) // the whole family is revoked
}

func TestA4ReuseAndRefreshTogether(t *testing.T) {
	st := newSessionTest(t)

	for range 20 {
		old := st.login()
		current, err := st.refresh(old)
		if err != nil {
			t.Fatal(err)
		}
		st.exec(`UPDATE refresh_tokens SET rotated_at = rotated_at - interval '1 minute'
		         WHERE status = 'rotated' AND family_id IN ` + families)

		var wg sync.WaitGroup
		var next string
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = st.refresh(old) }()
		go func() { defer wg.Done(); next, _ = st.refresh(current) }()
		wg.Wait()

		// Whoever came first, nothing usable may remain.
		if next != "" {
			st.wantErr(next, ErrSessionInvalid)
		}
		st.wantErr(current, ErrSessionInvalid)
	}
}

func TestA5Logout(t *testing.T) {
	st := newSessionTest(t)
	laptop, phone := st.login(), st.login()

	if err := st.service.Logout(context.Background(), laptop); err != nil {
		t.Fatal(err)
	}
	st.wantErr(laptop, ErrSessionInvalid)
	if _, err := st.refresh(phone); err != nil {
		t.Errorf("logout of one device ended the other: %v", err)
	}
}

func TestA7Expiry(t *testing.T) {
	st := newSessionTest(t)

	idle := st.login()
	st.exec(`UPDATE refresh_tokens SET expires_at = now() - interval '1 second' WHERE family_id IN ` + families)
	st.wantErr(idle, ErrSessionInvalid)

	old := st.login()
	st.exec(`UPDATE token_families SET absolute_expires_at = now() - interval '1 second' WHERE user_id = $1`)
	st.wantErr(old, ErrSessionInvalid)
}

func TestA8PasswordChange(t *testing.T) {
	st := newSessionTest(t)
	ctx := context.Background()
	laptop, phone := st.login(), st.login()
	before, err := st.store.FindByID(ctx, st.userID)
	if err != nil {
		t.Fatal(err)
	}

	if err := st.service.ChangePassword(ctx, st.userID, testPassword, "another-password"); err != nil {
		t.Fatal(err)
	}
	st.wantErr(laptop, ErrSessionInvalid)
	st.wantErr(phone, ErrSessionInvalid)
	if _, err := st.service.Login(ctx, testEmail, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("old password: err = %v", err)
	}
	if _, err := st.service.Login(ctx, testEmail, "another-password"); err != nil {
		t.Errorf("new password: %v", err)
	}

	// A change based on the old hash must not overwrite the newer password.
	if err := st.store.SetPassword(ctx, st.userID, before.PasswordHash, "x"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("stale change: err = %v, want ErrWrongPassword", err)
	}
	// A login that checked the old password must not get a session now.
	_, _, err = st.store.CreateSession(ctx, st.userID, before.PasswordHash,
		hashRefreshToken("x"), SessionLimits{Idle: time.Hour, Max: time.Hour})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("stale login: err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLogoutAll(t *testing.T) {
	st := newSessionTest(t)
	laptop, phone := st.login(), st.login()

	if err := st.service.LogoutAll(context.Background(), st.userID); err != nil {
		t.Fatal(err)
	}
	st.wantErr(laptop, ErrSessionInvalid)
	st.wantErr(phone, ErrSessionInvalid)
}
