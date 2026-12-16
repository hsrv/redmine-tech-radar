package cache

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTTLCacheSingleflight(t *testing.T) {
	c := New[string](time.Minute)

	var calls atomic.Int32
	var wg sync.WaitGroup
	const workers = 10

	results := make([]string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			v, err := c.GetOrFetch(context.Background(), func(ctx context.Context) (string, error) {
				calls.Add(1)
				time.Sleep(30 * time.Millisecond)
				return "fresh-value", nil
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			results[idx] = v
		}(i)
	}
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 fetch call via singleflight, got %d", got)
	}
	for i, r := range results {
		if r != "fresh-value" {
			t.Fatalf("worker %d got %q, want %q", i, r, "fresh-value")
		}
	}
}

func TestTTLCacheStaleFetchDoesNotOverwriteInvalidation(t *testing.T) {
	c := New[string](time.Minute)

	fetchStarted := make(chan struct{})
	releaseFetch := make(chan struct{})

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.GetOrFetch(context.Background(), func(ctx context.Context) (string, error) {
			close(fetchStarted)
			<-releaseFetch
			return "stale-value", nil
		})
	}()

	<-fetchStarted
	c.Invalidate()
	close(releaseFetch)
	<-done

	if v, ok := c.Get(); ok {
		t.Fatalf("expected stale fetch not to populate cache after Invalidate, but got %q", v)
	}
}

func TestTTLCacheUpdateIfPresent(t *testing.T) {
	c := New[int](time.Minute)
	if c.UpdateIfPresent(func(v *int) { *v = 99 }) {
		t.Fatalf("expected UpdateIfPresent to return false when cache is empty")
	}

	c.Set(5)
	if !c.UpdateIfPresent(func(v *int) { *v++ }) {
		t.Fatalf("expected UpdateIfPresent to succeed")
	}
	if v, ok := c.Get(); !ok || v != 6 {
		t.Fatalf("expected updated value 6, got %d (ok=%v)", v, ok)
	}
}
