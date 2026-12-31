// Package catalog lists and searches the products of the shop.
package catalog

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DefaultLimit  = 20
	MaxLimit      = 100
	maxTextLength = 100
)

// The ways a list can be ordered.
const (
	SortNewest    = "newest"
	SortPriceAsc  = "price_asc"
	SortPriceDesc = "price_desc"
	SortRelevance = "relevance" // only with a search text
)

var (
	ErrInvalidCursor    = errors.New("invalid cursor")
	ErrInvalidLimit     = errors.New("limit must be from 1 to 100")
	ErrInvalidQuery     = errors.New("invalid search, price or sort")
	ErrCategoryNotFound = errors.New("category not found")
)

// Product is one entry of a product list. The store fills the fields in this order.
type Product struct {
	ID            string
	Name          string
	Slug          string
	Brand         string
	Category      string // slug
	MinPricePaise int64  // cheapest active SKU
	InStock       bool   // only a hint: checkout decides
	CreatedAt     time.Time
	Rank          int64 // how well it matches; 0 unless sorted by relevance
}

// Position is the last product of a page. The next page starts after it.
type Position struct {
	Value int64     // price or rank, for those sorts
	Time  time.Time // creation time, for newest
	ID    string    // decides between equal values
}

// Query says which products to list. Zero values mean "no filter".
type Query struct {
	Text     string // search words
	Category string // slug; includes its subcategories
	MinPrice int64  // paise
	MaxPrice int64  // paise
	InStock  bool
	Sort     string // empty: relevance with a text, newest without
	Cursor   string // empty means the first page
	Limit    int
}

// Filter is a checked Query, ready for the store.
type Filter struct {
	Text        string
	CategoryIDs []string
	MinPrice    int64
	MaxPrice    int64
	InStock     bool
	Sort        string
}

// Page is one page of products.
type Page struct {
	Items      []Product
	NextCursor string // empty on the last page
}

// Store reads the catalog. PostgresStore is the real one.
type Store interface {
	// ProductDetail returns ErrProductNotFound for anything that cannot be shown.
	ProductDetail(ctx context.Context, slug string) (Detail, error)
	// AllCategories returns every category, ordered by name.
	AllCategories(ctx context.Context) ([]CategoryRow, error)
	// CategoryIDs returns the category and everything below it.
	CategoryIDs(ctx context.Context, slug string) ([]string, error)
	// Products returns up to limit products after the position, in the order
	// of the filter. A nil position means the start.
	Products(ctx context.Context, f Filter, after *Position, limit int) ([]Product, error)
}

// Service holds the rules for browsing.
type Service struct{ store Store }

// NewService returns a Service that reads from store.
func NewService(store Store) *Service { return &Service{store: store} }

// List returns one page of products.
func (s *Service) List(ctx context.Context, q Query) (Page, error) {
	if q.Limit < 1 || q.Limit > MaxLimit {
		return Page{}, ErrInvalidLimit
	}
	f := Filter{Text: strings.TrimSpace(q.Text), MinPrice: q.MinPrice, MaxPrice: q.MaxPrice, InStock: q.InStock, Sort: q.Sort}
	if f.Sort == "" {
		f.Sort = SortNewest
		if f.Text != "" {
			f.Sort = SortRelevance
		}
	}
	switch f.Sort {
	case SortNewest, SortPriceAsc, SortPriceDesc:
	case SortRelevance:
		if f.Text == "" {
			return Page{}, ErrInvalidQuery
		}
	default:
		return Page{}, ErrInvalidQuery
	}
	// Postgres refuses text with a zero byte or broken UTF-8. That is the
	// client's mistake, so it must not become an internal error.
	if !utf8.ValidString(f.Text) || strings.ContainsRune(f.Text, 0) ||
		utf8.RuneCountInString(f.Text) > maxTextLength || f.MinPrice < 0 || f.MaxPrice < 0 ||
		(f.MaxPrice > 0 && f.MinPrice > f.MaxPrice) {
		return Page{}, ErrInvalidQuery
	}

	var after *Position
	if q.Cursor != "" {
		p, err := decodeCursor(f.Sort, q.Cursor)
		if err != nil {
			return Page{}, err
		}
		after = &p
	}
	if q.Category != "" {
		if !slugPattern.MatchString(q.Category) {
			return Page{}, ErrCategoryNotFound
		}
		ids, err := s.store.CategoryIDs(ctx, q.Category)
		if err != nil {
			return Page{}, err
		}
		f.CategoryIDs = ids
	}

	// One extra row tells whether there is a next page, without a COUNT.
	items, err := s.store.Products(ctx, f, after, q.Limit+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: items}
	if len(items) > q.Limit {
		page.Items = items[:q.Limit]
		page.NextCursor = encodeCursor(f.Sort, position(f.Sort, page.Items[q.Limit-1]))
	}
	return page, nil
}

func position(sort string, p Product) Position {
	switch sort {
	case SortPriceAsc, SortPriceDesc:
		return Position{Value: p.MinPricePaise, ID: p.ID}
	case SortRelevance:
		return Position{Value: p.Rank, ID: p.ID}
	default:
		return Position{Time: p.CreatedAt, ID: p.ID}
	}
}

// A cursor is opaque to clients. It remembers its sort, because a position in
// one order means nothing in another.
func encodeCursor(sort string, p Position) string {
	key := strconv.FormatInt(p.Value, 10)
	if sort == SortNewest {
		key = p.Time.UTC().Format(time.RFC3339Nano)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(sort + "|" + key + "|" + p.ID))
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// The cursor comes from the client, so it is checked like any other input.
func decodeCursor(sort, cursor string) (Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return Position{}, ErrInvalidCursor
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || parts[0] != sort || !uuidPattern.MatchString(parts[2]) {
		return Position{}, ErrInvalidCursor
	}
	p := Position{ID: parts[2]}
	if sort == SortNewest {
		p.Time, err = time.Parse(time.RFC3339Nano, parts[1])
	} else {
		p.Value, err = strconv.ParseInt(parts[1], 10, 64)
	}
	if err != nil {
		return Position{}, ErrInvalidCursor
	}
	return p, nil
}
