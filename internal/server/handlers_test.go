package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
)

func TestRadarAndCreateFlow(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DemoMode = true
	provider := redmine.NewDemoProvider(cfg)
	srv := New(cfg, provider, nil)
	handler := srv.Handler()

	// 1. GET /api/radar
	req := httptest.NewRequest(http.MethodGet, "/api/radar", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected security headers")
	}

	var payload model.RadarPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode radar: %v", err)
	}
	initialCount := len(payload.Items)
	if initialCount == 0 {
		t.Fatalf("expected demo items")
	}

	// 2. POST /api/items with invalid URL should fail
	badBody := []byte(`{"name":"Zig","referenceUrl":"javascript:alert(1)"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/items", bytes.NewReader(badBody))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript URL, got %d", rec.Code)
	}

	// 3. POST /api/items valid
	goodBody := []byte(`{"name":"Zig","quadrantId":"languages","reason":"C代替として検証","referenceUrl":"https://ziglang.org/","requester":"Tester"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/items", bytes.NewReader(goodBody))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. GET /api/radar should reflect invalidated cache and new item
	req = httptest.NewRequest(http.MethodGet, "/api/radar", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode radar after create: %v", err)
	}
	if len(payload.Items) != initialCount+1 {
		t.Fatalf("expected %d items, got %d", initialCount+1, len(payload.Items))
	}
}
