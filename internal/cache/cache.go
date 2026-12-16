package cache

import (
	"context"
	"sync"
	"time"
)

type inflightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// TTLCache holds a single cached value with expiration, singleflight deduplication,
// and generation tracking to prevent stale fetches from overwriting newer invalidations.
type TTLCache[T any] struct {
	mu         sync.RWMutex
	value      T
	hasValue   bool
	expiresAt  time.Time
	ttl        time.Duration
	generation uint64

	fetchMu  sync.Mutex
	inflight *inflightCall[T]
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

// SetIfGeneration stores v only if the cache generation has not changed since gen was observed.
func (c *TTLCache[T]) SetIfGeneration(v T, gen uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.generation != gen {
		return false
	}
	c.value = v
	c.hasValue = true
	c.expiresAt = time.Now().Add(c.ttl)
	return true
}

// Generation returns the current invalidation generation counter.
func (c *TTLCache[T]) Generation() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.generation
}

// UpdateIfPresent atomically updates the cached value if it is currently present and unexpired.
func (c *TTLCache[T]) UpdateIfPresent(fn func(*T)) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasValue || time.Now().After(c.expiresAt) {
		return false
	}
	fn(&c.value)
	return true
}

func (c *TTLCache[T]) Invalidate() {
	c.mu.Lock()
	c.generation++
	var zero T
	c.value = zero
	c.hasValue = false
	c.expiresAt = time.Time{}
	c.mu.Unlock()

	// Detach any currently running fetch so subsequent callers start a fresh fetch.
	c.fetchMu.Lock()
	c.inflight = nil
	c.fetchMu.Unlock()
}

// GetOrFetch returns the cached value if valid; otherwise coalesces concurrent callers
// into a single fetchFn invocation (singleflight) and stores the result only if no
// Invalidate() occurred while the fetch was running.
func (c *TTLCache[T]) GetOrFetch(ctx context.Context, fetchFn func(context.Context) (T, error)) (T, error) {
	if v, ok := c.Get(); ok {
		return v, nil
	}

	c.fetchMu.Lock()
	// Double-check cache after acquiring fetchMu.
	if v, ok := c.Get(); ok {
		c.fetchMu.Unlock()
		return v, nil
	}
	if call := c.inflight; call != nil {
		c.fetchMu.Unlock()
		select {
		case <-call.done:
			return call.val, call.err
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}

	gen := c.Generation()
	call := &inflightCall[T]{done: make(chan struct{})}
	c.inflight = call
	c.fetchMu.Unlock()

	val, err := fetchFn(ctx)
	call.val = val
	call.err = err
	if err == nil {
		c.SetIfGeneration(val, gen)
	}

	c.fetchMu.Lock()
	if c.inflight == call {
		c.inflight = nil
	}
	c.fetchMu.Unlock()
	close(call.done)

	return val, err
}
