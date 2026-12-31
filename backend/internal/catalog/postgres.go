package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore reads the catalog from PostgreSQL.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore returns a store that uses pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

// CategoryIDs walks down the category tree.
func (s *PostgresStore) CategoryIDs(ctx context.Context, slug string) ([]string, error) {
	// UNION (not UNION ALL) drops repeats, so a loop in the data cannot run forever.
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE tree AS (
			SELECT id FROM categories WHERE slug = $1
			UNION
			SELECT c.id FROM categories c JOIN tree t ON c.parent_id = t.id
		)
		SELECT id FROM tree`, slug)
	if err != nil {
		return nil, fmt.Errorf("find category: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("find category: %w", err)
	}
	if len(ids) == 0 {
		return nil, ErrCategoryNotFound
	}
	return ids, nil
}

// Products returns one page with keyset pagination.
func (s *PostgresStore) Products(ctx context.Context, f Filter, after *Position, limit int) ([]Product, error) {
	// Only fixed SQL text is joined here; every value goes in args. Conditions
	// are added only when needed, so Postgres can plan each shape well.
	// A product without an active SKU has no price and nothing to sell.
	where := []string{"p.is_active", "p.min_price_paise IS NOT NULL"}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	const inStock = `EXISTS (
		SELECT 1 FROM skus k JOIN inventory i ON i.sku_id = k.id
		WHERE k.product_id = p.id AND k.is_active AND i.on_hand > i.reserved)`

	if len(f.CategoryIDs) == 1 {
		where = append(where, "p.category_id = "+arg(f.CategoryIDs[0]))
	} else if len(f.CategoryIDs) > 1 {
		where = append(where, "p.category_id = ANY("+arg(f.CategoryIDs)+")")
	}
	if f.MinPrice > 0 {
		where = append(where, "p.min_price_paise >= "+arg(f.MinPrice))
	}
	if f.MaxPrice > 0 {
		where = append(where, "p.min_price_paise <= "+arg(f.MaxPrice))
	}
	if f.InStock {
		where = append(where, inStock)
	}

	rank := "0::bigint"
	if f.Text != "" {
		text := arg(f.Text) + "::text"
		// websearch_to_tsquery accepts anything a person types, without errors.
		query := "websearch_to_tsquery('english', " + text + ")"
		match := "p.search_vector @@ " + query
		score := "ts_rank(p.search_vector, " + query + ") * 1000000"

		// Typo matching is slow (about 2 s for a common word in 100,000
		// products), so it is used only when whole words find nothing. The
		// check ignores the cursor, so every page gets the same answer.
		var found bool
		check := "SELECT EXISTS (SELECT 1 FROM products p WHERE " + strings.Join(append(where, match), " AND ") + ")"
		if err := s.pool.QueryRow(ctx, check, args...).Scan(&found); err != nil {
			return nil, fmt.Errorf("search products: %w", err)
		}
		if !found {
			match = text + " <% p.name"
			score = "word_similarity(" + text + ", p.name) * 1000000"
		}
		where = append(where, match)
		if f.Sort == SortRelevance {
			// A whole number, so the cursor can hold it exactly.
			rank = "(" + score + ")::bigint"
		}
	}

	// The sort column, its direction, and the comparison for "after".
	column, direction, compare := "p.created_at", "DESC", "<"
	switch f.Sort {
	case SortPriceAsc:
		column, direction, compare = "p.min_price_paise", "ASC", ">"
	case SortPriceDesc:
		column = "p.min_price_paise"
	case SortRelevance:
		column = rank
	}
	// The inner query has named the rank, so the outer one only refers to it.
	outerColumn := column
	if f.Sort == SortRelevance {
		outerColumn = "p.rank"
	}
	if after != nil {
		var value any = after.Value
		if f.Sort == SortNewest {
			value = after.Time
		}
		// Compares the pair, exactly like the ORDER BY.
		where = append(where, "("+column+", p.id) "+compare+" ("+arg(value)+", "+arg(after.ID)+")")
	}

	order := " " + direction + ", p.id " + direction

	// Two steps. First choose the products of the page; only then look up the
	// category and stock of those few. In one step Postgres prepared the stock
	// of every SKU first, which took 2 seconds.
	sql := `
		WITH page AS (
			SELECT p.id, p.name, p.slug, p.brand, p.category_id, p.min_price_paise, p.created_at, ` + rank + ` AS rank
			FROM products p
			WHERE ` + strings.Join(where, " AND ") + `
			ORDER BY ` + column + order + `
			LIMIT ` + arg(limit) + `
		)
		SELECT p.id, p.name, p.slug, p.brand, c.slug, p.min_price_paise, ` + inStock + `, p.created_at, p.rank
		FROM page p
		JOIN categories c ON c.id = p.category_id
		ORDER BY ` + outerColumn + order

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	// Fields are filled in the order of the SELECT list.
	products, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	return products, nil
}
