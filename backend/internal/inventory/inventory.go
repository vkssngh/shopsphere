// Package inventory changes stock.
package inventory

import (
	"context"
	"errors"
	"regexp"
)

// MaxStock is the most units of one SKU the shop can record.
const MaxStock = 1_000_000

// Why an admin may change stock. 'sale' and 'cancel' belong to orders.
const (
	ReasonRestock    = "restock"    // goods arrived: only adds
	ReasonAdjustment = "adjustment" // counting mistake, damage: adds or removes
)

var (
	ErrSKUNotFound   = errors.New("sku not found")
	ErrInvalidChange = errors.New("delta must be a non-zero whole number within 1000000, reason restock (positive) or adjustment")
	ErrStockLimit    = errors.New("stock cannot go below the reserved quantity or above 1000000")
	ErrRequestReused = errors.New("this Idempotency-Key was used for a different change")
	ErrInvalidKey    = errors.New("Idempotency-Key header must be a UUID")
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Adjustment is one manual change of stock.
type Adjustment struct {
	SKUID     string
	Delta     int
	Reason    string
	RequestID string // chosen by the client; a retry sends the same one
	ActorID   string // the admin
}

// Stock is the stock of one SKU after a change.
type Stock struct {
	SKUID    string
	OnHand   int
	Reserved int
	Replayed bool // true when the request had already been applied
}

// Store applies changes. PostgresStore is the real one.
type Store interface {
	Adjust(ctx context.Context, a Adjustment) (Stock, error)
}

// Service holds the rules.
type Service struct{ store Store }

// NewService returns a Service that writes to store.
func NewService(store Store) *Service { return &Service{store: store} }

// Adjust changes the stock of a SKU once per request ID.
func (s *Service) Adjust(ctx context.Context, a Adjustment) (Stock, error) {
	if !uuidPattern.MatchString(a.RequestID) {
		return Stock{}, ErrInvalidKey
	}
	if !uuidPattern.MatchString(a.SKUID) {
		return Stock{}, ErrSKUNotFound
	}
	known := a.Reason == ReasonAdjustment || (a.Reason == ReasonRestock && a.Delta > 0)
	if !known || a.Delta == 0 || a.Delta > MaxStock || a.Delta < -MaxStock {
		return Stock{}, ErrInvalidChange
	}
	return s.store.Adjust(ctx, a)
}
