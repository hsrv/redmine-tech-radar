package metrics

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRecordAndFlushReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "radar-metrics.json")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	store.Record(now, "radar", "user:alice")
	store.Record(now, "detail", "user:alice")
	store.Record(now, "radar", "user:bob")
	store.Record(now, "vote", "user:bob")

	if err := store.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatalf("Re-open failed: %v", err)
	}
	snap := reloaded.Snapshot("2026-12")
	if snap.RadarViews != 2 || snap.DetailViews != 1 || snap.Votes != 1 {
		t.Fatalf("unexpected reloaded stats: %+v", snap)
	}
	if snap.Users["user:alice"].TotalViews() != 2 {
		t.Fatalf("expected alice total views 2, got %d", snap.Users["user:alice"].TotalViews())
	}
}

func TestTopNShare(t *testing.T) {
	// Concentrated: 1 user holds 80% of 10 actions, top 3 hold 100%
	u, pct := TopNShare(map[string]int{"alice": 8, "bob": 1, "carol": 1}, 3)
	if u != 3 || pct != 100 {
		t.Fatalf("expected (3, 100), got (%d, %d)", u, pct)
	}

	// Distributed across 6 equal users: top 3 hold 50%
	u2, pct2 := TopNShare(map[string]int{"u1": 2, "u2": 2, "u3": 2, "u4": 2, "u5": 2, "u6": 2}, 3)
	if u2 != 6 || pct2 != 50 {
		t.Fatalf("expected (6, 50), got (%d, %d)", u2, pct2)
	}
}
