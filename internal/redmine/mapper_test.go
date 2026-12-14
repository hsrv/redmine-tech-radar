package redmine

import (
	"testing"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func TestMapIssueToItem(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Redmine.BaseURL = "https://redmine.example.local"
	cfg.Mapping.QuadrantFieldID = 10
	cfg.Mapping.RingFieldID = 11

	iss := redmineIssue{
		ID:          42,
		Subject:     "  Rust  ",
		Description: "## 概要\nメモリ安全なシステムプログラミング言語\n詳細...",
		Status:      redmineRef{ID: 3, Name: "完了"},
		UpdatedOn:   "2026-12-01T10:00:00Z",
		CustomFields: []redmineCustomField{
			{ID: 10, Name: "Quadrant", Value: "Languages & Frameworks"},
			{ID: 11, Name: "Ring", Value: "Trial"},
		},
	}

	item := mapIssueToItem(cfg, iss)
	if item.ID != 42 {
		t.Fatalf("expected ID 42, got %d", item.ID)
	}
	if item.Name != "Rust" {
		t.Fatalf("expected trimmed Name 'Rust', got %q", item.Name)
	}
	if item.QuadrantID != "languages" {
		t.Fatalf("expected quadrant 'languages', got %q", item.QuadrantID)
	}
	if item.RingID != "trial" {
		t.Fatalf("expected ring 'trial', got %q", item.RingID)
	}
	if item.InvestigationStatus != model.StatusInvestigated {
		t.Fatalf("expected investigated status, got %q", item.InvestigationStatus)
	}
	if item.RedmineURL != "https://redmine.example.local/issues/42" {
		t.Fatalf("unexpected url: %q", item.RedmineURL)
	}
}
