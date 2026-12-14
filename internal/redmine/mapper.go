package redmine

import (
	"fmt"
	"strings"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func mapIssueToItem(cfg *config.Config, iss redmineIssue) model.TechItem {
	quadrantID := resolveQuadrantID(cfg, iss)
	ringID := resolveRingID(cfg, iss)
	invStatus := resolveInvestigationStatus(cfg, iss.Status.ID)
	updated, _ := time.Parse(time.RFC3339, iss.UpdatedOn)

	return model.TechItem{
		ID:                  iss.ID,
		Name:                strings.TrimSpace(iss.Subject),
		Summary:             extractSummary(iss.Description),
		QuadrantID:          quadrantID,
		RingID:              ringID,
		InvestigationStatus: invStatus,
		RedmineStatusName:   iss.Status.Name,
		UpdatedOn:           updated,
		RedmineURL:          fmt.Sprintf("%s/issues/%d", cfg.Redmine.BaseURL, iss.ID),
	}
}

func mapIssueToDetail(cfg *config.Config, iss redmineIssue) model.TechItemDetail {
	item := mapIssueToItem(cfg, iss)
	detail := model.TechItemDetail{
		TechItem:    item,
		Description: iss.Description,
		Journals:    make([]model.Journal, 0, len(iss.Journals)),
	}
	if iss.Author != nil {
		detail.Author = iss.Author.Name
	}
	if iss.AssignedTo != nil {
		detail.AssignedTo = iss.AssignedTo.Name
	}
	for _, j := range iss.Journals {
		if strings.TrimSpace(j.Notes) == "" {
			continue
		}
		created, _ := time.Parse(time.RFC3339, j.CreatedOn)
		detail.Journals = append(detail.Journals, model.Journal{
			ID:        j.ID,
			Author:    j.User.Name,
			Notes:     j.Notes,
			CreatedOn: created,
		})
	}
	return detail
}

func resolveQuadrantID(cfg *config.Config, iss redmineIssue) string {
	var raw string
	if cfg.Mapping.QuadrantSource == "category" {
		if iss.Category != nil {
			raw = iss.Category.Name
		}
	} else {
		raw = customFieldString(iss.CustomFields, cfg.Mapping.QuadrantFieldID)
	}

	raw = strings.TrimSpace(raw)
	for _, q := range cfg.Mapping.Quadrants {
		if strings.EqualFold(raw, strings.TrimSpace(q.RedmineValue)) || strings.EqualFold(raw, q.ID) || strings.EqualFold(raw, q.Name) {
			return q.ID
		}
	}
	return cfg.Mapping.Quadrants[0].ID
}

func resolveRingID(cfg *config.Config, iss redmineIssue) string {
	raw := strings.TrimSpace(customFieldString(iss.CustomFields, cfg.Mapping.RingFieldID))
	for _, r := range cfg.Mapping.Rings {
		if strings.EqualFold(raw, strings.TrimSpace(r.RedmineValue)) || strings.EqualFold(raw, r.ID) || strings.EqualFold(raw, r.Name) {
			return r.ID
		}
	}
	// Default to outermost ring when unassigned.
	return cfg.Mapping.Rings[len(cfg.Mapping.Rings)-1].ID
}

func resolveInvestigationStatus(cfg *config.Config, statusID int) model.InvestigationStatus {
	if containsInt(cfg.Mapping.Statuses.Investigated.RedmineStatusIDs, statusID) {
		return model.StatusInvestigated
	}
	if containsInt(cfg.Mapping.Statuses.Investigating.RedmineStatusIDs, statusID) {
		return model.StatusInvestigating
	}
	return model.StatusUninvestigated
}

func findQuadrantRedmineValue(cfg *config.Config, quadrantID string) string {
	for _, q := range cfg.Mapping.Quadrants {
		if q.ID == quadrantID {
			if q.RedmineValue != "" {
				return q.RedmineValue
			}
			return q.Name
		}
	}
	return ""
}

func customFieldString(fields []redmineCustomField, id int) string {
	if id <= 0 {
		return ""
	}
	for _, f := range fields {
		if f.ID == id {
			if s, ok := f.Value.(string); ok {
				return s
			}
		}
	}
	return ""
}

func containsInt(slice []int, target int) bool {
	for _, v := range slice {
		if v == target {
			return true
		}
	}
	return false
}

func extractSummary(desc string) string {
	for _, line := range strings.Split(desc, "\n") {
		trimmed := strings.TrimSpace(line)
		// Strip Textile heading/blockquote prefixes (e.g. "h2. ", "bq. ")
		for _, prefix := range []string{"h1. ", "h2. ", "h3. ", "h4. ", "bq. "} {
			if strings.HasPrefix(trimmed, prefix) {
				trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
				break
			}
		}
		trimmed = strings.TrimSpace(strings.TrimLeft(trimmed, "#*- "))
		if trimmed != "" {
			runes := []rune(trimmed)
			if len(runes) > 120 {
				return string(runes[:120]) + "…"
			}
			return trimmed
		}
	}
	return ""
}
