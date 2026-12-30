// Package racedemo is a learning example of a data race and its fix.
// The application does not use it.
package racedemo

import "sync"

// UnsafeCounter is wrong on purpose: goroutines change n without any lock.
type UnsafeCounter struct {
	n int
}

// Inc adds one. It reads n, adds, and writes back: three separate steps.
func (c *UnsafeCounter) Inc() { c.n++ }

// Value returns the current count.
func (c *UnsafeCounter) Value() int { return c.n }

// SafeCounter protects n with a mutex.
type SafeCounter struct {
	mu sync.Mutex
	n  int
}

// Inc adds one while holding the lock.
func (c *SafeCounter) Inc() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
}

// Value returns the current count.
func (c *SafeCounter) Value() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// Counter is anything that can be incremented and read.
type Counter interface {
	Inc()
	Value() int
}

// Hammer increments c from many goroutines and returns the final value.
func Hammer(c Counter, goroutines int) int {
	var wg sync.WaitGroup
	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Inc()
		}()
	}
	wg.Wait()
	return c.Value()
}
