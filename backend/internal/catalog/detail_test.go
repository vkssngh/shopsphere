package catalog

import (
	"context"
	"errors"
	"testing"
)

func TestBuildTree(t *testing.T) {
	ptr := func(s string) *string { return &s }
	roots := buildTree([]CategoryRow{
		{ID: "3", ParentID: ptr("2"), Slug: "shirts"}, // before its parent
		{ID: "1", Slug: "fashion"},
		{ID: "2", ParentID: ptr("1"), Slug: "men"},
		{ID: "4", ParentID: ptr("5"), Slug: "loop-a"},
		{ID: "5", ParentID: ptr("4"), Slug: "loop-b"},
	})
	if len(roots) != 1 || roots[0].Slug != "fashion" || len(roots[0].Children) != 1 ||
		roots[0].Children[0].Slug != "men" || roots[0].Children[0].Children[0].Slug != "shirts" {
		t.Fatalf("roots = %+v", roots)
	}
}

// The store is nil: bad input must be rejected before it is used.
func TestBadInputNeverReachesTheStore(t *testing.T) {
	ctx, service := context.Background(), NewService(nil)
	for _, slug := range []string{"", "UPPER", "a b", "a\x00", "\xff"} {
		if _, err := service.Product(ctx, slug); !errors.Is(err, ErrProductNotFound) {
			t.Errorf("product %q: err = %v", slug, err)
		}
		if slug == "" {
			continue // no category filter
		}
		if _, err := service.List(ctx, Query{Category: slug, Limit: 10}); !errors.Is(err, ErrCategoryNotFound) {
			t.Errorf("category %q: err = %v", slug, err)
		}
	}
	for _, text := range []string{"a\x00b", "\xff"} {
		if _, err := service.List(ctx, Query{Text: text, Limit: 10}); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("text %q: err = %v", text, err)
		}
	}
}
