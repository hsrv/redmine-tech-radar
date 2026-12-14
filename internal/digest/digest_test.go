package digest

import (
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
}
