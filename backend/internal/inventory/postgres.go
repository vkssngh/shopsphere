package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore changes stock in PostgreSQL.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore returns a store that uses pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

// Adjust locks the stock row, then checks and writes in one transaction.
func (s *PostgresStore) Adjust(ctx context.Context, a Adjustment) (Stock, error) {
	stock := Stock{SKUID: a.SKUID}
	// BeginFunc commits when the function returns nil, and rolls back otherwise.
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// A SKU may not have a stock row yet.
		if _, err := tx.Exec(ctx, `INSERT INTO inventory (sku_id, on_hand) VALUES ($1, 0)
			ON CONFLICT (sku_id) DO NOTHING`, a.SKUID); err != nil {
			if code(err) == "23503" { // foreign key: there is no such SKU
				return ErrSKUNotFound
			}
			return err
		}
		// FOR UPDATE: other changes of this SKU wait here until we commit.
		if err := tx.QueryRow(ctx, `SELECT on_hand, reserved FROM inventory WHERE sku_id = $1 FOR UPDATE`, a.SKUID).
			Scan(&stock.OnHand, &stock.Reserved); err != nil {
			return err
		}

		// Looked up after the lock, so a retry that ran at the same time is seen.
		var same bool
		err := tx.QueryRow(ctx, `SELECT sku_id = $2 AND delta = $3 AND reason = $4
			FROM stock_movements WHERE request_id = $1`, a.RequestID, a.SKUID, a.Delta, a.Reason).Scan(&same)
		switch {
		case err == nil && same:
			stock.Replayed = true
			return nil
		case err == nil:
			return ErrRequestReused
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}

		stock.OnHand += a.Delta
		if stock.OnHand < stock.Reserved || stock.OnHand > MaxStock {
			return ErrStockLimit
		}
		if _, err := tx.Exec(ctx, `UPDATE inventory SET on_hand = $2, updated_at = now() WHERE sku_id = $1`,
			a.SKUID, stock.OnHand); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO stock_movements (sku_id, delta, reason, request_id, actor_id)
			VALUES ($1, $2, $3, $4, $5)`, a.SKUID, a.Delta, a.Reason, a.RequestID, a.ActorID)
		if code(err) == "23505" { // another SKU used this request ID just now
			return ErrRequestReused
		}
		return err
	})
	if err != nil {
		if errors.Is(err, ErrSKUNotFound) || errors.Is(err, ErrRequestReused) || errors.Is(err, ErrStockLimit) {
			return Stock{}, err
		}
		return Stock{}, fmt.Errorf("adjust stock: %w", err)
	}
	return stock, nil
}

// code returns the PostgreSQL error code, or "" for any other error.
func code(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
