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

	// 5. POST /api/items/101/vote increments vote count
	req = httptest.NewRequest(http.MethodPost, "/api/items/101/vote", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on vote, got %d: %s", rec.Code, rec.Body.String())
	}
	var voteResp model.VoteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &voteResp); err != nil {
		t.Fatalf("decode vote resp: %v", err)
	}
	if voteResp.Votes != 6 {
		t.Fatalf("expected 6 votes (5+1), got %d", voteResp.Votes)
	}
}

func TestTrustedUserHeaderSecurity(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DemoMode = true
	cfg.Server.TrustedUserHeader = "X-Remote-User"
	cfg.Server.TrustedProxies = []string{"127.0.0.1"}

	srv := New(cfg, redmine.NewDemoProvider(cfg), nil)
	handler := srv.Handler()

	// From trusted proxy (127.0.0.1) -> DOMAIN\yamada becomes yamada
	req := httptest.NewRequest(http.MethodGet, "/api/radar", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-Remote-User", `CORP\yamada`)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var p1 model.RadarPayload
	_ = json.Unmarshal(rec.Body.Bytes(), &p1)
	if p1.CurrentUser != "yamada" {
		t.Fatalf("expected trusted user 'yamada', got %q", p1.CurrentUser)
	}

	// From untrusted IP -> header must be ignored
	req2 := httptest.NewRequest(http.MethodGet, "/api/radar", nil)
	req2.RemoteAddr = "192.168.1.99:54321"
	req2.Header.Set("X-Remote-User", "spoofed_admin")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	var p2 model.RadarPayload
	_ = json.Unmarshal(rec2.Body.Bytes(), &p2)
	if p2.CurrentUser != "" {
		t.Fatalf("expected empty user from untrusted IP, got %q", p2.CurrentUser)
	}
}

func TestSkillAPIs(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DemoMode = true
	srv := New(cfg, redmine.NewDemoProvider(cfg), nil)
	handler := srv.Handler()

	// 1. GET /api/meta
	req := httptest.NewRequest(http.MethodGet, "/api/meta", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/meta, got %d", rec.Code)
	}
	var meta model.MetaPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if len(meta.Quadrants) != 4 || meta.TextFormatting != "auto" {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// 2. POST /api/items with description, tags, ringId, and status -> 201
	body := []byte(`{"name":"DuckDB","quadrantId":"platforms","ringId":"trial","status":"investigated","description":"## 概要\n高速分析DB","tags":["sql","analytics"]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/items", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created model.TechItem
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.RingID != "trial" || created.InvestigationStatus != model.StatusInvestigated {
		t.Fatalf("expected ring=trial and status=investigated, got ring=%s status=%s", created.RingID, created.InvestigationStatus)
	}

	// 3. GET /api/attachments/502 serves demo PNG inline
	req = httptest.NewRequest(http.MethodGet, "/api/attachments/502", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for demo attachment image, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected image/png, got %q", ct)
	}
	if rec.Body.Len() < 50 {
		t.Fatalf("expected non-empty PNG body, got %d bytes", rec.Body.Len())
	}
}

func TestProxyRateLimitPerUser(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DemoMode = true
	cfg.Redmine.CreateRateLimitPerMin = 1
	cfg.Server.TrustedUserHeader = "X-Remote-User"
	cfg.Server.TrustedProxies = []string{"127.0.0.1"}

	srv := New(cfg, redmine.NewDemoProvider(cfg), nil)
	handler := srv.Handler()

	// Alice votes once via IIS proxy (127.0.0.1) -> 200
	req1 := httptest.NewRequest(http.MethodPost, "/api/items/101/vote", nil)
	req1.RemoteAddr = "127.0.0.1:50001"
	req1.Header.Set("X-Remote-User", `CORP\alice`)
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 for alice first vote, got %d", rec1.Code)
	}

	// Alice votes a second time within 1 min -> 429
	req2 := httptest.NewRequest(http.MethodPost, "/api/items/101/vote", nil)
	req2.RemoteAddr = "127.0.0.1:50002"
	req2.Header.Set("X-Remote-User", `CORP\alice`)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for alice second vote, got %d", rec2.Code)
	}

	// Bob votes via the same IIS proxy (127.0.0.1) -> must NOT be blocked by alice -> 200
	req3 := httptest.NewRequest(http.MethodPost, "/api/items/101/vote", nil)
	req3.RemoteAddr = "127.0.0.1:50003"
	req3.Header.Set("X-Remote-User", `CORP\bob`)
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for bob first vote behind proxy, got %d", rec3.Code)
	}
}
