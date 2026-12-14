package redmine

import (
	"testing"
	"time"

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
	if item.Archived {
		t.Fatalf("expected non-archived item")
	}

	iss.Status = redmineRef{ID: 6, Name: "却下"}
	archivedItem := mapIssueToItem(cfg, iss)
	if !archivedItem.Archived {
		t.Fatalf("expected status ID 6 to be mapped as archived")
	}
}

func TestDetectRingMovementFromJournals(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Mapping.RingFieldID = 11
	now := time.Now()
	cutoff := now.Add(-30 * 24 * time.Hour)

	// 1. Assess -> Trial within cutoff => MovementUp
	journalsUp := []redmineJournal{
		{
			ID:        1,
			CreatedOn: now.Add(-5 * 24 * time.Hour).Format(time.RFC3339),
			Details: []redmineJournalDetail{
				{Property: "cf", Name: "11", OldValue: "Assess", NewValue: "Trial"},
			},
		},
	}
	if mv := detectRingMovementFromJournals(cfg, journalsUp, "trial", cutoff); mv != model.MovementUp {
		t.Fatalf("expected MovementUp, got %q", mv)
	}

	// 2. Trial -> Hold within cutoff => MovementDown
	journalsDown := []redmineJournal{
		{
			ID:        2,
			CreatedOn: now.Add(-2 * 24 * time.Hour).Format(time.RFC3339),
			Details: []redmineJournalDetail{
				{Property: "cf", Name: "11", OldValue: "Trial", NewValue: "Hold"},
			},
		},
	}
	if mv := detectRingMovementFromJournals(cfg, journalsDown, "hold", cutoff); mv != model.MovementDown {
		t.Fatalf("expected MovementDown, got %q", mv)
	}

	// 3. Change older than cutoff => MovementNone
	journalsOld := []redmineJournal{
		{
			ID:        3,
			CreatedOn: now.Add(-60 * 24 * time.Hour).Format(time.RFC3339),
			Details: []redmineJournalDetail{
				{Property: "cf", Name: "11", OldValue: "Assess", NewValue: "Adopt"},
			},
		},
	}
	if mv := detectRingMovementFromJournals(cfg, journalsOld, "adopt", cutoff); mv != model.MovementNone {
		t.Fatalf("expected MovementNone for old journal, got %q", mv)
	}

	// 4. Changed and reverted back to same ring => MovementNone
	journalsRevert := []redmineJournal{
		{
			ID:        4,
			CreatedOn: now.Add(-3 * 24 * time.Hour).Format(time.RFC3339),
			Details: []redmineJournalDetail{
				{Property: "cf", Name: "11", OldValue: "Assess", NewValue: "Trial"},
			},
		},
		{
			ID:        5,
			CreatedOn: now.Add(-1 * 24 * time.Hour).Format(time.RFC3339),
			Details: []redmineJournalDetail{
				{Property: "cf", Name: "11", OldValue: "Trial", NewValue: "Assess"},
			},
		},
	}
	if mv := detectRingMovementFromJournals(cfg, journalsRevert, "assess", cutoff); mv != model.MovementNone {
		t.Fatalf("expected MovementNone when reverted, got %q", mv)
	}
}
