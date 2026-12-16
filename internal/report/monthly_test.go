package report

import (
	"strings"
	"testing"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/metrics"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func TestBuildMonthlyReportAndFormatting(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	store, _ := metrics.Open("")
	store.Record(now, "radar", "user:alice")
	store.Record(now, "radar", "user:alice")
	store.Record(now, "detail", "user:alice")
	store.Record(now, "radar", "user:bob")
	store.Record(now, "radar", "user:carol")
	store.Record(now, "radar", "user:dave")

	details := []model.TechItemDetail{
		{
			TechItem: model.TechItem{
				ID:                  1,
				Name:                "Go",
				InvestigationStatus: model.StatusInvestigated,
				CreatedOn:           time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC),
				UpdatedOn:           time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC),
			},
			Author: "alice",
			Journals: []model.Journal{
				{ID: 1, Author: "bob", Notes: "良い", CreatedOn: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)},
			},
		},
		{
			TechItem: model.TechItem{
				ID:                  2,
				Name:                "MCP",
				InvestigationStatus: model.StatusUninvestigated,
				CreatedOn:           time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC),
				UpdatedOn:           time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC),
			},
			Author: "carol",
		},
	}

	rows := BuildMonthlyReport(details, store, now, 2)
	if len(rows) != 2 {
		t.Fatalf("expected 2 months, got %d", len(rows))
	}
	nov, dec := rows[0], rows[1]
	if nov.Month != "2026-11" || nov.Created != 1 || nov.UniqueAuthors != 1 {
		t.Fatalf("unexpected Nov row: %+v", nov)
	}
	if dec.Month != "2026-12" || dec.Created != 1 || dec.Investigated != 1 || dec.Comments != 1 {
		t.Fatalf("unexpected Dec row: %+v", dec)
	}
	if dec.RadarViews != 5 || dec.DetailViews != 1 || dec.UniqueViewers != 4 || dec.ViewerTop3SharePct != 83 {
		t.Fatalf("unexpected Dec access metrics: %+v", dec)
	}

	md := FormatMarkdown(rows)
	if !strings.Contains(md, "| 2026-12 |") || !strings.Contains(md, "4人 (83%)") {
		t.Fatalf("unexpected Markdown output:\n%s", md)
	}

	csvOut := FormatCSV(rows)
	if !strings.Contains(csvOut, "viewer_top3_share_pct") || !strings.Contains(csvOut, "2026-12,1,1,100,1,1,1,100,5,1,4,83") {
		t.Fatalf("unexpected CSV output:\n%s", csvOut)
	}
}
