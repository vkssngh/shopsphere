package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const uniqueViolation = "23505"

// PostgresStore keeps accounts in PostgreSQL.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore returns a store that uses pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// CreateUser saves the user and their empty cart in one transaction. Every user
// must have a cart row, because checkout and payment lock it (AD-23).
func (s *PostgresStore) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	var user User

	// BeginFunc commits if the function returns nil, and rolls back otherwise.
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// $1 and $2 are sent apart from the SQL, so no SQL injection.
		err := tx.QueryRow(ctx,
			`INSERT INTO users (email, password_hash) VALUES ($1, $2)
			 RETURNING id, email, role`,
			email, passwordHash).Scan(&user.ID, &user.Email, &user.Role)
		if err != nil {
			return fmt.Errorf("insert user: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO carts (user_id) VALUES ($1)`, user.ID); err != nil {
			return fmt.Errorf("insert cart: %w", err)
		}
		return nil
	})

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "users_email_lower_key" {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// FindCredentials looks a user up by email, ignoring case.
func (s *PostgresStore) FindCredentials(ctx context.Context, email string) (Credentials, error) {
	var c Credentials
	// lower(email) matches the unique index, so this does not scan the table.
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, role, password_hash, disabled_at IS NOT NULL
		 FROM users WHERE lower(email) = lower($1)`,
		email).Scan(&c.User.ID, &c.User.Email, &c.User.Role, &c.PasswordHash, &c.Disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credentials{}, ErrUserNotFound
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("find user: %w", err)
	}
	return c, nil
}

// FindByID returns the account with this ID, or ErrUserNotFound.
func (s *PostgresStore) FindByID(ctx context.Context, userID string) (Credentials, error) {
	var c Credentials
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, role, password_hash, disabled_at IS NOT NULL FROM users WHERE id = $1`,
		userID).Scan(&c.User.ID, &c.User.Email, &c.User.Role, &c.PasswordHash, &c.Disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credentials{}, ErrUserNotFound
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("find user: %w", err)
	}
	return c, nil
}
