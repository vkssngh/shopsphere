package catalog

import (
	"context"
	"errors"
	"regexp"
)

// ErrProductNotFound is also the answer for a product that is hidden or has
// nothing to sell, so that the two cannot be told apart from outside.
var ErrProductNotFound = errors.New("product not found")

// The same rule as the CHECK on the slug columns.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Detail is everything a product page shows.
type Detail struct {
	ID          string
	Name        string
	Slug        string
	Brand       string
	Description string
	Breadcrumb  []CategoryRef // from the top category down to the product's own
	Images      []string      // URLs in display order
	SKUs        []SKU         // active ones only, cheapest first
}

// CategoryRef names a category.
type CategoryRef struct {
	Name string
	Slug string
}

// SKU is one thing that can be bought. The store fills the fields in this order.
type SKU struct {
	ID         string
	Code       string
	Name       string
	PricePaise int64
	InStock    bool // only a hint: checkout decides
}

// Category is one node of the category tree.
type Category struct {
	Name     string
	Slug     string
	Children []*Category
}

// CategoryRow is a category as stored. The store fills the fields in this order.
type CategoryRow struct {
	ID       string
	ParentID *string // nil for a top category
	Name     string
	Slug     string
}

// Product returns one product by its slug.
func (s *Service) Product(ctx context.Context, slug string) (Detail, error) {
	if !slugPattern.MatchString(slug) {
		return Detail{}, ErrProductNotFound
	}
	return s.store.ProductDetail(ctx, slug)
}

// Categories returns the top categories, each with everything below it.
func (s *Service) Categories(ctx context.Context) ([]*Category, error) {
	rows, err := s.store.AllCategories(ctx)
	if err != nil {
		return nil, err
	}
	return buildTree(rows), nil
}

// buildTree keeps the order of the rows. Categories that form a loop have no
// way down from the top, so they are left out.
func buildTree(rows []CategoryRow) []*Category {
	// First make every node, then connect them: a child may come before its parent.
	nodes := make(map[string]*Category, len(rows))
	for _, r := range rows {
		nodes[r.ID] = &Category{Name: r.Name, Slug: r.Slug}
	}
	var roots []*Category
	for _, r := range rows {
		if r.ParentID == nil {
			roots = append(roots, nodes[r.ID])
		} else if parent, ok := nodes[*r.ParentID]; ok {
			parent.Children = append(parent.Children, nodes[r.ID])
		}
	}
	return roots
}
