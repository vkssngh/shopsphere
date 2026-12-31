package catalog

import (
	"context"
	"errors"
	"os"
	"testing"

	"shopsphere/internal/database"
)

func TestAdminAgainstDatabase(t *testing.T) {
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
			`DELETE FROM inventory WHERE sku_id IN (SELECT id FROM skus WHERE code LIKE 'admintest-%')`,
			`DELETE FROM skus WHERE code LIKE 'admintest-%'`,
			`DELETE FROM products WHERE slug LIKE 'admintest-%'`,
			`DELETE FROM categories WHERE slug = 'admintest'`,
			`DELETE FROM tax_classes WHERE name = 'admintest'`,
		} {
			exec(sql)
		}
	}
	cleanup()
	t.Cleanup(cleanup)
	exec(`INSERT INTO categories (name, slug) VALUES ('A', 'admintest')`)
	exec(`INSERT INTO tax_classes (name) VALUES ('admintest')`)

	store := NewPostgresStore(pool)
	admin, shop := NewAdmin(store), NewService(store)
	input := NewProduct{Name: " Mug ", Slug: "admintest-mug", Category: "admintest", TaxClass: "admintest"}
	p, err := admin.CreateProduct(ctx, input)
	if err != nil || p.Name != "Mug" || !p.IsActive {
		t.Fatalf("create: %+v, %v", p, err)
	}
	if _, err := admin.CreateProduct(ctx, input); !errors.Is(err, ErrDuplicate) {
		t.Errorf("same slug: %v", err)
	}
	if _, err := shop.Product(ctx, p.Slug); !errors.Is(err, ErrProductNotFound) {
		t.Errorf("without a SKU it must be invisible: %v", err)
	}

	p, err = admin.CreateSKU(ctx, p.ID, NewSKU{Code: "admintest-red", Name: "Red", PricePaise: 500})
	if err != nil || len(p.SKUs) != 1 || p.SKUs[0].OnHand != 0 {
		t.Fatalf("create sku: %+v, %v", p, err)
	}
	price := func() (paise int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT COALESCE(min_price_paise, 0) FROM products WHERE id = $1`, p.ID).Scan(&paise); err != nil {
			t.Fatal(err)
		}
		return paise
	}
	if got := price(); got != 500 {
		t.Errorf("cheapest price = %d", got)
	}

	cheaper := int64(300)
	p, err = admin.UpdateSKU(ctx, p.SKUs[0].ID, SKUChange{PricePaise: &cheaper})
	if err != nil || p.SKUs[0].Name != "Red" || price() != 300 {
		t.Errorf("price change: %+v, %v", p, err)
	}

	hidden := false
	p, err = admin.UpdateProduct(ctx, p.ID, ProductChange{IsActive: &hidden})
	if err != nil || p.IsActive || p.Name != "Mug" {
		t.Errorf("hide: %+v, %v", p, err)
	}
	if _, err := shop.Product(ctx, p.Slug); !errors.Is(err, ErrProductNotFound) {
		t.Errorf("hidden product is visible: %v", err)
	}

	var invalid InvalidError
	nowhere, zero := "nowhere", int64(0)
	if _, err := admin.UpdateProduct(ctx, p.ID, ProductChange{Category: &nowhere}); !errors.As(err, &invalid) {
		t.Errorf("unknown category: %v", err)
	}
	if _, err := admin.UpdateSKU(ctx, p.SKUs[0].ID, SKUChange{PricePaise: &zero}); !errors.As(err, &invalid) {
		t.Errorf("price 0: %v", err)
	}
	if _, err := admin.CreateSKU(ctx, p.ID, NewSKU{Code: "admintest-red", Name: "Again", PricePaise: 1}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("same code: %v", err)
	}
}
