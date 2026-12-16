package digest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func TestBuildSummaryAndTeamsCard(t *testing.T) {
	now := time.Now()
	items := []model.TechItem{
		{ID: 1, Name: "Go", RingID: "adopt", InvestigationStatus: model.StatusInvestigated, UpdatedOn: now.Add(-24 * time.Hour), CreatedOn: now.Add(-60 * 24 * time.Hour)},
		{ID: 2, Name: "Local LLM", RingID: "assess", InvestigationStatus: model.StatusUninvestigated, Votes: 8, CreatedOn: now.Add(-2 * 24 * time.Hour), UpdatedOn: now.Add(-2 * 24 * time.Hour)},
		{ID: 3, Name: "Bun", RingID: "assess", InvestigationStatus: model.StatusUninvestigated, Votes: 3, CreatedOn: now.Add(-1 * 24 * time.Hour), UpdatedOn: now.Add(-1 * 24 * time.Hour)},
		{ID: 4, Name: "Deno", RingID: "assess", InvestigationStatus: model.StatusUninvestigated, Votes: 1, CreatedOn: now.Add(-30 * 24 * time.Hour), UpdatedOn: now.Add(-30 * 24 * time.Hour)},
		{ID: 5, Name: "Old Done", RingID: "adopt", InvestigationStatus: model.StatusInvestigated, UpdatedOn: now.Add(-20 * 24 * time.Hour), CreatedOn: now.Add(-90 * 24 * time.Hour)},
	}

	s := BuildSummary(items, now, 7, 2)
	if len(s.NewlyInvestigated) != 1 || s.NewlyInvestigated[0].Name != "Go" {
		t.Fatalf("unexpected NewlyInvestigated: %+v", s.NewlyInvestigated)
	}
	if len(s.RingMoved) != 0 {
		t.Fatalf("expected 0 RingMoved, got %d", len(s.RingMoved))
	}
	if len(s.NewlyArchived) != 0 {
		t.Fatalf("expected 0 NewlyArchived, got %d", len(s.NewlyArchived))
	}
	if len(s.TopVotedUninvestigated) != 2 || s.TopVotedUninvestigated[0].Name != "Local LLM" || s.TopVotedUninvestigated[1].Name != "Bun" {
		t.Fatalf("unexpected TopVotedUninvestigated: %+v", s.TopVotedUninvestigated)
	}
	if len(s.NewlyAdded) != 2 {
		t.Fatalf("expected 2 NewlyAdded, got %d", len(s.NewlyAdded))
	}

	cfg := config.DefaultConfig()
	cfg.Digest.RadarPublicURL = "https://radar.company.local"
	card := BuildTeamsAdaptiveCard(cfg, s)
	if card["type"] != "message" {
		t.Fatalf("expected Teams message envelope, got %v", card["type"])
	}
	raw, _ := json.Marshal(card)
	bodyText := string(raw)
	if strings.Contains(bodyText, "が動いた技術") {
		t.Fatalf("expected RingMoved section to be omitted when empty")
	}
	if strings.Contains(bodyText, "アーカイブされた技術") {
		t.Fatalf("expected NewlyArchived section to be omitted when empty")
	}
}

func TestBuildSummaryWithRingMovedAndArchivedAndCustomFieldName(t *testing.T) {
	now := time.Now()
	items := []model.TechItem{
		{ID: 10, Name: "OpenTelemetry", RingID: "adopt", InvestigationStatus: model.StatusInvestigated, Movement: model.MovementUp, UpdatedOn: now.Add(-12 * time.Hour), CreatedOn: now.Add(-40 * 24 * time.Hour)},
		{ID: 11, Name: "Legacy CI", RingID: "hold", InvestigationStatus: model.StatusInvestigated, Movement: model.MovementDown, UpdatedOn: now.Add(-36 * time.Hour), CreatedOn: now.Add(-120 * 24 * time.Hour)},
		{ID: 12, Name: "uv", RingID: "trial", InvestigationStatus: model.StatusInvestigated, Movement: model.MovementNone, UpdatedOn: now.Add(-24 * time.Hour), CreatedOn: now.Add(-20 * 24 * time.Hour)},
		{ID: 13, Name: "Bower", RingID: "hold", Archived: true, RedmineStatusName: "アーカイブ", UpdatedOn: now.Add(-18 * time.Hour), CreatedOn: now.Add(-300 * 24 * time.Hour)},
		{ID: 14, Name: "Ancient Tool", RingID: "hold", Archived: true, RedmineStatusName: "アーカイブ", UpdatedOn: now.Add(-45 * 24 * time.Hour), CreatedOn: now.Add(-400 * 24 * time.Hour)},
	}

	s := BuildSummary(items, now, 7, 3)
	s.RingFieldName = "採用フェーズ"

	if len(s.RingMoved) != 2 {
		t.Fatalf("expected 2 RingMoved, got %d", len(s.RingMoved))
	}
	if len(s.NewlyInvestigated) != 1 || s.NewlyInvestigated[0].Name != "uv" {
		t.Fatalf("expected only non-moved uv in NewlyInvestigated, got %+v", s.NewlyInvestigated)
	}
	if len(s.NewlyArchived) != 1 || s.NewlyArchived[0].Name != "Bower" {
		t.Fatalf("expected only recent archived Bower in NewlyArchived, got %+v", s.NewlyArchived)
	}

	cfg := config.DefaultConfig()
	card := BuildTeamsAdaptiveCard(cfg, s)
	raw, _ := json.Marshal(card)
	bodyText := string(raw)

	for _, want := range []string{
		"今週「採用フェーズ」が動いた技術（2件）",
		"採用フェーズ: **Trial**",
		"⬆️ アップ → **Adopt**",
		"⬇️ ダウン → **Hold**",
		"今週アーカイブされた技術（1件）",
		"Bower（アーカイブ）",
	} {
		if !strings.Contains(bodyText, want) {
			t.Fatalf("expected Teams card to contain %q, got: %s", want, bodyText)
		}
	}
}
