package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ProductDetail reads one product with its SKUs, images and category path.
func (s *PostgresStore) ProductDetail(ctx context.Context, slug string) (Detail, error) {
	var d Detail
	var categoryID string
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, slug, brand, description, category_id
		FROM products
		WHERE slug = $1 AND is_active AND min_price_paise IS NOT NULL`, slug).
		Scan(&d.ID, &d.Name, &d.Slug, &d.Brand, &d.Description, &categoryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrProductNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("get product: %w", err)
	}

	// The other three queries do not depend on each other, so they are sent
	// together: one round trip instead of three.
	batch := &pgx.Batch{}
	batch.Queue(`
		SELECT k.id, k.code, k.name, k.price_paise, COALESCE(i.on_hand > i.reserved, false)
		FROM skus k
		LEFT JOIN inventory i ON i.sku_id = k.id
		WHERE k.product_id = $1 AND k.is_active
		ORDER BY k.price_paise, k.id`, d.ID).
		Query(func(rows pgx.Rows) (err error) {
			d.SKUs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SKU])
			return err
		})
	batch.Queue(`SELECT url FROM product_images WHERE product_id = $1 ORDER BY position`, d.ID).
		Query(func(rows pgx.Rows) (err error) {
			d.Images, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
	// Walks up the tree. The depth limit ends the walk if the data has a loop.
	batch.Queue(`
		WITH RECURSIVE up AS (
			SELECT parent_id, name, slug, 1 AS depth FROM categories WHERE id = $1
			UNION ALL
			SELECT c.parent_id, c.name, c.slug, up.depth + 1
			FROM categories c JOIN up ON c.id = up.parent_id
			WHERE up.depth < 10
		)
		SELECT name, slug FROM up ORDER BY depth DESC`, categoryID).
		Query(func(rows pgx.Rows) (err error) {
			d.Breadcrumb, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryRef])
			return err
		})
	if err := s.pool.SendBatch(ctx, batch).Close(); err != nil {
		return Detail{}, fmt.Errorf("get product: %w", err)
	}
	return d, nil
}

// AllCategories reads the whole table: a shop has few categories.
func (s *PostgresStore) AllCategories(ctx context.Context) ([]CategoryRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, parent_id, name, slug FROM categories ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	categories, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryRow])
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return categories, nil
}
