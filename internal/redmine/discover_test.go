package redmine

import (
	"strings"
	"testing"
)

func TestRenderConfigYAML(t *testing.T) {
	info := DemoDiscoveryInfo()
	yamlOut := RenderConfigYAML(info)

	expectedSnippets := []string{
		`base_url: "https://redmine.example.local"`,
		`project_id: "tech-trends"`,
		`tracker_id: 1`,
		`quadrant_field_id: 10`,
		`ring_field_id: 11`,
		`tags_field_id: 12`,
		`movement_field_id: 13`,
		`votes_field_id: 14`,
		`redmine_status_ids: [3, 5]`,
	}
	for _, s := range expectedSnippets {
		if !strings.Contains(yamlOut, s) {
			t.Fatalf("expected generated YAML to contain %q, got:\n%s", s, yamlOut)
		}
	}
}
