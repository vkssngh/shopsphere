package catalog

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"shopsphere/internal/database"
)

func TestListAgainstDatabase(t *testing.T) {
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
			`DELETE FROM inventory WHERE sku_id IN (SELECT id FROM skus WHERE code LIKE 'listtest-%')`,
			`DELETE FROM skus WHERE code LIKE 'listtest-%'`,
			`DELETE FROM products WHERE slug LIKE 'listtest-%'`,
			`DELETE FROM categories WHERE slug = 'listtest-child'`,
			`DELETE FROM categories WHERE slug = 'listtest-parent'`,
			`DELETE FROM tax_classes WHERE name = 'listtest'`,
		} {
			exec(sql)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	exec(`INSERT INTO categories (name, slug) VALUES ('P', 'listtest-parent')`)
	exec(`INSERT INTO categories (name, slug, parent_id) SELECT 'C', 'listtest-child', id FROM categories WHERE slug = 'listtest-parent'`)
	exec(`INSERT INTO tax_classes (name) VALUES ('listtest')`)
	// 5 products with the SAME created_at, half in each category; number 6 is
	// hidden and number 7 has no SKU.
	exec(`INSERT INTO products (category_id, tax_class_id, name, slug, is_active, created_at)
		SELECT c.id, t.id, 'N' || g, 'listtest-' || g, g <> 6, '2030-01-01Z'
		FROM generate_series(1, 7) g
		JOIN categories c ON c.slug = CASE WHEN g % 2 = 0 THEN 'listtest-parent' ELSE 'listtest-child' END
		CROSS JOIN tax_classes t WHERE t.name = 'listtest'`)
	exec(`INSERT INTO skus (product_id, code, name, price_paise)
		SELECT id, slug || '-' || v.n, v.n, v.price FROM products,
		       (VALUES ('a', 500), ('b', 300)) v(n, price)
		WHERE slug LIKE 'listtest-%' AND slug <> 'listtest-7'`)
	exec(`INSERT INTO inventory (sku_id, on_hand) SELECT id, 1 FROM skus WHERE code = 'listtest-1-a'`)

	service := NewService(NewPostgresStore(pool))
	var slugs []string
	q := Query{Category: "listtest-parent", Limit: 2}
	for pages := 0; pages < 10; pages++ {
		page, err := service.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range page.Items {
			slugs = append(slugs, p.Slug)
			if p.MinPricePaise != 300 || p.InStock != (p.Slug == "listtest-1") {
				t.Errorf("%s: price %d, in stock %v", p.Slug, p.MinPricePaise, p.InStock)
			}
		}
		if page.NextCursor == "" {
			break
		}
		q.Cursor = page.NextCursor
	}

	// Every visible product exactly once, although their times are equal.
	slices.Sort(slugs)
	want := []string{"listtest-1", "listtest-2", "listtest-3", "listtest-4", "listtest-5"}
	if !slices.Equal(slugs, want) {
		t.Errorf("slugs = %v, want %v", slugs, want)
	}

	child, err := service.List(ctx, Query{Category: "listtest-child", Limit: 100})
	if err != nil || len(child.Items) != 3 {
		t.Errorf("child category: %d items, err %v; want 3", len(child.Items), err)
	}
	if _, err := service.List(ctx, Query{Category: "no-such", Limit: 1}); !errors.Is(err, ErrCategoryNotFound) {
		t.Errorf("unknown category: err = %v", err)
	}
}

func TestSearchAndPriceSort(t *testing.T) {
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
		exec(`DELETE FROM skus WHERE code LIKE 'srchtest-%'`)
		exec(`DELETE FROM products WHERE slug LIKE 'srchtest-%'`)
		exec(`DELETE FROM categories WHERE slug = 'srchtest'`)
		exec(`DELETE FROM tax_classes WHERE name = 'srchtest'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	exec(`INSERT INTO categories (name, slug) VALUES ('S', 'srchtest')`)
	exec(`INSERT INTO tax_classes (name) VALUES ('srchtest')`)
	exec(`INSERT INTO products (category_id, tax_class_id, name, slug, description)
		SELECT c.id, t.id, v.name, v.slug, v.description
		FROM (VALUES ('Zyxwarium Kettle', 'srchtest-1', ''),
		             ('Zyxwarium Toaster', 'srchtest-2', ''),
		             ('Plain Mug', 'srchtest-3', 'Goes well with a zyxwarium kettle.')) v(name, slug, description),
		     categories c, tax_classes t
		WHERE c.slug = 'srchtest' AND t.name = 'srchtest'`)
	// Two products have the same price, to test the tie-breaker.
	exec(`INSERT INTO skus (product_id, code, name, price_paise)
		SELECT id, slug, 'one', CASE slug WHEN 'srchtest-1' THEN 900 ELSE 500 END
		FROM products WHERE slug LIKE 'srchtest-%'`)

	service := NewService(NewPostgresStore(pool))
	// all reads every page, one product at a time.
	all := func(q Query) []string {
		t.Helper()
		q.Category, q.Limit = "srchtest", 1
		var slugs []string
		for range 10 {
			page, err := service.List(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range page.Items {
				slugs = append(slugs, p.Slug)
			}
			if q.Cursor = page.NextCursor; q.Cursor == "" {
				return slugs
			}
		}
		t.Fatal("pagination does not end")
		return nil
	}

	if got := all(Query{Sort: SortPriceAsc}); len(got) != 3 || got[2] != "srchtest-1" {
		t.Errorf("price_asc = %v, want the 900 one last", got)
	}
	if got := all(Query{Sort: SortPriceDesc}); len(got) != 3 || got[0] != "srchtest-1" {
		t.Errorf("price_desc = %v, want the 900 one first", got)
	}
	// A name match ranks above a description match.
	if got := all(Query{Text: "zyxwarium kettle"}); len(got) < 2 || got[0] != "srchtest-1" || !slices.Contains(got, "srchtest-3") {
		t.Errorf("relevance = %v", got)
	}
	// Plural and typo.
	if got := all(Query{Text: "toasters"}); !slices.Equal(got, []string{"srchtest-2"}) {
		t.Errorf("plural = %v", got)
	}
	if got := all(Query{Text: "zyxwarim"}); len(got) != 2 {
		t.Errorf("typo = %v, want the two names", got)
	}
	// Odd input is just text, not an error.
	all(Query{Text: `" & | ! ( : * \ '`})
	if got := all(Query{MinPrice: 600, MaxPrice: 1000}); !slices.Equal(got, []string{"srchtest-1"}) {
		t.Errorf("price filter = %v", got)
	}
	if got := all(Query{InStock: true}); got != nil {
		t.Errorf("in stock = %v, want none without inventory", got)
	}

	// The trigger keeps min_price_paise right.
	minPrice := func() (price *int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT min_price_paise FROM products WHERE slug = 'srchtest-1'`).Scan(&price); err != nil {
			t.Fatal(err)
		}
		return price
	}
	exec(`INSERT INTO skus (product_id, code, name, price_paise) SELECT id, 'srchtest-cheap', 'two', 100 FROM products WHERE slug = 'srchtest-1'`)
	if p := minPrice(); p == nil || *p != 100 {
		t.Errorf("after insert: %v", p)
	}
	exec(`UPDATE skus SET is_active = false WHERE code = 'srchtest-cheap'`)
	if p := minPrice(); p == nil || *p != 900 {
		t.Errorf("after deactivating: %v", p)
	}
	exec(`DELETE FROM skus WHERE code LIKE 'srchtest-%'`)
	if p := minPrice(); p != nil {
		t.Errorf("without SKUs: %d, want NULL", *p)
	}
}
