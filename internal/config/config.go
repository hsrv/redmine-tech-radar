package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/hsrv/redmine-tech-radar/internal/model"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig  `yaml:"server"`
	DemoMode bool          `yaml:"demo_mode"`
	Redmine  RedmineConfig `yaml:"redmine"`
	Mapping  MappingConfig `yaml:"mapping"`
	Digest   DigestConfig  `yaml:"digest"`
}

type DigestConfig struct {
	WebhookURL     string `yaml:"webhook_url"`
	Days           int    `yaml:"days"`
	TopVotesLimit  int    `yaml:"top_votes_limit"`
	RadarPublicURL string `yaml:"radar_public_url"`
}

type ServerConfig struct {
	Listen            string             `yaml:"listen"`
	BasePath          string             `yaml:"base_path"`
	Title             string             `yaml:"title"`
	Nickname          string             `yaml:"nickname"`
	Icon              string             `yaml:"icon"` // emoji/symbol (e.g. "📡"), local image path (e.g. "./logo.png"), or http(s) URL
	DefaultTheme      string             `yaml:"default_theme"`
	RecentDays        int                `yaml:"recent_days"`
	TrustedUserHeader string             `yaml:"trusted_user_header"` // e.g. "X-Remote-User" (only trusted from trusted_proxies)
	TrustedProxies    []string           `yaml:"trusted_proxies"`
	MetricsFile       string             `yaml:"metrics_file"` // optional path to persist monthly access & user-skew stats (e.g. "./radar-metrics.json")
	RadarColors       *model.RadarColors `yaml:"radar_colors"`
}

// DisplayTitle returns Nickname if configured, otherwise falls back to Title.
func (s ServerConfig) DisplayTitle() string {
	if n := strings.TrimSpace(s.Nickname); n != "" {
		return n
	}
	return s.Title
}

type RedmineConfig struct {
	BaseURL               string `yaml:"base_url"`
	APIKey                string `yaml:"api_key"`
	ProjectID             string `yaml:"project_id"`
	TrackerID             int    `yaml:"tracker_id"`
	TextFormatting        string `yaml:"text_formatting"` // "auto", "markdown", or "textile"
	TimeoutSeconds        int    `yaml:"timeout_seconds"`
	CacheTTLSeconds       int    `yaml:"cache_ttl_seconds"`
	AllowCreate           bool   `yaml:"allow_create"`
	AllowVote             bool   `yaml:"allow_vote"`
	CreateDefaultStatusID int    `yaml:"create_default_status_id"`
	CreateRateLimitPerMin int    `yaml:"create_rate_limit_per_min"`
}

type MappingConfig struct {
	QuadrantSource  string            `yaml:"quadrant_source"` // "custom_field" or "category"
	QuadrantFieldID int               `yaml:"quadrant_field_id"`
	Quadrants       []QuadrantMapping `yaml:"quadrants"`

	RingFieldID   int           `yaml:"ring_field_id"`
	RingFieldName string        `yaml:"ring_field_name"` // optional override; auto-detected from Redmine custom field name if empty
	Rings         []RingMapping `yaml:"rings"`

	TagsFieldID  int `yaml:"tags_field_id"`  // optional: comma-separated or multi-value custom field
	VotesFieldID int `yaml:"votes_field_id"` // optional: integer custom field for +1 votes

	Statuses StatusMappings `yaml:"statuses"`
}

type QuadrantMapping struct {
	ID           string `yaml:"id"`
	Name         string `yaml:"name"`
	RedmineValue string `yaml:"redmine_value"`
}

type RingMapping struct {
	ID           string `yaml:"id"`
	Name         string `yaml:"name"`
	Description  string `yaml:"description"`
	RedmineValue string `yaml:"redmine_value"`
}

type StatusMappings struct {
	Uninvestigated StatusMapping `yaml:"uninvestigated"`
	Investigating  StatusMapping `yaml:"investigating"`
	Investigated   StatusMapping `yaml:"investigated"`
	Archived       StatusMapping `yaml:"archived"`
}

type StatusMapping struct {
	Label            string `yaml:"label"`
	RedmineStatusIDs []int  `yaml:"redmine_status_ids"`
}

// DefaultConfig returns sensible defaults, primarily useful for demo mode.
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Listen:         "127.0.0.1:8080",
			Title:          "IT Trend Tech Radar",
			DefaultTheme:   "default",
			RecentDays:     30,
			TrustedProxies: []string{"127.0.0.1", "::1"},
		},
		DemoMode: false,
		Redmine: RedmineConfig{
			TextFormatting:        "auto",
			TimeoutSeconds:        15,
			CacheTTLSeconds:       300,
			AllowCreate:           true,
			AllowVote:             true,
			CreateDefaultStatusID: 1,
			CreateRateLimitPerMin: 10,
		},
		Mapping: MappingConfig{
			QuadrantSource: "custom_field",
			Quadrants: []QuadrantMapping{
				{ID: "languages", Name: "Languages & Frameworks", RedmineValue: "Languages & Frameworks"},
				{ID: "platforms", Name: "Platforms & Infra", RedmineValue: "Platforms & Infra"},
				{ID: "tools", Name: "Tools", RedmineValue: "Tools"},
				{ID: "techniques", Name: "Techniques & AI", RedmineValue: "Techniques & AI"},
			},
			Rings: []RingMapping{
				{ID: "adopt", Name: "Adopt", Description: "実案件での積極採用を推奨", RedmineValue: "Adopt"},
				{ID: "trial", Name: "Trial", Description: "小規模・検証案件での試行を推奨", RedmineValue: "Trial"},
				{ID: "assess", Name: "Assess", Description: "価値・リスクを調査・評価中", RedmineValue: "Assess"},
				{ID: "hold", Name: "Hold", Description: "新規採用は見送り・注意が必要", RedmineValue: "Hold"},
			},
			Statuses: StatusMappings{
				Uninvestigated: StatusMapping{Label: "未調査", RedmineStatusIDs: []int{1}},
				Investigating:  StatusMapping{Label: "調査中", RedmineStatusIDs: []int{2}},
				Investigated:   StatusMapping{Label: "調査済み", RedmineStatusIDs: []int{3, 5}},
				Archived:       StatusMapping{Label: "アーカイブ", RedmineStatusIDs: []int{6}},
			},
		},
	}
}

// Load reads YAML configuration from path and applies environment overrides.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config file %q: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("parse config yaml: %w", err)
		}
	}

	applyEnvOverrides(cfg)
	applyDefaults(cfg)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("REDMINE_API_KEY")); v != "" {
		cfg.Redmine.APIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("REDMINE_BASE_URL")); v != "" {
		cfg.Redmine.BaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("REDMINE_PROJECT_ID")); v != "" {
		cfg.Redmine.ProjectID = v
	}
	if v := strings.TrimSpace(os.Getenv("RADAR_LISTEN")); v != "" {
		cfg.Server.Listen = v
	}
	if v := strings.TrimSpace(os.Getenv("RADAR_NICKNAME")); v != "" {
		cfg.Server.Nickname = v
	}
	if v := strings.TrimSpace(os.Getenv("RADAR_DEMO_MODE")); strings.EqualFold(v, "true") || v == "1" {
		cfg.DemoMode = true
	}
	if v := strings.TrimSpace(os.Getenv("DIGEST_WEBHOOK_URL")); v != "" {
		cfg.Digest.WebhookURL = v
	}
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Listen == "" {
		cfg.Server.Listen = "127.0.0.1:8080"
	}
	if cfg.Server.Title == "" {
		cfg.Server.Title = "IT Trend Tech Radar"
	}
	cfg.Server.Nickname = strings.TrimSpace(cfg.Server.Nickname)
	cfg.Server.Icon = strings.TrimSpace(cfg.Server.Icon)
	if cfg.Server.DefaultTheme == "" {
		cfg.Server.DefaultTheme = "default"
	}
	if cfg.Server.RecentDays <= 0 {
		cfg.Server.RecentDays = 30
	}
	if cfg.Digest.Days <= 0 {
		cfg.Digest.Days = 7
	}
	if cfg.Digest.TopVotesLimit <= 0 {
		cfg.Digest.TopVotesLimit = 3
	}
	cfg.Digest.RadarPublicURL = strings.TrimRight(strings.TrimSpace(cfg.Digest.RadarPublicURL), "/")
	if len(cfg.Server.TrustedProxies) == 0 {
		cfg.Server.TrustedProxies = []string{"127.0.0.1", "::1"}
	}
	if cfg.Redmine.TextFormatting == "" {
		cfg.Redmine.TextFormatting = "auto"
	}
	cfg.Redmine.TextFormatting = strings.ToLower(strings.TrimSpace(cfg.Redmine.TextFormatting))
	cfg.Server.BasePath = strings.TrimRight(cfg.Server.BasePath, "/")
	if cfg.Server.BasePath != "" && !strings.HasPrefix(cfg.Server.BasePath, "/") {
		cfg.Server.BasePath = "/" + cfg.Server.BasePath
	}

	if cfg.Redmine.TimeoutSeconds <= 0 {
		cfg.Redmine.TimeoutSeconds = 15
	}
	if cfg.Redmine.CacheTTLSeconds <= 0 {
		cfg.Redmine.CacheTTLSeconds = 300
	}
	if cfg.Redmine.CreateRateLimitPerMin <= 0 {
		cfg.Redmine.CreateRateLimitPerMin = 10
	}
	if cfg.Mapping.QuadrantSource == "" {
		cfg.Mapping.QuadrantSource = "custom_field"
	}
	if cfg.Mapping.Statuses.Uninvestigated.Label == "" {
		cfg.Mapping.Statuses.Uninvestigated.Label = "未調査"
	}
	if cfg.Mapping.Statuses.Investigating.Label == "" {
		cfg.Mapping.Statuses.Investigating.Label = "調査中"
	}
	if cfg.Mapping.Statuses.Investigated.Label == "" {
		cfg.Mapping.Statuses.Investigated.Label = "調査済み"
	}
	if cfg.Mapping.Statuses.Archived.Label == "" {
		cfg.Mapping.Statuses.Archived.Label = "アーカイブ"
	}
	cfg.Redmine.BaseURL = strings.TrimRight(cfg.Redmine.BaseURL, "/")
}

func (c *Config) Validate() error {
	if len(c.Mapping.Quadrants) == 0 || len(c.Mapping.Quadrants) > 4 {
		return errors.New("mapping.quadrants must contain between 1 and 4 quadrants")
	}
	if len(c.Mapping.Rings) == 0 || len(c.Mapping.Rings) > 6 {
		return errors.New("mapping.rings must contain between 1 and 6 rings")
	}
	if c.Redmine.TextFormatting != "auto" && c.Redmine.TextFormatting != "markdown" && c.Redmine.TextFormatting != "textile" {
		return fmt.Errorf("redmine.text_formatting must be 'auto', 'markdown', or 'textile', got %q", c.Redmine.TextFormatting)
	}
	if c.Server.RadarColors != nil {
		if err := validateRadarColors(c.Server.RadarColors); err != nil {
			return err
		}
	}
	if c.DemoMode {
		return nil
	}

	if c.Redmine.BaseURL == "" {
		return errors.New("redmine.base_url is required when demo_mode is false")
	}
	u, err := url.Parse(c.Redmine.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("redmine.base_url must be a valid http(s) URL, got %q", c.Redmine.BaseURL)
	}
	if c.Redmine.APIKey == "" {
		return errors.New("redmine.api_key (or REDMINE_API_KEY env) is required when demo_mode is false")
	}
	if c.Redmine.ProjectID == "" {
		return errors.New("redmine.project_id is required when demo_mode is false")
	}
	if c.Mapping.QuadrantSource != "custom_field" && c.Mapping.QuadrantSource != "category" {
		return fmt.Errorf("mapping.quadrant_source must be 'custom_field' or 'category', got %q", c.Mapping.QuadrantSource)
	}
	return nil
}

var hexColorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

func validateRadarColors(rc *model.RadarColors) error {
	check := func(name, val string) error {
		if val == "" {
			return nil
		}
		if !hexColorRe.MatchString(val) {
			return fmt.Errorf("server.radar_colors.%s must be a valid hex color (#RGB or #RRGGBB), got %q", name, val)
		}
		return nil
	}
	for i, bg := range rc.RingBackgrounds {
		if err := check(fmt.Sprintf("ring_backgrounds[%d]", i), bg); err != nil {
			return err
		}
	}
	fields := []struct{ name, val string }{
		{"ring_stroke", rc.RingStroke},
		{"axis_stroke", rc.AxisStroke},
		{"label_color", rc.LabelColor},
		{"investigated_fill", rc.InvestigatedFill},
		{"investigated_stroke", rc.InvestigatedStroke},
		{"investigating_fill", rc.InvestigatingFill},
		{"investigating_stroke", rc.InvestigatingStroke},
		{"uninvestigated_fill", rc.UninvestigatedFill},
		{"uninvestigated_stroke", rc.UninvestigatedStroke},
		{"selected_stroke", rc.SelectedStroke},
	}
	for _, f := range fields {
		if err := check(f.name, f.val); err != nil {
			return err
		}
	}
	return nil
}
