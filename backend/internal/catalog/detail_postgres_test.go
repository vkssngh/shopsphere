package catalog

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"shopsphere/internal/database"
)

func TestDetailAgainstDatabase(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	cleanup := func() {
		for _, sql := range []string{
			`DELETE FROM inventory WHERE sku_id IN (SELECT id FROM skus WHERE code LIKE 'detailtest-%')`,
			`DELETE FROM skus WHERE code LIKE 'detailtest-%'`,
			`DELETE FROM products WHERE slug LIKE 'detailtest-%'`,
			`DELETE FROM categories WHERE slug = 'detailtest-child'`,
			`DELETE FROM categories WHERE slug = 'detailtest-parent'`,
			`DELETE FROM tax_classes WHERE name = 'detailtest'`,
		} {
			exec(sql)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	exec(`INSERT INTO categories (name, slug) VALUES ('P', 'detailtest-parent')`)
	exec(`INSERT INTO categories (name, slug, parent_id) SELECT 'C', 'detailtest-child', id FROM categories WHERE slug = 'detailtest-parent'`)
	exec(`INSERT INTO tax_classes (name) VALUES ('detailtest')`)
	exec(`INSERT INTO products (category_id, tax_class_id, name, slug, is_active)
		SELECT c.id, t.id, v.slug, v.slug, v.active
		FROM (VALUES ('detailtest-shown', true), ('detailtest-hidden', false), ('detailtest-empty', true)) v(slug, active)
		JOIN categories c ON c.slug = 'detailtest-child'
		CROSS JOIN tax_classes t WHERE t.name = 'detailtest'`)
	// One in stock, one with no inventory row, one switched off.
	exec(`INSERT INTO skus (product_id, code, name, price_paise, is_active)
		SELECT p.id, p.slug || '-' || v.name, v.name, v.price, v.active
		FROM products p, (VALUES ('big', 900, true), ('small', 500, true), ('old', 100, false)) v(name, price, active)
		WHERE p.slug IN ('detailtest-shown', 'detailtest-hidden')`)
	exec(`INSERT INTO inventory (sku_id, on_hand) SELECT id, 2 FROM skus WHERE code = 'detailtest-shown-big'`)
	exec(`INSERT INTO product_images (product_id, url, position)
		SELECT id, v.url, v.position FROM products, (VALUES ('/second.jpg', 1), ('/first.jpg', 0)) v(url, position)
		WHERE slug = 'detailtest-shown'`)

	service := NewService(NewPostgresStore(pool))
	d, err := service.Product(ctx, "detailtest-shown")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.SKUs) != 2 || d.SKUs[0].Name != "small" || d.SKUs[0].InStock || !d.SKUs[1].InStock {
		t.Errorf("skus = %+v", d.SKUs)
	}
	if !slices.Equal(d.Images, []string{"/first.jpg", "/second.jpg"}) {
		t.Errorf("images = %v", d.Images)
	}
	want := []CategoryRef{{"P", "detailtest-parent"}, {"C", "detailtest-child"}}
	if !slices.Equal(d.Breadcrumb, want) {
		t.Errorf("breadcrumb = %v", d.Breadcrumb)
	}

	for _, slug := range []string{"detailtest-hidden", "detailtest-empty", "detailtest-missing"} {
		if _, err := service.Product(ctx, slug); !errors.Is(err, ErrProductNotFound) {
			t.Errorf("%s: err = %v", slug, err)
		}
	}
}
