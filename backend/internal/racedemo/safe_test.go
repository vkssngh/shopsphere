package racedemo

import "testing"

func TestSafeCounter(t *testing.T) {
	if got := Hammer(&SafeCounter{}, 1000); got != 1000 {
		t.Errorf("count = %d, want 1000", got)
	}
}
