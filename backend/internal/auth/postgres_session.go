package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Lock order for auth is always: user -> token family -> refresh token (AD-23).

// CreateSession starts a login: one token family with its first refresh token.
// passwordHash is the hash that was checked. If the password was changed or the
// account disabled meanwhile, no session is created.
func (s *PostgresStore) CreateSession(ctx context.Context, userID, passwordHash string, tokenHash []byte, limits SessionLimits) (string, time.Time, error) {
	var sessionID string
	var expiresAt time.Time

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// FOR SHARE makes a password change wait until this login is saved.
		var one int
		err := tx.QueryRow(ctx,
			`SELECT 1 FROM users WHERE id = $1 AND password_hash = $2 AND disabled_at IS NULL FOR SHARE`,
			userID, passwordHash).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidCredentials
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO token_families (user_id, absolute_expires_at)
			 VALUES ($1, now() + $2::interval) RETURNING id`,
			userID, limits.Max).Scan(&sessionID); err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO refresh_tokens (family_id, token_hash, expires_at)
			 VALUES ($1, $2, now() + $3::interval) RETURNING expires_at`,
			sessionID, tokenHash, min(limits.Idle, limits.Max)).Scan(&expiresAt)
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create session: %w", err)
	}
	return sessionID, expiresAt, nil
}

// Rotate retires the token with oldHash and saves newHash as its child.
func (s *PostgresStore) Rotate(ctx context.Context, oldHash, newHash []byte, idle time.Duration) (Rotation, error) {
	familyID, err := s.familyOf(ctx, oldHash)
	if err != nil {
		return Rotation{}, err
	}

	var result Rotation
	// What the caller is told. It is separate from the transaction's error,
	// because revoking a stolen session must be COMMITTED.
	var refused error

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 1. Lock the family. Everything that changes it waits here.
		var dead bool
		if err := tx.QueryRow(ctx,
			`SELECT revoked_at IS NOT NULL OR absolute_expires_at <= clock_timestamp()
			 FROM token_families WHERE id = $1 FOR NO KEY UPDATE`,
			familyID).Scan(&dead); err != nil {
			return err
		}

		// 2. Read the token again: it may have changed while we waited.
		var tokenID, status string
		var expired, disabled, inGrace bool
		if err := tx.QueryRow(ctx,
			`SELECT t.id, t.status, t.expires_at <= clock_timestamp(),
			        coalesce(clock_timestamp() - t.rotated_at <= $2::interval, false),
			        u.id, u.email, u.role, u.disabled_at IS NOT NULL
			 FROM refresh_tokens t
			 JOIN token_families f ON f.id = t.family_id
			 JOIN users u ON u.id = f.user_id
			 WHERE t.token_hash = $1`,
			oldHash, RefreshGrace).Scan(&tokenID, &status, &expired, &inGrace,
			&result.User.ID, &result.User.Email, &result.User.Role, &disabled); err != nil {
			return err
		}

		switch {
		case dead || disabled:
			refused = ErrSessionInvalid
		case status == "rotated" && inGrace:
			refused = ErrRefreshRace
		case status == "rotated":
			// Used again much later: two people hold this token.
			refused = ErrSessionInvalid
			_, err := tx.Exec(ctx, `UPDATE token_families SET revoked_at = now() WHERE id = $1`, familyID)
			return err
		case expired:
			refused = ErrSessionInvalid
		default:
			// Retire the old token FIRST: a family may have only one active token.
			if _, err := tx.Exec(ctx,
				`UPDATE refresh_tokens SET status = 'rotated', rotated_at = clock_timestamp() WHERE id = $1`,
				tokenID); err != nil {
				return err
			}
			// The new token never outlives the family.
			return tx.QueryRow(ctx,
				`INSERT INTO refresh_tokens (family_id, token_hash, parent_id, expires_at)
				 SELECT id, $2, $3, least(now() + $4::interval, absolute_expires_at)
				 FROM token_families WHERE id = $1
				 RETURNING expires_at`,
				familyID, newHash, tokenID, idle).Scan(&result.ExpiresAt)
		}
		return nil
	})
	if err != nil {
		return Rotation{}, fmt.Errorf("rotate token: %w", err)
	}
	if refused != nil {
		return Rotation{}, refused
	}
	result.SessionID = familyID
	return result, nil
}

// RevokeSession ends the login that the token belongs to.
func (s *PostgresStore) RevokeSession(ctx context.Context, tokenHash []byte) error {
	familyID, err := s.familyOf(ctx, tokenHash)
	if errors.Is(err, ErrSessionInvalid) {
		return nil
	}
	if err != nil {
		return err
	}
	// The UPDATE locks the family row, so it cannot overlap a rotation.
	if _, err := s.pool.Exec(ctx,
		`UPDATE token_families SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`,
		familyID); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

// SetPassword saves a new password hash and logs the user out everywhere.
func (s *PostgresStore) SetPassword(ctx context.Context, userID, oldHash, newHash string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// "AND password_hash = $2": of two changes at once, only one wins.
		tag, err := tx.Exec(ctx,
			`UPDATE users SET password_hash = $3, updated_at = now() WHERE id = $1 AND password_hash = $2`,
			userID, oldHash, newHash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrWrongPassword
		}
		return revokeAll(ctx, tx, userID)
	})
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	return nil
}

// RevokeAll ends every login of the user.
func (s *PostgresStore) RevokeAll(ctx context.Context, userID string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The user row first: it makes a login that is being saved finish.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
			return err
		}
		return revokeAll(ctx, tx, userID)
	})
	if err != nil {
		return fmt.Errorf("revoke all sessions: %w", err)
	}
	return nil
}

// revokeAll expects the user row to be locked already.
func revokeAll(ctx context.Context, tx pgx.Tx, userID string) error {
	// Lock the families in ID order, so two such calls cannot deadlock.
	if _, err := tx.Exec(ctx,
		`SELECT 1 FROM token_families WHERE user_id = $1 ORDER BY id FOR NO KEY UPDATE`,
		userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`UPDATE token_families SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`,
		userID)
	return err
}

func (s *PostgresStore) familyOf(ctx context.Context, tokenHash []byte) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT family_id FROM refresh_tokens WHERE token_hash = $1`, tokenHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSessionInvalid
	}
	if err != nil {
		return "", fmt.Errorf("find session: %w", err)
	}
	return id, nil
}
