package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// AdminProduct reads a product with all its SKUs and their stock.
func (s *PostgresStore) AdminProduct(ctx context.Context, id string) (AdminProduct, error) {
	var p AdminProduct
	err := s.pool.QueryRow(ctx, `
		SELECT p.id, p.name, p.slug, p.brand, p.description, c.slug, t.name, p.is_active
		FROM products p
		JOIN categories c ON c.id = p.category_id
		JOIN tax_classes t ON t.id = p.tax_class_id
		WHERE p.id = $1`, id).
		Scan(&p.ID, &p.Name, &p.Slug, &p.Brand, &p.Description, &p.Category, &p.TaxClass, &p.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	}
	if err != nil {
		return AdminProduct{}, fmt.Errorf("get product: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT k.id, k.code, k.name, k.price_paise, k.is_active, COALESCE(i.on_hand, 0), COALESCE(i.reserved, 0)
		FROM skus k
		LEFT JOIN inventory i ON i.sku_id = k.id
		WHERE k.product_id = $1
		ORDER BY k.code`, id)
	if err != nil {
		return AdminProduct{}, fmt.Errorf("get skus: %w", err)
	}
	p.SKUs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AdminSKU])
	if err != nil {
		return AdminProduct{}, fmt.Errorf("get skus: %w", err)
	}
	return p, nil
}

// CreateProduct finds the category and tax class by their names while inserting.
func (s *PostgresStore) CreateProduct(ctx context.Context, p NewProduct) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO products (category_id, tax_class_id, name, slug, brand, description)
		SELECT c.id, t.id, $3, $4, $5, $6
		FROM categories c, tax_classes t
		WHERE c.slug = $1 AND t.name = $2
		RETURNING id`, p.Category, p.TaxClass, p.Name, p.Slug, p.Brand, p.Description).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", InvalidError("unknown category or tax_class")
	case isUniqueViolation(err):
		return "", ErrDuplicate
	case err != nil:
		return "", fmt.Errorf("create product: %w", err)
	}
	return id, nil
}

// UpdateProduct keeps every column whose new value is NULL.
func (s *PostgresStore) UpdateProduct(ctx context.Context, id string, c ProductChange) error {
	var categoryID *string
	if c.Category != nil {
		err := s.pool.QueryRow(ctx, `SELECT id FROM categories WHERE slug = $1`, *c.Category).Scan(&categoryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return InvalidError("unknown category")
		}
		if err != nil {
			return fmt.Errorf("find category: %w", err)
		}
	}
	// A nil pointer is sent as NULL.
	tag, err := s.pool.Exec(ctx, `
		UPDATE products SET
			name = COALESCE($2, name), brand = COALESCE($3, brand),
			description = COALESCE($4, description), category_id = COALESCE($5, category_id),
			is_active = COALESCE($6, is_active), updated_at = now()
		WHERE id = $1`, id, c.Name, c.Brand, c.Description, categoryID, c.IsActive)
	if err != nil {
		return fmt.Errorf("update product: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrProductNotFound
	}
	return nil
}

// CreateSKU inserts the SKU and its stock row in one statement, so both happen
// or neither does. The trigger on skus updates the product's cheapest price.
func (s *PostgresStore) CreateSKU(ctx context.Context, productID string, k NewSKU) error {
	tag, err := s.pool.Exec(ctx, `
		WITH sku AS (
			INSERT INTO skus (product_id, code, name, price_paise)
			SELECT id, $2, $3, $4 FROM products WHERE id = $1
			RETURNING id
		)
		INSERT INTO inventory (sku_id, on_hand) SELECT id, 0 FROM sku`,
		productID, k.Code, k.Name, k.PricePaise)
	switch {
	case isUniqueViolation(err):
		return ErrDuplicate
	case err != nil:
		return fmt.Errorf("create sku: %w", err)
	case tag.RowsAffected() == 0:
		return ErrProductNotFound
	}
	return nil
}

// UpdateSKU keeps every column whose new value is NULL.
func (s *PostgresStore) UpdateSKU(ctx context.Context, skuID string, c SKUChange) (string, error) {
	var productID string
	err := s.pool.QueryRow(ctx, `
		UPDATE skus SET
			name = COALESCE($2, name), price_paise = COALESCE($3, price_paise),
			is_active = COALESCE($4, is_active), updated_at = now()
		WHERE id = $1
		RETURNING product_id`, skuID, c.Name, c.PricePaise, c.IsActive).Scan(&productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSKUNotFound
	}
	if err != nil {
		return "", fmt.Errorf("update sku: %w", err)
	}
	return productID, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
