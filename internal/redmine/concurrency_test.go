package redmine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func TestVoteItemConcurrentNoLostUpdates(t *testing.T) {
	var mu sync.Mutex
	votes := 10
	lockVersion := 1

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			mu.Lock()
			v := votes
			lv := lockVersion
			mu.Unlock()
			time.Sleep(10 * time.Millisecond) // amplify race window if unlocked
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"issue": map[string]interface{}{
					"id":           101,
					"lock_version": lv,
					"project":      map[string]interface{}{"id": 1, "name": "radar"},
					"custom_fields": []map[string]interface{}{
						{"id": 14, "name": "Votes", "value": strconv.Itoa(v)},
					},
				},
			})
		case http.MethodPut:
			var body struct {
				Issue struct {
					LockVersion  int `json:"lock_version"`
					CustomFields []struct {
						ID    int    `json:"id"`
						Value string `json:"value"`
					} `json:"custom_fields"`
				} `json:"issue"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)

			mu.Lock()
			defer mu.Unlock()
			if body.Issue.LockVersion != lockVersion {
				w.WriteHeader(http.StatusConflict)
				return
			}
			for _, cf := range body.Issue.CustomFields {
				if cf.ID == 14 {
					parsed, _ := strconv.Atoi(cf.Value)
					votes = parsed
					lockVersion++
				}
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	cfg := config.DefaultConfig()
	cfg.Redmine.BaseURL = srv.URL
	cfg.Redmine.APIKey = "test-key"
	cfg.Redmine.ProjectID = "1"
	cfg.Mapping.VotesFieldID = 14

	client := NewClient(cfg)

	const voters = 8
	var wg sync.WaitGroup
	errs := make(chan error, voters)
	for i := 0; i < voters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.VoteItem(context.Background(), 101, "user"); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("unexpected VoteItem error: %v", err)
	}

	mu.Lock()
	finalVotes := votes
	mu.Unlock()
	if finalVotes != 10+voters {
		t.Fatalf("expected %d votes with zero lost updates, got %d", 10+voters, finalVotes)
	}
}

func TestVoteItemRetriesOnOptimisticLockConflict(t *testing.T) {
	var putCount atomic.Int32
	votes := 3
	lockVersion := 5

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"issue": map[string]interface{}{
					"id":           202,
					"lock_version": lockVersion,
					"project":      map[string]interface{}{"id": 1, "name": "radar"},
					"custom_fields": []map[string]interface{}{
						{"id": 14, "name": "Votes", "value": strconv.Itoa(votes)},
					},
				},
			})
		case http.MethodPut:
			n := putCount.Add(1)
			if n == 1 {
				// Simulate concurrent direct edit in Redmine causing 409 Conflict.
				votes = 4
				lockVersion = 6
				w.WriteHeader(http.StatusConflict)
				return
			}
			votes = 5
			lockVersion = 7
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	cfg := config.DefaultConfig()
	cfg.Redmine.BaseURL = srv.URL
	cfg.Redmine.APIKey = "test-key"
	cfg.Redmine.ProjectID = "1"
	cfg.Mapping.VotesFieldID = 14

	client := NewClient(cfg)
	got, err := client.VoteItem(context.Background(), 202, "alice")
	if err != nil {
		t.Fatalf("expected retry to succeed, got error: %v", err)
	}
	if got != 5 {
		t.Fatalf("expected retried vote count 5, got %d", got)
	}
	if putCount.Load() != 2 {
		t.Fatalf("expected 2 PUT attempts (1 conflict + 1 success), got %d", putCount.Load())
	}
}

func TestListItemsMovementMemoization(t *testing.T) {
	now := time.Now().UTC()
	created := now.Add(-10 * 24 * time.Hour).Format(time.RFC3339)
	updated := now.Add(-2 * time.Hour).Format(time.RFC3339)

	var journalRequests atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/issues.json" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"issues": []map[string]interface{}{
					{
						"id":         301,
						"project":    map[string]interface{}{"id": 1, "name": "radar"},
						"status":     map[string]interface{}{"id": 3, "name": "調査済み"},
						"subject":    "OpenTelemetry",
						"created_on": created,
						"updated_on": updated,
						"custom_fields": []map[string]interface{}{
							{"id": 1, "name": "象限", "value": "Platforms & Infra"},
							{"id": 2, "name": "採用フェーズ", "value": "Adopt"},
						},
					},
				},
				"total_count": 1,
				"offset":      0,
				"limit":       100,
			})
			return
		}
		if r.URL.Path == "/issues/301.json" {
			journalRequests.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"issue": map[string]interface{}{
					"id": 301,
					"journals": []map[string]interface{}{
						{
							"id":         1,
							"created_on": updated,
							"details": []map[string]interface{}{
								{"property": "cf", "name": "2", "old_value": "Trial", "new_value": "Adopt"},
							},
						},
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	cfg := config.DefaultConfig()
	cfg.Redmine.BaseURL = srv.URL
	cfg.Redmine.APIKey = "test-key"
	cfg.Redmine.ProjectID = "1"
	cfg.Mapping.QuadrantFieldID = 1
	cfg.Mapping.RingFieldID = 2

	client := NewClient(cfg)

	items1, err := client.ListItems(context.Background())
	if err != nil {
		t.Fatalf("first ListItems failed: %v", err)
	}
	if len(items1) != 1 || items1[0].Movement != model.MovementUp {
		t.Fatalf("expected MovementUp on first fetch, got %+v", items1)
	}
	if got := client.RingFieldName(); got != "採用フェーズ" {
		t.Fatalf("expected RingFieldName 採用フェーズ, got %q", got)
	}
	if journalRequests.Load() != 1 {
		t.Fatalf("expected 1 journal request on first fetch, got %d", journalRequests.Load())
	}

	// Second ListItems with unchanged updated_on should reuse memoized movement with 0 journal fetches.
	items2, err := client.ListItems(context.Background())
	if err != nil {
		t.Fatalf("second ListItems failed: %v", err)
	}
	if len(items2) != 1 || items2[0].Movement != model.MovementUp {
		t.Fatalf("expected MovementUp from memoized cache, got %+v", items2)
	}
	if journalRequests.Load() != 1 {
		t.Fatalf("expected 0 additional journal requests on second fetch, total got %d", journalRequests.Load())
	}
}
