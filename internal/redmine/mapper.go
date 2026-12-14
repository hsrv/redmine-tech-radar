package redmine

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func mapIssueToItem(cfg *config.Config, iss redmineIssue) model.TechItem {
	quadrantID := resolveQuadrantID(cfg, iss)
	ringID := resolveRingID(cfg, iss)
	invStatus := resolveInvestigationStatus(cfg, iss.Status.ID)
	created, _ := time.Parse(time.RFC3339, iss.CreatedOn)
	updated, _ := time.Parse(time.RFC3339, iss.UpdatedOn)

	recentCutoff := time.Now().Add(-time.Duration(cfg.Server.RecentDays) * 24 * time.Hour)
	isNew := !created.IsZero() && created.After(recentCutoff)
	isRecentlyUpdated := !isNew && !updated.IsZero() && updated.After(recentCutoff)

	movement := resolveMovement(cfg, iss, isNew)
	tags := extractTags(cfg, iss)
	votes := extractVotes(cfg, iss)

	return model.TechItem{
		ID:                  iss.ID,
		Name:                strings.TrimSpace(iss.Subject),
		Summary:             extractSummary(iss.Description),
		QuadrantID:          quadrantID,
		RingID:              ringID,
		InvestigationStatus: invStatus,
		RedmineStatusName:   iss.Status.Name,
		Tags:                tags,
		Movement:            movement,
		Votes:               votes,
		CreatedOn:           created,
		UpdatedOn:           updated,
		IsNew:               isNew,
		IsRecentlyUpdated:   isRecentlyUpdated,
		RedmineURL:          fmt.Sprintf("%s/issues/%d", cfg.Redmine.BaseURL, iss.ID),
	}
}

func mapIssueToDetail(cfg *config.Config, iss redmineIssue) model.TechItemDetail {
	item := mapIssueToItem(cfg, iss)
	if cfg.Mapping.MovementFieldID <= 0 && cfg.Mapping.RingFieldID > 0 && len(iss.Journals) > 0 {
		cutoff := time.Now().Add(-time.Duration(cfg.Server.RecentDays) * 24 * time.Hour)
		if mv := detectRingMovementFromJournals(cfg, iss.Journals, item.RingID, cutoff); mv != model.MovementNone {
			item.Movement = mv
		}
	}
	detail := model.TechItemDetail{
		TechItem:    item,
		Description: iss.Description,
		Journals:    make([]model.Journal, 0, len(iss.Journals)),
		Attachments: make([]model.Attachment, 0, len(iss.Attachments)),
		Relations:   make([]model.RelatedItem, 0, len(iss.Relations)),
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
	for _, a := range iss.Attachments {
		created, _ := time.Parse(time.RFC3339, a.CreatedOn)
		author := ""
		if a.Author != nil {
			author = a.Author.Name
		}
		detail.Attachments = append(detail.Attachments, model.Attachment{
			ID:          a.ID,
			Filename:    a.Filename,
			Filesize:    a.Filesize,
			ContentType: a.ContentType,
			Description: a.Description,
			Author:      author,
			CreatedOn:   created,
			URL:         fmt.Sprintf("%s/attachments/%d", cfg.Redmine.BaseURL, a.ID),
		})
	}
	seenRel := map[int]bool{}
	for _, r := range iss.Relations {
		targetID := r.IssueToID
		if targetID == iss.ID {
			targetID = r.IssueID
		}
		if targetID <= 0 || targetID == iss.ID || seenRel[targetID] {
			continue
		}
		seenRel[targetID] = true
		detail.Relations = append(detail.Relations, model.RelatedItem{
			ID:           targetID,
			RelationType: r.RelationType,
			RedmineURL:   fmt.Sprintf("%s/issues/%d", cfg.Redmine.BaseURL, targetID),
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

func resolveMovement(cfg *config.Config, iss redmineIssue, isNew bool) model.Movement {
	if cfg.Mapping.MovementFieldID > 0 {
		raw := strings.ToLower(strings.TrimSpace(customFieldString(iss.CustomFields, cfg.Mapping.MovementFieldID)))
		switch raw {
		case "new", "新規":
			return model.MovementNew
		case "up", "昇格", "moved_in", "in":
			return model.MovementUp
		case "down", "降格", "moved_out", "out":
			return model.MovementDown
		case "none", "なし", "":
			return model.MovementNone
		}
	}
	if isNew {
		return model.MovementNew
	}
	return model.MovementNone
}

// detectRingMovementFromJournals inspects Redmine journal details within the cutoff window
// and returns MovementUp if the ring moved inward, MovementDown if it moved outward, or MovementNone.
func detectRingMovementFromJournals(cfg *config.Config, journals []redmineJournal, currentRingID string, cutoff time.Time) model.Movement {
	if cfg.Mapping.RingFieldID <= 0 {
		return model.MovementNone
	}
	ringFieldKey := strconv.Itoa(cfg.Mapping.RingFieldID)
	ringIdx := func(val string) int {
		raw := strings.TrimSpace(val)
		if raw == "" {
			return -1
		}
		for i, r := range cfg.Mapping.Rings {
			if strings.EqualFold(raw, strings.TrimSpace(r.RedmineValue)) || strings.EqualFold(raw, r.ID) || strings.EqualFold(raw, r.Name) {
				return i
			}
		}
		return -1
	}

	// Find the earliest old_value changed within the recent window, and compare with the latest ring.
	var earliestTime time.Time
	earliestOldIdx := -1
	for _, j := range journals {
		created, err := time.Parse(time.RFC3339, j.CreatedOn)
		if err != nil || created.Before(cutoff) {
			continue
		}
		for _, d := range j.Details {
			if d.Property == "cf" && d.Name == ringFieldKey {
				oldI := ringIdx(d.OldValue)
				if oldI >= 0 && (earliestTime.IsZero() || created.Before(earliestTime)) {
					earliestTime = created
					earliestOldIdx = oldI
				}
			}
		}
	}

	if earliestOldIdx < 0 {
		return model.MovementNone
	}
	currIdx := ringIdx(currentRingID)
	if currIdx < 0 || currIdx == earliestOldIdx {
		return model.MovementNone
	}
	// Smaller index = inner ring (e.g. Adopt=0 < Trial=1 < Assess=2 < Hold=3)
	if currIdx < earliestOldIdx {
		return model.MovementUp
	}
	return model.MovementDown
}

func extractTags(cfg *config.Config, iss redmineIssue) []string {
	if cfg.Mapping.TagsFieldID <= 0 {
		return nil
	}
	for _, f := range iss.CustomFields {
		if f.ID != cfg.Mapping.TagsFieldID || f.Value == nil {
			continue
		}
		var out []string
		switch v := f.Value.(type) {
		case string:
			for _, part := range strings.FieldsFunc(v, func(r rune) bool {
				return r == ',' || r == '、' || r == ';'
			}) {
				if t := strings.TrimSpace(strings.TrimPrefix(part, "#")); t != "" {
					out = append(out, t)
				}
			}
		case []interface{}:
			for _, elem := range v {
				if s, ok := elem.(string); ok {
					if t := strings.TrimSpace(strings.TrimPrefix(s, "#")); t != "" {
						out = append(out, t)
					}
				}
			}
		}
		return out
	}
	return nil
}

func extractVotes(cfg *config.Config, iss redmineIssue) int {
	if cfg.Mapping.VotesFieldID <= 0 {
		return 0
	}
	raw := strings.TrimSpace(customFieldString(iss.CustomFields, cfg.Mapping.VotesFieldID))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0
	}
	return n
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
