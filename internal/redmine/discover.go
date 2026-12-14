package redmine

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/hsrv/redmine-tech-radar/internal/config"
)

// DiscoveryInfo holds metadata discovered from a Redmine instance for generating config.yaml.
type DiscoveryInfo struct {
	BaseURL      string
	ProjectID    string
	Projects     []DiscoveredProject
	Trackers     []DiscoveredRef
	Statuses     []DiscoveredStatus
	CustomFields []DiscoveredRef
}

type DiscoveredProject struct {
	ID         int
	Identifier string
	Name       string
}

type DiscoveredRef struct {
	ID   int
	Name string
}

type DiscoveredStatus struct {
	ID       int
	Name     string
	IsClosed bool
}

// Discover inspects a Redmine instance and gathers projects, trackers, statuses, and custom fields.
func Discover(ctx context.Context, baseURL, apiKey, projectID string) (*DiscoveryInfo, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("redmine URL is required (-redmine-url or REDMINE_BASE_URL)")
	}
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid redmine URL: %q", baseURL)
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("REDMINE_API_KEY environment variable is required")
	}

	tmpCfg := config.DefaultConfig()
	tmpCfg.Redmine.BaseURL = baseURL
	tmpCfg.Redmine.APIKey = apiKey
	tmpCfg.Redmine.ProjectID = projectID
	client := NewClient(tmpCfg)

	info := &DiscoveryInfo{
		BaseURL:   baseURL,
		ProjectID: strings.TrimSpace(projectID),
	}

	// 1. Projects
	var projResp struct {
		Projects []struct {
			ID         int    `json:"id"`
			Identifier string `json:"identifier"`
			Name       string `json:"name"`
		} `json:"projects"`
	}
	if err := client.doJSON(ctx, http.MethodGet, baseURL+"/projects.json?limit=50", nil, &projResp); err == nil {
		for _, p := range projResp.Projects {
			info.Projects = append(info.Projects, DiscoveredProject{
				ID:         p.ID,
				Identifier: p.Identifier,
				Name:       p.Name,
			})
		}
		if info.ProjectID == "" && len(info.Projects) > 0 {
			info.ProjectID = info.Projects[0].Identifier
		}
	}

	// 2. Trackers
	var trResp struct {
		Trackers []redmineRef `json:"trackers"`
	}
	if err := client.doJSON(ctx, http.MethodGet, baseURL+"/trackers.json", nil, &trResp); err == nil {
		for _, t := range trResp.Trackers {
			info.Trackers = append(info.Trackers, DiscoveredRef{ID: t.ID, Name: t.Name})
		}
	}

	// 3. Issue statuses
	var stResp struct {
		Statuses []struct {
			ID       int    `json:"id"`
			Name     string `json:"name"`
			IsClosed bool   `json:"is_closed"`
		} `json:"issue_statuses"`
	}
	if err := client.doJSON(ctx, http.MethodGet, baseURL+"/issue_statuses.json", nil, &stResp); err == nil {
		for _, s := range stResp.Statuses {
			info.Statuses = append(info.Statuses, DiscoveredStatus{
				ID:       s.ID,
				Name:     s.Name,
				IsClosed: s.IsClosed,
			})
		}
	}

	// 4. Custom fields from sample issues (works even with non-admin Bot API key)
	cfMap := map[int]string{}
	if info.ProjectID != "" {
		q := url.Values{}
		q.Set("project_id", info.ProjectID)
		q.Set("status_id", "*")
		q.Set("limit", "10")
		var issResp issuesResponse
		if err := client.doJSON(ctx, http.MethodGet, baseURL+"/issues.json?"+q.Encode(), nil, &issResp); err == nil {
			for _, iss := range issResp.Issues {
				for _, cf := range iss.CustomFields {
					cfMap[cf.ID] = cf.Name
				}
			}
		}
	}
	// Also try /custom_fields.json if the API key has admin permission
	var cfResp struct {
		CustomFields []struct {
			ID             int    `json:"id"`
			Name           string `json:"name"`
			CustomizedType string `json:"customized_type"`
		} `json:"custom_fields"`
	}
	if err := client.doJSON(ctx, http.MethodGet, baseURL+"/custom_fields.json", nil, &cfResp); err == nil {
		for _, cf := range cfResp.CustomFields {
			if cf.CustomizedType == "" || cf.CustomizedType == "issue" {
				cfMap[cf.ID] = cf.Name
			}
		}
	}

	for id, name := range cfMap {
		info.CustomFields = append(info.CustomFields, DiscoveredRef{ID: id, Name: name})
	}
	sort.Slice(info.CustomFields, func(i, j int) bool {
		return info.CustomFields[i].ID < info.CustomFields[j].ID
	})

	if len(info.Projects) == 0 && len(info.Trackers) == 0 && len(info.Statuses) == 0 {
		return nil, fmt.Errorf("could not fetch metadata from %s (check URL and REDMINE_API_KEY)", baseURL)
	}

	return info, nil
}

// DemoDiscoveryInfo returns sample discovery metadata for testing -demo -discover-redmine.
func DemoDiscoveryInfo() *DiscoveryInfo {
	return &DiscoveryInfo{
		BaseURL:   "https://redmine.example.local",
		ProjectID: "tech-trends",
		Projects: []DiscoveredProject{
			{ID: 1, Identifier: "tech-trends", Name: "IT Trend Investigation"},
			{ID: 2, Identifier: "infra-ops", Name: "Infrastructure Ops"},
		},
		Trackers: []DiscoveredRef{
			{ID: 1, Name: "技術調査"},
			{ID: 2, Name: "タスク"},
		},
		Statuses: []DiscoveredStatus{
			{ID: 1, Name: "新規", IsClosed: false},
			{ID: 2, Name: "進行中", IsClosed: false},
			{ID: 3, Name: "解決", IsClosed: false},
			{ID: 5, Name: "終了", IsClosed: true},
		},
		CustomFields: []DiscoveredRef{
			{ID: 10, Name: "Quadrant"},
			{ID: 11, Name: "Ring"},
			{ID: 12, Name: "Tags"},
			{ID: 14, Name: "Votes"},
		},
	}
}

// RenderConfigYAML builds a ready-to-edit config.yaml template from DiscoveryInfo.
func RenderConfigYAML(info *DiscoveryInfo) string {
	projectID := info.ProjectID
	if projectID == "" {
		projectID = "tech-trends"
	}

	trackerID := 1
	if len(info.Trackers) > 0 {
		trackerID = info.Trackers[0].ID
	}

	var uninvIDs, ingIDs, doneIDs, archIDs []int
	for _, s := range info.Statuses {
		lower := strings.ToLower(s.Name)
		if strings.Contains(s.Name, "却下") || strings.Contains(s.Name, "アーカイブ") || strings.Contains(lower, "reject") || strings.Contains(lower, "archiv") {
			archIDs = append(archIDs, s.ID)
		} else if s.IsClosed || strings.Contains(s.Name, "完了") || strings.Contains(s.Name, "終了") || strings.Contains(s.Name, "解決") || strings.Contains(lower, "closed") || strings.Contains(lower, "resolved") || strings.Contains(lower, "done") {
			doneIDs = append(doneIDs, s.ID)
		} else if strings.Contains(s.Name, "進行") || strings.Contains(s.Name, "調査中") || strings.Contains(lower, "progress") {
			ingIDs = append(ingIDs, s.ID)
		} else {
			uninvIDs = append(uninvIDs, s.ID)
		}
	}
	if len(uninvIDs) == 0 {
		uninvIDs = []int{1}
	}
	if len(ingIDs) == 0 {
		ingIDs = []int{2}
	}
	if len(doneIDs) == 0 {
		doneIDs = []int{3, 5}
	}
	if len(archIDs) == 0 {
		archIDs = []int{6}
	}

	guessCF := func(keywords ...string) int {
		for _, cf := range info.CustomFields {
			lower := strings.ToLower(cf.Name)
			for _, kw := range keywords {
				if strings.Contains(lower, kw) {
					return cf.ID
				}
			}
		}
		return 0
	}

	quadrantCF := guessCF("quadrant", "象限", "カテゴリ", "category", "領域")
	ringCF := guessCF("ring", "リング", "評価", "adopt", "フェーズ")
	tagsCF := guessCF("tag", "タグ", "キーワード")
	votesCF := guessCF("vote", "票", "気になる")

	var b strings.Builder
	b.WriteString("# Auto-generated by: redmine-tech-radar -discover-redmine\n")
	b.WriteString("# Review the IDs below and pass REDMINE_API_KEY via environment variable.\n\n")

	if len(info.Projects) > 0 {
		b.WriteString("# Discovered Projects:\n")
		for _, p := range info.Projects {
			b.WriteString(fmt.Sprintf("#   - %s (id=%d, name=%s)\n", p.Identifier, p.ID, p.Name))
		}
		b.WriteString("\n")
	}

	b.WriteString("server:\n")
	b.WriteString("  listen: \"127.0.0.1:8080\"\n")
	b.WriteString("  base_path: \"\"\n")
	b.WriteString("  title: \"IT Trend Tech Radar\"\n")
	b.WriteString("  nickname: \"\"  # Optional short display name (e.g. \"TechRadar\")\n")
	b.WriteString("  default_theme: \"default\"\n")
	b.WriteString("  recent_days: 30\n")
	b.WriteString("  # trusted_user_header: \"X-Remote-User\"\n")
	b.WriteString("  trusted_proxies: [\"127.0.0.1\", \"::1\"]\n\n")

	b.WriteString("demo_mode: false\n\n")

	b.WriteString("redmine:\n")
	b.WriteString(fmt.Sprintf("  base_url: %q\n", info.BaseURL))
	b.WriteString("  api_key: \"\"  # Set REDMINE_API_KEY env var instead of writing here\n")
	b.WriteString(fmt.Sprintf("  project_id: %q\n", projectID))
	if len(info.Trackers) > 0 {
		b.WriteString("  # Discovered Trackers:\n")
		for _, t := range info.Trackers {
			b.WriteString(fmt.Sprintf("  #   - id=%d (%s)\n", t.ID, t.Name))
		}
	}
	b.WriteString(fmt.Sprintf("  tracker_id: %d\n", trackerID))
	b.WriteString("  text_formatting: \"auto\"  # \"auto\", \"markdown\", or \"textile\"\n")
	b.WriteString("  timeout_seconds: 15\n")
	b.WriteString("  cache_ttl_seconds: 300\n")
	b.WriteString("  allow_create: true\n")
	b.WriteString("  allow_vote: true\n")
	b.WriteString(fmt.Sprintf("  create_default_status_id: %d\n", uninvIDs[0]))
	b.WriteString("  create_rate_limit_per_min: 10\n\n")

	b.WriteString("mapping:\n")
	if len(info.CustomFields) > 0 {
		b.WriteString("  # Discovered Issue Custom Fields:\n")
		for _, cf := range info.CustomFields {
			b.WriteString(fmt.Sprintf("  #   - id=%d (%s)\n", cf.ID, cf.Name))
		}
	} else {
		b.WriteString("  # No custom fields detected yet. Create issue custom fields in Redmine and set their IDs below.\n")
	}
	b.WriteString("  quadrant_source: \"custom_field\"\n")
	b.WriteString(fmt.Sprintf("  quadrant_field_id: %d\n", quadrantCF))
	b.WriteString("  quadrants:\n")
	b.WriteString("    - id: \"languages\"\n      name: \"Languages & Frameworks\"\n      redmine_value: \"Languages & Frameworks\"\n")
	b.WriteString("    - id: \"platforms\"\n      name: \"Platforms & Infra\"\n      redmine_value: \"Platforms & Infra\"\n")
	b.WriteString("    - id: \"tools\"\n      name: \"Tools\"\n      redmine_value: \"Tools\"\n")
	b.WriteString("    - id: \"techniques\"\n      name: \"Techniques & AI\"\n      redmine_value: \"Techniques & AI\"\n\n")

	b.WriteString(fmt.Sprintf("  ring_field_id: %d\n", ringCF))
	b.WriteString(fmt.Sprintf("  tags_field_id: %d\n", tagsCF))
	b.WriteString(fmt.Sprintf("  votes_field_id: %d\n", votesCF))
	b.WriteString("  rings:\n")
	b.WriteString("    - id: \"adopt\"\n      name: \"Adopt\"\n      description: \"実案件での積極採用を推奨\"\n      redmine_value: \"Adopt\"\n")
	b.WriteString("    - id: \"trial\"\n      name: \"Trial\"\n      description: \"小規模・検証案件での試行を推奨\"\n      redmine_value: \"Trial\"\n")
	b.WriteString("    - id: \"assess\"\n      name: \"Assess\"\n      description: \"価値・リスクを調査・評価中\"\n      redmine_value: \"Assess\"\n")
	b.WriteString("    - id: \"hold\"\n      name: \"Hold\"\n      description: \"新規採用は見送り・注意が必要\"\n      redmine_value: \"Hold\"\n\n")

	if len(info.Statuses) > 0 {
		b.WriteString("  # Discovered Issue Statuses:\n")
		for _, s := range info.Statuses {
			b.WriteString(fmt.Sprintf("  #   - id=%d (%s, closed=%v)\n", s.ID, s.Name, s.IsClosed))
		}
	}
	b.WriteString("  statuses:\n")
	b.WriteString(fmt.Sprintf("    uninvestigated:\n      label: \"未調査\"\n      redmine_status_ids: [%s]\n", joinInts(uninvIDs)))
	b.WriteString(fmt.Sprintf("    investigating:\n      label: \"調査中\"\n      redmine_status_ids: [%s]\n", joinInts(ingIDs)))
	b.WriteString(fmt.Sprintf("    investigated:\n      label: \"調査済み\"\n      redmine_status_ids: [%s]\n", joinInts(doneIDs)))
	b.WriteString(fmt.Sprintf("    archived:\n      label: \"アーカイブ\"\n      redmine_status_ids: [%s]\n\n", joinInts(archIDs)))

	b.WriteString("digest:\n")
	b.WriteString("  webhook_url: \"\"  # Set DIGEST_WEBHOOK_URL env var\n")
	b.WriteString("  days: 7\n")
	b.WriteString("  top_votes_limit: 3\n")
	b.WriteString("  radar_public_url: \"\"\n")

	return b.String()
}

func joinInts(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}
