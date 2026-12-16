package metrics

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// UserCounts holds monthly action counts for a single user/client key.
type UserCounts struct {
	RadarViews  int `json:"radarViews,omitempty"`
	DetailViews int `json:"detailViews,omitempty"`
	Votes       int `json:"votes,omitempty"`
	Creates     int `json:"creates,omitempty"`
}

// TotalViews returns combined radar + detail views for a user.
func (u UserCounts) TotalViews() int {
	return u.RadarViews + u.DetailViews
}

// MonthStats holds aggregated access metrics for a single YYYY-MM month.
type MonthStats struct {
	RadarViews  int                   `json:"radarViews"`
	DetailViews int                   `json:"detailViews"`
	Votes       int                   `json:"votes"`
	Creates     int                   `json:"creates"`
	Users       map[string]UserCounts `json:"users,omitempty"`
}

type persistedData struct {
	Months map[string]*MonthStats `json:"months"`
}

// Store records lightweight monthly access counts and per-user skew without external dependencies.
type Store struct {
	mu        sync.Mutex
	path      string
	months    map[string]*MonthStats
	dirty     bool
	lastSaved time.Time
}

// Open loads an existing metrics JSON file if present, or initializes an empty store.
// If path is empty, the store operates in memory only.
func Open(path string) (*Store, error) {
	s := &Store{
		path:   path,
		months: make(map[string]*MonthStats),
	}
	if path == "" {
		return s, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return s, nil
	}
	var pd persistedData
	if err := json.Unmarshal(raw, &pd); err != nil {
		return nil, err
	}
	if pd.Months != nil {
		s.months = pd.Months
	}
	return s, nil
}

// Record increments a metric for the given event ("radar", "detail", "vote", "create") and user key.
func (s *Store) Record(now time.Time, event, userKey string) {
	if s == nil {
		return
	}
	ym := now.Format("2006-01")
	if userKey == "" {
		userKey = "anonymous"
	}

	s.mu.Lock()
	ms, ok := s.months[ym]
	if !ok {
		ms = &MonthStats{Users: make(map[string]UserCounts)}
		s.months[ym] = ms
	}
	if ms.Users == nil {
		ms.Users = make(map[string]UserCounts)
	}
	uc := ms.Users[userKey]
	switch event {
	case "radar":
		ms.RadarViews++
		uc.RadarViews++
	case "detail":
		ms.DetailViews++
		uc.DetailViews++
	case "vote":
		ms.Votes++
		uc.Votes++
	case "create":
		ms.Creates++
		uc.Creates++
	}
	ms.Users[userKey] = uc
	s.dirty = true

	shouldSave := s.path != "" && time.Since(s.lastSaved) >= 10*time.Second
	s.mu.Unlock()

	if shouldSave {
		_ = s.Flush()
	}
}

// Snapshot returns a copy of MonthStats for the given YYYY-MM month.
func (s *Store) Snapshot(ym string) MonthStats {
	if s == nil {
		return MonthStats{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ms, ok := s.months[ym]
	if !ok {
		return MonthStats{}
	}
	cp := *ms
	cp.Users = make(map[string]UserCounts, len(ms.Users))
	for k, v := range ms.Users {
		cp.Users[k] = v
	}
	return cp
}

// Flush atomically writes the current metrics snapshot to disk if path is configured and dirty.
func (s *Store) Flush() error {
	if s == nil || s.path == "" {
		return nil
	}
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	encoded, err := json.MarshalIndent(persistedData{Months: s.months}, "", "  ")
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.dirty = false
	s.lastSaved = time.Now()
	path := s.path
	s.mu.Unlock()

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// TopNShare computes unique actor count and the percentage share (0-100) held by the top N actors.
// A high Top-3 share indicates usage is concentrated among a small number of users.
func TopNShare(counts map[string]int, n int) (unique int, topSharePct int) {
	if len(counts) == 0 {
		return 0, 0
	}
	vals := make([]int, 0, len(counts))
	total := 0
	for _, c := range counts {
		if c <= 0 {
			continue
		}
		vals = append(vals, c)
		total += c
	}
	if total == 0 {
		return 0, 0
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i] > vals[j] })
	limit := n
	if limit > len(vals) {
		limit = len(vals)
	}
	topSum := 0
	for i := 0; i < limit; i++ {
		topSum += vals[i]
	}
	pct := int(math.Round(float64(topSum) * 100.0 / float64(total)))
	return len(vals), pct
}
