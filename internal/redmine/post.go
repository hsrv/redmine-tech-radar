package redmine

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

// PostIssueInput is the JSON schema accepted by `redmine-tech-radar -post-issue`.
type PostIssueInput struct {
	Name        string   `json:"name"`
	QuadrantID  string   `json:"quadrantId"`
	RingID      string   `json:"ringId"`
	Status      string   `json:"status"` // "uninvestigated", "investigating", "investigated"
	Tags        []string `json:"tags"`
	Movement    string   `json:"movement"` // "new", "up", "down", "none"
	Description string   `json:"description"`
}

// FindDuplicateCandidates returns existing radar items whose names closely match candidateName.
func FindDuplicateCandidates(existing []model.TechItem, candidateName string) []model.TechItem {
	norm := normalizeForDup(candidateName)
	if len([]rune(norm)) < 2 {
		return nil
	}
	var matches []model.TechItem
	for _, it := range existing {
		itemNorm := normalizeForDup(it.Name)
		if itemNorm == "" {
			continue
		}
		if strings.Contains(itemNorm, norm) || strings.Contains(norm, itemNorm) {
			matches = append(matches, it)
		}
	}
	return matches
}

func normalizeForDup(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// BuildRichIssuePayload converts PostIssueInput into a Redmine POST /issues.json body using config mappings.
func BuildRichIssuePayload(cfg *config.Config, in PostIssueInput) (map[string]interface{}, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}

	issueBody := map[string]interface{}{
		"project_id":  cfg.Redmine.ProjectID,
		"subject":     name,
		"description": in.Description,
	}
	if cfg.Redmine.TrackerID > 0 {
		issueBody["tracker_id"] = cfg.Redmine.TrackerID
	}

	statusID := resolveStatusIDForPost(cfg, in.Status)
	if statusID > 0 {
		issueBody["status_id"] = statusID
	}

	var customFields []map[string]interface{}
	if in.QuadrantID != "" && cfg.Mapping.QuadrantSource == "custom_field" && cfg.Mapping.QuadrantFieldID > 0 {
		if qVal := findQuadrantRedmineValue(cfg, in.QuadrantID); qVal != "" {
			customFields = append(customFields, map[string]interface{}{
				"id":    cfg.Mapping.QuadrantFieldID,
				"value": qVal,
			})
		}
	}
	if in.RingID != "" && cfg.Mapping.RingFieldID > 0 {
		if rVal := findRingRedmineValue(cfg, in.RingID); rVal != "" {
			customFields = append(customFields, map[string]interface{}{
				"id":    cfg.Mapping.RingFieldID,
				"value": rVal,
			})
		}
	}
	if len(in.Tags) > 0 && cfg.Mapping.TagsFieldID > 0 {
		cleaned := make([]string, 0, len(in.Tags))
		for _, t := range in.Tags {
			if s := strings.TrimSpace(strings.TrimPrefix(t, "#")); s != "" {
				cleaned = append(cleaned, s)
			}
		}
		if len(cleaned) > 0 {
			customFields = append(customFields, map[string]interface{}{
				"id":    cfg.Mapping.TagsFieldID,
				"value": strings.Join(cleaned, ", "),
			})
		}
	}
	if in.Movement != "" && cfg.Mapping.MovementFieldID > 0 {
		customFields = append(customFields, map[string]interface{}{
			"id":    cfg.Mapping.MovementFieldID,
			"value": strings.ToLower(strings.TrimSpace(in.Movement)),
		})
	}
	if len(customFields) > 0 {
		issueBody["custom_fields"] = customFields
	}

	return map[string]interface{}{"issue": issueBody}, nil
}

// PostRichIssue creates a fully-mapped technology issue in Redmine.
func (c *Client) PostRichIssue(ctx context.Context, in PostIssueInput) (*model.TechItem, error) {
	payload, err := BuildRichIssuePayload(c.cfg, in)
	if err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("%s/issues.json", c.cfg.Redmine.BaseURL)
	var resp issueDetailResponse
	if err := c.doJSON(ctx, http.MethodPost, endpoint, payload, &resp); err != nil {
		return nil, fmt.Errorf("post issue to redmine: %w", err)
	}
	item := mapIssueToItem(c.cfg, resp.Issue)
	return &item, nil
}

func resolveStatusIDForPost(cfg *config.Config, status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "investigated":
		if len(cfg.Mapping.Statuses.Investigated.RedmineStatusIDs) > 0 {
			return cfg.Mapping.Statuses.Investigated.RedmineStatusIDs[0]
		}
	case "investigating":
		if len(cfg.Mapping.Statuses.Investigating.RedmineStatusIDs) > 0 {
			return cfg.Mapping.Statuses.Investigating.RedmineStatusIDs[0]
		}
	case "uninvestigated", "":
		if cfg.Redmine.CreateDefaultStatusID > 0 {
			return cfg.Redmine.CreateDefaultStatusID
		}
		if len(cfg.Mapping.Statuses.Uninvestigated.RedmineStatusIDs) > 0 {
			return cfg.Mapping.Statuses.Uninvestigated.RedmineStatusIDs[0]
		}
	}
	return cfg.Redmine.CreateDefaultStatusID
}

func findRingRedmineValue(cfg *config.Config, ringID string) string {
	for _, r := range cfg.Mapping.Rings {
		if strings.EqualFold(r.ID, ringID) || strings.EqualFold(r.Name, ringID) {
			if r.RedmineValue != "" {
				return r.RedmineValue
			}
			return r.Name
		}
	}
	return ""
}
