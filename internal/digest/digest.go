package digest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

// Summary holds the 3 selected weekly digest sections.
type Summary struct {
	GeneratedAt          time.Time
	WindowDays           int
	NewlyInvestigated    []model.TechItem
	TopVotedUninvestigated []model.TechItem
	NewlyAdded           []model.TechItem
}

// BuildSummary computes the weekly digest sections from the current radar items.
func BuildSummary(items []model.TechItem, now time.Time, days, topVotesLimit int) Summary {
	if days <= 0 {
		days = 7
	}
	if topVotesLimit <= 0 {
		topVotesLimit = 3
	}
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)

	s := Summary{
		GeneratedAt: now,
		WindowDays:  days,
	}

	var uninvestigated []model.TechItem
	for _, it := range items {
		if it.Archived {
			continue
		}
		if it.InvestigationStatus == model.StatusInvestigated && !it.UpdatedOn.IsZero() && it.UpdatedOn.After(cutoff) {
			s.NewlyInvestigated = append(s.NewlyInvestigated, it)
		}
		if it.InvestigationStatus == model.StatusUninvestigated {
			uninvestigated = append(uninvestigated, it)
		}
		if !it.CreatedOn.IsZero() && it.CreatedOn.After(cutoff) {
			s.NewlyAdded = append(s.NewlyAdded, it)
		}
	}

	sort.Slice(s.NewlyInvestigated, func(i, j int) bool {
		return s.NewlyInvestigated[i].UpdatedOn.After(s.NewlyInvestigated[j].UpdatedOn)
	})

	sort.Slice(uninvestigated, func(i, j int) bool {
		if uninvestigated[i].Votes != uninvestigated[j].Votes {
			return uninvestigated[i].Votes > uninvestigated[j].Votes
		}
		return uninvestigated[i].UpdatedOn.After(uninvestigated[j].UpdatedOn)
	})
	if len(uninvestigated) > topVotesLimit {
		uninvestigated = uninvestigated[:topVotesLimit]
	}
	s.TopVotedUninvestigated = uninvestigated

	sort.Slice(s.NewlyAdded, func(i, j int) bool {
		return s.NewlyAdded[i].CreatedOn.After(s.NewlyAdded[j].CreatedOn)
	})

	return s
}

// BuildTeamsAdaptiveCard creates a Microsoft Teams Webhook payload (Workflows / Adaptive Card v1.4).
func BuildTeamsAdaptiveCard(cfg *config.Config, s Summary) map[string]interface{} {
	ringNames := map[string]string{}
	for _, r := range cfg.Mapping.Rings {
		ringNames[r.ID] = r.Name
	}

	formatLink := func(it model.TechItem) string {
		if cfg.Digest.RadarPublicURL != "" {
			return fmt.Sprintf("[%s](%s/?item=%d)", it.Name, cfg.Digest.RadarPublicURL, it.ID)
		}
		if it.RedmineURL != "" {
			return fmt.Sprintf("[%s](%s)", it.Name, it.RedmineURL)
		}
		return it.Name
	}

	buildListBlock := func(items []model.TechItem, emptyMsg string, formatRow func(model.TechItem) string) string {
		if len(items) == 0 {
			return emptyMsg
		}
		var b strings.Builder
		for _, it := range items {
			b.WriteString("- ")
			b.WriteString(formatRow(it))
			b.WriteString("\n")
		}
		return strings.TrimRight(b.String(), "\n")
	}

	investigatedText := buildListBlock(
		s.NewlyInvestigated,
		"該当なし",
		func(it model.TechItem) string {
			rn := ringNames[it.RingID]
			if rn == "" {
				rn = it.RingID
			}
			return fmt.Sprintf("%s（評価: **%s**）", formatLink(it), rn)
		},
	)

	topVotedText := buildListBlock(
		s.TopVotedUninvestigated,
		"未調査の技術はありません",
		func(it model.TechItem) string {
			return fmt.Sprintf("%s（気になる **+%d票**）", formatLink(it), it.Votes)
		},
	)

	newlyAddedText := buildListBlock(
		s.NewlyAdded,
		"該当なし",
		func(it model.TechItem) string {
			return fmt.Sprintf("%s（%s）", formatLink(it), it.RedmineStatusName)
		},
	)

	body := []map[string]interface{}{
		{
			"type":   "TextBlock",
			"size":   "Large",
			"weight": "Bolder",
			"text":   fmt.Sprintf("%s 週次ダイジェスト（直近%d日間）", cfg.Server.DisplayTitle(), s.WindowDays),
			"wrap":   true,
		},
		{
			"type":     "TextBlock",
			"isSubtle": true,
			"spacing":  "None",
			"text":     fmt.Sprintf("集計日時: %s", s.GeneratedAt.Format("2006-01-02 15:04")),
			"wrap":     true,
		},
		{
			"type":      "TextBlock",
			"weight":    "Bolder",
			"separator": true,
			"spacing":   "Medium",
			"text":      fmt.Sprintf("1. 今週新しく「調査済み」になった技術（%d件）", len(s.NewlyInvestigated)),
			"wrap":      true,
		},
		{
			"type": "TextBlock",
			"text": investigatedText,
			"wrap": true,
		},
		{
			"type":      "TextBlock",
			"weight":    "Bolder",
			"separator": true,
			"spacing":   "Medium",
			"text":      fmt.Sprintf("2. 未調査で「気になる (+1)」票が多い技術 トップ%d", cfg.Digest.TopVotesLimit),
			"wrap":      true,
		},
		{
			"type": "TextBlock",
			"text": topVotedText,
			"wrap": true,
		},
		{
			"type":      "TextBlock",
			"weight":    "Bolder",
			"separator": true,
			"spacing":   "Medium",
			"text":      fmt.Sprintf("3. 今週新しく追加された技術（%d件）", len(s.NewlyAdded)),
			"wrap":      true,
		},
		{
			"type": "TextBlock",
			"text": newlyAddedText,
			"wrap": true,
		},
	}

	card := map[string]interface{}{
		"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
		"type":    "AdaptiveCard",
		"version": "1.4",
		"body":    body,
	}

	if cfg.Digest.RadarPublicURL != "" {
		card["actions"] = []map[string]interface{}{
			{
				"type":  "Action.OpenUrl",
				"title": "テクノロジーレーダーを開く",
				"url":   cfg.Digest.RadarPublicURL,
			},
		}
	}

	return map[string]interface{}{
		"type": "message",
		"attachments": []map[string]interface{}{
			{
				"contentType": "application/vnd.microsoft.card.adaptive",
				"contentUrl":  nil,
				"content":     card,
			},
		},
	}
}

// SendTeamsWebhook posts the Adaptive Card payload to the configured Teams Webhook URL.
func SendTeamsWebhook(ctx context.Context, webhookURL string, payload map[string]interface{}, timeout time.Duration) error {
	webhookURL = strings.TrimSpace(webhookURL)
	if webhookURL == "" {
		return errors.New("digest.webhook_url (or DIGEST_WEBHOOK_URL env) is required")
	}
	u, err := url.Parse(webhookURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("invalid digest webhook URL: %q", webhookURL)
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("teams webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}
