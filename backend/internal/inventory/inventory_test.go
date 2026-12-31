package inventory

import (
	"context"
	"errors"
	"testing"
)

// The store is nil: bad input must be rejected before it is used.
func TestAdjustRejectsBadInput(t *testing.T) {
	const id = "01a2c855-c05f-776d-aaf8-83c000f55a03"
	good := Adjustment{SKUID: id, RequestID: id, Delta: 1, Reason: ReasonRestock}
	tests := []struct {
		change func(*Adjustment)
		want   error
	}{
		{func(a *Adjustment) { a.RequestID = "" }, ErrInvalidKey},
		{func(a *Adjustment) { a.SKUID = "1" }, ErrSKUNotFound},
		{func(a *Adjustment) { a.Delta = 0 }, ErrInvalidChange},
		{func(a *Adjustment) { a.Delta = -1 }, ErrInvalidChange}, // a restock only adds
		{func(a *Adjustment) { a.Delta = MaxStock + 1 }, ErrInvalidChange},
		{func(a *Adjustment) { a.Reason = "sale" }, ErrInvalidChange},
	}
	for i, tt := range tests {
		a := good
		tt.change(&a)
		if _, err := NewService(nil).Adjust(context.Background(), a); !errors.Is(err, tt.want) {
			t.Errorf("case %d: err = %v, want %v", i, err, tt.want)
		}
	}
}
