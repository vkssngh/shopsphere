package catalog

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCursor(t *testing.T) {
	const id = "01a2c855-c05f-776d-aaf8-83c000f55a03"
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

	want := Position{Time: time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC), ID: id}
	got, err := decodeCursor(SortNewest, encodeCursor(SortNewest, want))
	if err != nil || !got.Time.Equal(want.Time) || got.ID != id {
		t.Fatalf("newest: got %+v, err %v", got, err)
	}
	got, err = decodeCursor(SortPriceAsc, encodeCursor(SortPriceAsc, Position{Value: 49900, ID: id}))
	if err != nil || got.Value != 49900 {
		t.Fatalf("price: got %+v, err %v", got, err)
	}

	for _, bad := range []string{
		"%%%", enc("no separator"), enc("price_asc|cheap|" + id), enc("price_asc|1|1 OR 1=1"),
		encodeCursor(SortNewest, want), // a cursor of another sort
	} {
		if _, err := decodeCursor(SortPriceAsc, bad); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestListRejectsBadQuery(t *testing.T) {
	for _, q := range []Query{
		{Sort: "cheapest"}, {Sort: SortRelevance}, {MinPrice: -1}, {MinPrice: 2, MaxPrice: 1},
		{Text: strings.Repeat("a", 101)},
	} {
		q.Limit = 10
		if _, err := NewService(nil).List(context.Background(), q); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("%+v: err = %v", q, err)
		}
	}
}

func TestListRejectsBadLimit(t *testing.T) {
	for _, limit := range []int{-1, 0, 101} {
		if _, err := NewService(nil).List(context.Background(), Query{Limit: limit}); !errors.Is(err, ErrInvalidLimit) {
			t.Errorf("limit %d: err = %v", limit, err)
		}
	}
}
