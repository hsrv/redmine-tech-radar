package redmine

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/hsrv/redmine-tech-radar/internal/config"
)

// CheckResult summarizes a single diagnostic check for --check-config.
type CheckResult struct {
	Name   string
	OK     bool
	Detail string
}

// RunDiagnostics verifies Redmine connectivity, project visibility, and configured field mappings.
func (c *Client) RunDiagnostics(ctx context.Context) ([]CheckResult, bool) {
	var results []CheckResult
	allOK := true

	// 1. Project reachability & authentication
	var projResp struct {
		Project struct {
			ID         int    `json:"id"`
			Name       string `json:"name"`
			Identifier string `json:"identifier"`
		} `json:"project"`
	}
	projURL := fmt.Sprintf("%s/projects/%s.json", c.cfg.Redmine.BaseURL, url.PathEscape(c.cfg.Redmine.ProjectID))
	if err := c.doJSON(ctx, http.MethodGet, projURL, nil, &projResp); err != nil {
		results = append(results, CheckResult{
			Name:   "Redmine接続・プロジェクト確認",
			OK:     false,
			Detail: fmt.Sprintf("失敗: %v (URL=%s, project_id=%s)", err, c.cfg.Redmine.BaseURL, c.cfg.Redmine.ProjectID),
		})
		return results, false
	}
	results = append(results, CheckResult{
		Name:   "Redmine接続・プロジェクト確認",
		OK:     true,
		Detail: fmt.Sprintf("OK (プロジェクト: %s / id=%d)", projResp.Project.Name, projResp.Project.ID),
	})

	// 2. Sample issues fetch
	q := url.Values{}
	q.Set("project_id", c.cfg.Redmine.ProjectID)
	q.Set("status_id", "*")
	q.Set("limit", "10")
	if c.cfg.Redmine.TrackerID > 0 {
		q.Set("tracker_id", strconv.Itoa(c.cfg.Redmine.TrackerID))
	}
	issuesURL := fmt.Sprintf("%s/issues.json?%s", c.cfg.Redmine.BaseURL, q.Encode())
	var issResp issuesResponse
	if err := c.doJSON(ctx, http.MethodGet, issuesURL, nil, &issResp); err != nil {
		results = append(results, CheckResult{
			Name:   "チケット取得テスト",
			OK:     false,
			Detail: fmt.Sprintf("失敗: %v", err),
		})
		return results, false
	}
	results = append(results, CheckResult{
		Name:   "チケット取得テスト",
		OK:     true,
		Detail: fmt.Sprintf("OK (対象チケット総数: %d 件)", issResp.TotalCount),
	})

	// 3. Custom field ID verification against returned sample issues
	if len(issResp.Issues) > 0 {
		seenCF := map[int]string{}
		for _, iss := range issResp.Issues {
			for _, cf := range iss.CustomFields {
				seenCF[cf.ID] = cf.Name
			}
		}

		checkCF := func(label string, id int, required bool) {
			if id <= 0 {
				if required {
					allOK = false
					results = append(results, CheckResult{Name: label, OK: false, Detail: "未設定 (IDが0以下)"})
				}
				return
			}
			if name, ok := seenCF[id]; ok {
				results = append(results, CheckResult{Name: label, OK: true, Detail: fmt.Sprintf("OK (ID=%d: %s)", id, name)})
			} else {
				allOK = false
				results = append(results, CheckResult{Name: label, OK: false, Detail: fmt.Sprintf("ID=%d が取得チケット内に見つかりません", id)})
			}
		}

		if c.cfg.Mapping.QuadrantSource == "custom_field" {
			checkCF("象限カスタムフィールド (quadrant_field_id)", c.cfg.Mapping.QuadrantFieldID, true)
		}
		checkCF("リングカスタムフィールド (ring_field_id)", c.cfg.Mapping.RingFieldID, true)
		checkCF("タグカスタムフィールド (tags_field_id)", c.cfg.Mapping.TagsFieldID, false)
		checkCF("移動カスタムフィールド (movement_field_id)", c.cfg.Mapping.MovementFieldID, false)
		checkCF("投票数カスタムフィールド (votes_field_id)", c.cfg.Mapping.VotesFieldID, false)
	} else {
		results = append(results, CheckResult{
			Name:   "カスタムフィールド検証",
			OK:     true,
			Detail: "スキップ（対象プロジェクトにチケットがまだ0件のため）",
		})
	}

	return results, allOK
}

// ValidateDemoDiagnostics returns diagnostic output for demo mode.
func ValidateDemoDiagnostics(cfg *config.Config) []CheckResult {
	return []CheckResult{
		{Name: "設定ファイル構文・バリデーション", OK: true, Detail: "OK (demo_mode=true)"},
		{Name: "象限・リング定義", OK: true, Detail: fmt.Sprintf("象限 %d / リング %d / テキスト書式 %s", len(cfg.Mapping.Quadrants), len(cfg.Mapping.Rings), cfg.Redmine.TextFormatting)},
	}
}
