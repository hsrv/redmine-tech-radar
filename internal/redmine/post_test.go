package redmine

import (
	"testing"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func TestBuildRichIssuePayloadAndDupCheck(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Redmine.ProjectID = "tech-trends"
	cfg.Redmine.TrackerID = 1
	cfg.Mapping.QuadrantFieldID = 10
	cfg.Mapping.RingFieldID = 11
	cfg.Mapping.TagsFieldID = 12
	cfg.Mapping.MovementFieldID = 13

	payload, err := BuildRichIssuePayload(cfg, PostIssueInput{
		Name:        "DuckDB",
		QuadrantID:  "platforms",
		RingID:      "trial",
		Status:      "investigated",
		Tags:        []string{"#analytics", "sql"},
		Movement:    "new",
		Description: "## 概要\n高速なインプロセス分析DB",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	issue := payload["issue"].(map[string]interface{})
	if issue["subject"] != "DuckDB" {
		t.Fatalf("unexpected subject: %v", issue["subject"])
	}
	if issue["status_id"] != 3 {
		t.Fatalf("expected status_id 3 (investigated), got %v", issue["status_id"])
	}
	cfs := issue["custom_fields"].([]map[string]interface{})
	if len(cfs) != 4 {
		t.Fatalf("expected 4 custom fields, got %d", len(cfs))
	}

	existing := []model.TechItem{
		{ID: 1, Name: "DuckDB (In-Process OLAP)"},
		{ID: 2, Name: "PostgreSQL"},
	}
	dups := FindDuplicateCandidates(existing, "duckdb")
	if len(dups) != 1 || dups[0].ID != 1 {
		t.Fatalf("expected duplicate ID 1, got %+v", dups)
	}
}
