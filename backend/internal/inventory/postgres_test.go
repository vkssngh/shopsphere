package inventory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"shopsphere/internal/database"
)

func TestAdjustAgainstDatabase(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, url, 8)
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
			`DELETE FROM stock_movements WHERE sku_id IN (SELECT id FROM skus WHERE code LIKE 'stocktest-%')`,
			`DELETE FROM inventory WHERE sku_id IN (SELECT id FROM skus WHERE code LIKE 'stocktest-%')`,
			`DELETE FROM skus WHERE code LIKE 'stocktest-%'`,
			`DELETE FROM products WHERE slug = 'stocktest'`,
			`DELETE FROM categories WHERE slug = 'stocktest'`,
			`DELETE FROM tax_classes WHERE name = 'stocktest'`,
			`DELETE FROM users WHERE email = 'stocktest@example.com'`,
		} {
			exec(sql)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	exec(`INSERT INTO categories (name, slug) VALUES ('S', 'stocktest')`)
	exec(`INSERT INTO tax_classes (name) VALUES ('stocktest')`)
	exec(`INSERT INTO products (category_id, tax_class_id, name, slug)
		SELECT c.id, t.id, 'S', 'stocktest' FROM categories c, tax_classes t
		WHERE c.slug = 'stocktest' AND t.name = 'stocktest'`)
	exec(`INSERT INTO skus (product_id, code, name, price_paise)
		SELECT id, 'stocktest-a', 'a', 100 FROM products WHERE slug = 'stocktest'`)
	var skuID, adminID string
	if err := pool.QueryRow(ctx, `SELECT id FROM skus WHERE code = 'stocktest-a'`).Scan(&skuID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, role)
		VALUES ('stocktest@example.com', 'x', 'admin') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}

	service := NewService(NewPostgresStore(pool))
	key := func(n int) string { return fmt.Sprintf("00000000-0000-7000-8000-%012d", n) }
	adjust := func(n, delta int) (Stock, error) {
		return service.Adjust(ctx, Adjustment{SKUID: skuID, Delta: delta, Reason: ReasonAdjustment, RequestID: key(n), ActorID: adminID})
	}
	// together runs f at the same moment in 10 goroutines.
	together := func(f func(i int)) {
		var wg sync.WaitGroup
		for i := range 10 {
			wg.Go(func() { f(i) })
		}
		wg.Wait()
	}
	onHand := func() (stock, movements int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT on_hand, (SELECT count(*) FROM stock_movements WHERE sku_id = $1)
			FROM inventory WHERE sku_id = $1`, skuID).Scan(&stock, &movements); err != nil {
			t.Fatal(err)
		}
		return stock, movements
	}

	// Ten different changes: none may be lost.
	together(func(i int) {
		if _, err := adjust(i, 5); err != nil {
			t.Error(err)
		}
	})
	if stock, movements := onHand(); stock != 50 || movements != 10 {
		t.Fatalf("different keys: stock %d, movements %d", stock, movements)
	}

	// The same request ten times: applied once.
	var mu sync.Mutex
	applied := 0
	together(func(int) {
		s, err := adjust(100, 7)
		if err != nil {
			t.Error(err)
		} else if !s.Replayed {
			mu.Lock()
			applied++
			mu.Unlock()
		}
	})
	if stock, movements := onHand(); stock != 57 || movements != 11 || applied != 1 {
		t.Fatalf("same key: stock %d, movements %d, applied %d", stock, movements, applied)
	}

	if _, err := adjust(100, 8); !errors.Is(err, ErrRequestReused) {
		t.Errorf("reused key: %v", err)
	}
	exec(`UPDATE inventory SET reserved = 50 WHERE sku_id IN (SELECT id FROM skus WHERE code = 'stocktest-a')`)
	if _, err := adjust(101, -8); !errors.Is(err, ErrStockLimit) {
		t.Errorf("below reserved: %v", err)
	}
	if stock, movements := onHand(); stock != 57 || movements != 11 {
		t.Errorf("after refusals: stock %d, movements %d", stock, movements)
	}
	if _, err := service.Adjust(ctx, Adjustment{SKUID: key(999), Delta: 1, Reason: ReasonRestock, RequestID: key(102), ActorID: adminID}); !errors.Is(err, ErrSKUNotFound) {
		t.Errorf("unknown sku: %v", err)
	}
}
