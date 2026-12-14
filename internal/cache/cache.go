package cache

import (
	"sync"
	"time"
)

// TTLCache holds a single cached value with expiration.
type TTLCache[T any] struct {
	mu        sync.RWMutex
	value     T
	hasValue  bool
	expiresAt time.Time
	ttl       time.Duration
}

func New[T any](ttl time.Duration) *TTLCache[T] {
	return &TTLCache[T]{ttl: ttl}
}

func (c *TTLCache[T]) Get() (T, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.hasValue || time.Now().After(c.expiresAt) {
		var zero T
		return zero, false
	}
	return c.value, true
}

func (c *TTLCache[T]) Set(v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value = v
	c.hasValue = true
	c.expiresAt = time.Now().Add(c.ttl)
}

func (c *TTLCache[T]) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero T
	c.value = zero
	c.hasValue = false
	c.expiresAt = time.Time{}
}
