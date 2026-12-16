package redmine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

// Provider abstracts Redmine operations so demo mode and tests can swap implementations.
type Provider interface {
	ListItems(ctx context.Context) ([]model.TechItem, error)
	GetItemDetail(ctx context.Context, id int) (*model.TechItemDetail, error)
	CreateItem(ctx context.Context, req model.CreateItemRequest) (*model.TechItem, error)
	VoteItem(ctx context.Context, id int, voter string) (int, error)
	GetAttachmentContent(ctx context.Context, id int) (data []byte, contentType string, filename string, err error)
}

type movementCacheEntry struct {
	updatedOn time.Time
	movement  model.Movement
}

type httpStatusError struct {
	StatusCode int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("redmine returned status %d", e.StatusCode)
}

// Client communicates with a configured Redmine instance over REST API.
type Client struct {
	cfg           *config.Config
	httpClient    *http.Client
	mu            sync.RWMutex
	ringFieldName string

	movementMu    sync.RWMutex
	movementCache map[int]movementCacheEntry

	issueLocksMu sync.Mutex
	issueLocks   map[int]*sync.Mutex
}

func (c *Client) lockIssue(id int) func() {
	c.issueLocksMu.Lock()
	if c.issueLocks == nil {
		c.issueLocks = make(map[int]*sync.Mutex)
	}
	m, ok := c.issueLocks[id]
	if !ok {
		m = &sync.Mutex{}
		c.issueLocks[id] = m
	}
	c.issueLocksMu.Unlock()

	m.Lock()
	return m.Unlock
}

// RingFieldName returns the Redmine custom field name detected for mapping.ring_field_id.
func (c *Client) RingFieldName() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ringFieldName
}

func (c *Client) captureRingFieldName(fields []redmineCustomField) {
	c.mu.RLock()
	alreadySet := c.ringFieldName != ""
	c.mu.RUnlock()
	if alreadySet {
		return
	}
	for _, cf := range fields {
		if cf.ID == c.cfg.Mapping.RingFieldID {
			if name := strings.TrimSpace(cf.Name); name != "" {
				c.mu.Lock()
				c.ringFieldName = name
				c.mu.Unlock()
			}
			return
		}
	}
}

func NewClient(cfg *config.Config) *Client {
	return &Client{
		cfg:           cfg,
		movementCache: make(map[int]movementCacheEntry),
		issueLocks:    make(map[int]*sync.Mutex),
		httpClient: &http.Client{
			Timeout: time.Duration(cfg.Redmine.TimeoutSeconds) * time.Second,
			// Prevent following redirects to arbitrary hosts (SSRF hardening).
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type issuesResponse struct {
	Issues     []redmineIssue `json:"issues"`
	TotalCount int            `json:"total_count"`
	Offset     int            `json:"offset"`
	Limit      int            `json:"limit"`
}

type issueDetailResponse struct {
	Issue redmineIssue `json:"issue"`
}

type redmineRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type redmineCustomField struct {
	ID    int         `json:"id"`
	Name  string      `json:"name"`
	Value interface{} `json:"value"`
}

type redmineJournalDetail struct {
	Property string `json:"property"`
	Name     string `json:"name"`
	OldValue string `json:"old_value"`
	NewValue string `json:"new_value"`
}

type redmineJournal struct {
	ID        int                    `json:"id"`
	User      redmineRef             `json:"user"`
	Notes     string                 `json:"notes"`
	CreatedOn string                 `json:"created_on"`
	Details   []redmineJournalDetail `json:"details"`
}

type redmineAttachment struct {
	ID          int         `json:"id"`
	Filename    string      `json:"filename"`
	Filesize    int64       `json:"filesize"`
	ContentType string      `json:"content_type"`
	Description string      `json:"description"`
	Author      *redmineRef `json:"author,omitempty"`
	CreatedOn   string      `json:"created_on"`
}

type redmineRelation struct {
	ID           int    `json:"id"`
	IssueID      int    `json:"issue_id"`
	IssueToID    int    `json:"issue_to_id"`
	RelationType string `json:"relation_type"`
}

type redmineIssue struct {
	ID           int                  `json:"id"`
	LockVersion  int                  `json:"lock_version"`
	Project      redmineRef           `json:"project"`
	Tracker      redmineRef           `json:"tracker"`
	Status       redmineRef           `json:"status"`
	Category     *redmineRef          `json:"category,omitempty"`
	Author       *redmineRef          `json:"author,omitempty"`
	AssignedTo   *redmineRef          `json:"assigned_to,omitempty"`
	Subject      string               `json:"subject"`
	Description  string               `json:"description"`
	CreatedOn    string               `json:"created_on"`
	UpdatedOn    string               `json:"updated_on"`
	CustomFields []redmineCustomField `json:"custom_fields"`
	Journals     []redmineJournal     `json:"journals"`
	Attachments  []redmineAttachment  `json:"attachments"`
	Relations    []redmineRelation    `json:"relations"`
}

func (c *Client) ListItems(ctx context.Context) ([]model.TechItem, error) {
	const pageLimit = 100
	const maxItems = 1000

	var items []model.TechItem
	offset := 0

	for offset < maxItems {
		q := url.Values{}
		q.Set("project_id", c.cfg.Redmine.ProjectID)
		q.Set("status_id", "*")
		q.Set("limit", strconv.Itoa(pageLimit))
		q.Set("offset", strconv.Itoa(offset))
		q.Set("sort", "updated_on:desc")
		if c.cfg.Redmine.TrackerID > 0 {
			q.Set("tracker_id", strconv.Itoa(c.cfg.Redmine.TrackerID))
		}

		endpoint := fmt.Sprintf("%s/issues.json?%s", c.cfg.Redmine.BaseURL, q.Encode())
		var resp issuesResponse
		if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
			return nil, fmt.Errorf("fetch issues from redmine: %w", err)
		}

		for _, iss := range resp.Issues {
			if c.cfg.Mapping.RingFieldID > 0 {
				c.captureRingFieldName(iss.CustomFields)
			}
			items = append(items, mapIssueToItem(c.cfg, iss))
		}

		offset += len(resp.Issues)
		if len(resp.Issues) == 0 || offset >= resp.TotalCount {
			break
		}
	}

	// Automatically detect ring movement (up/down) from Redmine journal history.
	if c.cfg.Mapping.RingFieldID > 0 {
		c.enrichAutoMovement(ctx, items)
	}

	return items, nil
}

func (c *Client) enrichAutoMovement(ctx context.Context, items []model.TechItem) {
	cutoff := time.Now().Add(-time.Duration(c.cfg.Server.RecentDays) * 24 * time.Hour)

	// Only inspect items updated within recent_days (and not newly created without edits).
	var candidateIdx []int
	for i, it := range items {
		if it.UpdatedOn.IsZero() || !it.UpdatedOn.After(cutoff) {
			continue
		}
		if !it.CreatedOn.IsZero() && it.UpdatedOn.Sub(it.CreatedOn) < time.Minute {
			continue
		}
		// Reuse memoized movement when updatedOn has not changed (avoids N+1 journal fetches).
		c.movementMu.RLock()
		cached, hit := c.movementCache[it.ID]
		c.movementMu.RUnlock()
		if hit && cached.updatedOn.Equal(it.UpdatedOn) {
			if cached.movement != model.MovementNone {
				items[i].Movement = cached.movement
			}
			continue
		}
		candidateIdx = append(candidateIdx, i)
	}
	if len(candidateIdx) == 0 {
		return
	}

	const maxConcurrency = 5
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup

	for _, idx := range candidateIdx {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()

			endpoint := fmt.Sprintf("%s/issues/%d.json?include=journals", c.cfg.Redmine.BaseURL, items[i].ID)
			var resp issueDetailResponse
			if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
				return
			}
			mv := detectRingMovementFromJournals(c.cfg, resp.Issue.Journals, items[i].RingID, cutoff)
			if mv != model.MovementNone {
				items[i].Movement = mv
			}
			c.movementMu.Lock()
			if c.movementCache == nil {
				c.movementCache = make(map[int]movementCacheEntry)
			}
			c.movementCache[items[i].ID] = movementCacheEntry{
				updatedOn: items[i].UpdatedOn,
				movement:  mv,
			}
			c.movementMu.Unlock()
		}(idx)
	}
	wg.Wait()
}

func (c *Client) GetItemDetail(ctx context.Context, id int) (*model.TechItemDetail, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid issue id")
	}
	endpoint := fmt.Sprintf("%s/issues/%d.json?include=journals,attachments,relations", c.cfg.Redmine.BaseURL, id)
	var resp issueDetailResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, fmt.Errorf("fetch issue %d: %w", id, err)
	}

	// Ensure the issue belongs to the configured project (prevent IDOR across projects).
	if !projectMatches(c.cfg.Redmine.ProjectID, resp.Issue.Project) {
		return nil, fmt.Errorf("issue %d does not belong to configured project", id)
	}

	detail := mapIssueToDetail(c.cfg, resp.Issue)
	return &detail, nil
}

func (c *Client) CreateItem(ctx context.Context, req model.CreateItemRequest) (*model.TechItem, error) {
	desc := buildRequestDescription(req, c.cfg.Redmine.TextFormatting)

	issueBody := map[string]interface{}{
		"project_id":  c.cfg.Redmine.ProjectID,
		"subject":     strings.TrimSpace(req.Name),
		"description": desc,
	}
	if c.cfg.Redmine.TrackerID > 0 {
		issueBody["tracker_id"] = c.cfg.Redmine.TrackerID
	}
	statusID := resolveStatusIDForCreate(c.cfg, req.Status)
	if statusID > 0 {
		issueBody["status_id"] = statusID
	}

	var customFields []map[string]interface{}
	if req.QuadrantID != "" && c.cfg.Mapping.QuadrantSource == "custom_field" && c.cfg.Mapping.QuadrantFieldID > 0 {
		if qVal := findQuadrantRedmineValue(c.cfg, req.QuadrantID); qVal != "" {
			customFields = append(customFields, map[string]interface{}{
				"id":    c.cfg.Mapping.QuadrantFieldID,
				"value": qVal,
			})
		}
	}
	if c.cfg.Mapping.RingFieldID > 0 && len(c.cfg.Mapping.Rings) > 0 {
		ringVal := findRingRedmineValue(c.cfg, req.RingID)
		if ringVal == "" {
			ringVal = c.cfg.Mapping.Rings[len(c.cfg.Mapping.Rings)-1].RedmineValue
		}
		customFields = append(customFields, map[string]interface{}{
			"id":    c.cfg.Mapping.RingFieldID,
			"value": ringVal,
		})
	}
	if len(req.Tags) > 0 && c.cfg.Mapping.TagsFieldID > 0 {
		cleaned := make([]string, 0, len(req.Tags))
		for _, t := range req.Tags {
			if s := strings.TrimSpace(strings.TrimPrefix(t, "#")); s != "" {
				cleaned = append(cleaned, s)
			}
		}
		if len(cleaned) > 0 {
			customFields = append(customFields, map[string]interface{}{
				"id":    c.cfg.Mapping.TagsFieldID,
				"value": strings.Join(cleaned, ", "),
			})
		}
	}
	if len(customFields) > 0 {
		issueBody["custom_fields"] = customFields
	}

	payload := map[string]interface{}{"issue": issueBody}
	endpoint := fmt.Sprintf("%s/issues.json", c.cfg.Redmine.BaseURL)
	var resp issueDetailResponse
	if err := c.doJSON(ctx, http.MethodPost, endpoint, payload, &resp); err != nil {
		return nil, fmt.Errorf("create issue in redmine: %w", err)
	}

	item := mapIssueToItem(c.cfg, resp.Issue)
	return &item, nil
}

func (c *Client) VoteItem(ctx context.Context, id int, voter string) (int, error) {
	if id <= 0 {
		return 0, fmt.Errorf("invalid issue id")
	}

	// Serialize concurrent votes for the same issue within this server to prevent lost updates.
	unlock := c.lockIssue(id)
	defer unlock()

	const maxAttempts = 3
	putEndpoint := fmt.Sprintf("%s/issues/%d.json", c.cfg.Redmine.BaseURL, id)
	getEndpoint := putEndpoint
	if c.cfg.Mapping.VotesFieldID <= 0 {
		getEndpoint = putEndpoint + "?include=journals"
	}

	for attempt := 0; attempt < maxAttempts; attempt++ {
		var current issueDetailResponse
		if err := c.doJSON(ctx, http.MethodGet, getEndpoint, nil, &current); err != nil {
			return 0, fmt.Errorf("fetch issue %d for vote: %w", id, err)
		}
		if !projectMatches(c.cfg.Redmine.ProjectID, current.Issue.Project) {
			return 0, fmt.Errorf("issue %d does not belong to configured project", id)
		}

		var newVotes int
		issueUpdate := map[string]interface{}{
			"lock_version": current.Issue.LockVersion,
		}
		if c.cfg.Mapping.VotesFieldID > 0 {
			newVotes = extractVotes(c.cfg, current.Issue) + 1
			issueUpdate["custom_fields"] = []map[string]interface{}{
				{
					"id":    c.cfg.Mapping.VotesFieldID,
					"value": strconv.Itoa(newVotes),
				},
			}
		} else {
			newVotes = countVoteNotes(current.Issue.Journals) + 1
			note := "[+1 気になる] Tech Radar から関心表明がありました"
			if v := strings.TrimSpace(voter); v != "" {
				note = fmt.Sprintf("[+1 気になる] %s さんが関心表明しました (Tech Radar)", v)
			}
			issueUpdate["notes"] = note
		}

		payload := map[string]interface{}{"issue": issueUpdate}
		err := c.doJSON(ctx, http.MethodPut, putEndpoint, payload, nil)
		if err == nil {
			return newVotes, nil
		}

		// Retry on Redmine optimistic locking conflict (409 Conflict).
		var statusErr *httpStatusError
		if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusConflict && attempt < maxAttempts-1 {
			backoff := time.Duration(attempt+1) * 50 * time.Millisecond
			select {
			case <-time.After(backoff):
				continue
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}
		return 0, fmt.Errorf("update vote on issue %d: %w", id, err)
	}
	return 0, fmt.Errorf("update vote on issue %d: conflict retry limit exceeded", id)
}

func countVoteNotes(journals []redmineJournal) int {
	count := 0
	for _, j := range journals {
		if strings.Contains(j.Notes, "[+1 気になる]") {
			count++
		}
	}
	return count
}

// GetAttachmentContent fetches a Redmine attachment binary for inline image rendering.
// Only safe raster image types (png, jpeg, gif, webp) are allowed.
func (c *Client) GetAttachmentContent(ctx context.Context, id int) ([]byte, string, string, error) {
	if id <= 0 {
		return nil, "", "", fmt.Errorf("invalid attachment id")
	}
	metaEndpoint := fmt.Sprintf("%s/attachments/%d.json", c.cfg.Redmine.BaseURL, id)
	var metaResp struct {
		Attachment struct {
			ID          int    `json:"id"`
			Filename    string `json:"filename"`
			ContentType string `json:"content_type"`
			ContentURL  string `json:"content_url"`
		} `json:"attachment"`
	}
	if err := c.doJSON(ctx, http.MethodGet, metaEndpoint, nil, &metaResp); err != nil {
		return nil, "", "", fmt.Errorf("fetch attachment metadata %d: %w", id, err)
	}

	ct := strings.ToLower(strings.TrimSpace(metaResp.Attachment.ContentType))
	if !isAllowedImageContentType(ct, metaResp.Attachment.Filename) {
		return nil, "", "", fmt.Errorf("attachment %d is not an allowed image type (%s)", id, ct)
	}

	// Build download URL strictly against configured Redmine BaseURL (SSRF prevention).
	downloadURL := fmt.Sprintf("%s/attachments/download/%d/%s",
		c.cfg.Redmine.BaseURL, id, url.PathEscape(metaResp.Attachment.Filename))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("X-Redmine-API-Key", c.cfg.Redmine.APIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("redmine returned status %d for attachment %d", resp.StatusCode, id)
	}

	const maxImageBytes = 10 << 20 // 10MB cap
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) > maxImageBytes {
		return nil, "", "", fmt.Errorf("attachment %d exceeds 10MB limit", id)
	}

	detected := http.DetectContentType(data)
	if !isAllowedImageContentType(detected, metaResp.Attachment.Filename) {
		return nil, "", "", fmt.Errorf("attachment %d binary is not a safe image (%s)", id, detected)
	}
	return data, detected, metaResp.Attachment.Filename, nil
}

func isAllowedImageContentType(ct, filename string) bool {
	switch ct {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp":
		return true
	}
	if ct == "" || ct == "application/octet-stream" {
		lower := strings.ToLower(filename)
		return strings.HasSuffix(lower, ".png") ||
			strings.HasSuffix(lower, ".jpg") ||
			strings.HasSuffix(lower, ".jpeg") ||
			strings.HasSuffix(lower, ".gif") ||
			strings.HasSuffix(lower, ".webp")
	}
	return false
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, body interface{}, out interface{}) error {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Redmine-API-Key", c.cfg.Redmine.APIKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Cap response size to 10MB for safety.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &httpStatusError{StatusCode: resp.StatusCode}
	}

	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode redmine json: %w", err)
		}
	}
	return nil
}

func projectMatches(configured string, proj redmineRef) bool {
	if configured == "" {
		return true
	}
	if id, err := strconv.Atoi(configured); err == nil {
		return proj.ID == id
	}
	// If configured as identifier string, Redmine issue JSON only gives numeric ID and Name,
	// so we allow it unless numeric ID mismatches.
	return true
}

func buildRequestDescription(req model.CreateItemRequest, format string) string {
	var b strings.Builder
	isTextile := format == "textile"

	if customDesc := strings.TrimSpace(req.Description); customDesc != "" {
		b.WriteString(customDesc)
		b.WriteString("\n\n")
		if ref := strings.TrimSpace(req.ReferenceURL); ref != "" && !strings.Contains(customDesc, ref) {
			if isTextile {
				b.WriteString("h3. 参考URL\n\n")
			} else {
				b.WriteString("### 参考URL\n")
			}
			b.WriteString(ref)
			b.WriteString("\n\n")
		}
		bullet := "-"
		if isTextile {
			bullet = "*"
		}
		if requester := strings.TrimSpace(req.Requester); requester != "" {
			b.WriteString(fmt.Sprintf("%s リクエスト者: %s\n", bullet, requester))
		}
		b.WriteString(fmt.Sprintf("%s 起票元: Redmine Tech Radar\n", bullet))
		return b.String()
	}

	if isTextile {
		b.WriteString("h2. 調査リクエスト\n\n")
		if reason := strings.TrimSpace(req.Reason); reason != "" {
			b.WriteString("h3. 調査したい理由・背景\n\n")
			b.WriteString(reason)
			b.WriteString("\n\n")
		}
		if ref := strings.TrimSpace(req.ReferenceURL); ref != "" {
			b.WriteString("h3. 参考URL\n\n")
			b.WriteString(ref)
			b.WriteString("\n\n")
		}
		if requester := strings.TrimSpace(req.Requester); requester != "" {
			b.WriteString(fmt.Sprintf("* リクエスト者: %s\n", requester))
		}
		b.WriteString("* 起票元: Redmine Tech Radar\n")
		return b.String()
	}

	b.WriteString("## 調査リクエスト\n\n")
	if reason := strings.TrimSpace(req.Reason); reason != "" {
		b.WriteString("### 調査したい理由・背景\n")
		b.WriteString(reason)
		b.WriteString("\n\n")
	}
	if ref := strings.TrimSpace(req.ReferenceURL); ref != "" {
		b.WriteString("### 参考URL\n")
		b.WriteString(ref)
		b.WriteString("\n\n")
	}
	if requester := strings.TrimSpace(req.Requester); requester != "" {
		b.WriteString(fmt.Sprintf("- リクエスト者: %s\n", requester))
	}
	b.WriteString("- 起票元: Redmine Tech Radar\n")
	return b.String()
}

func resolveStatusIDForCreate(cfg *config.Config, status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "investigated":
		if len(cfg.Mapping.Statuses.Investigated.RedmineStatusIDs) > 0 {
			return cfg.Mapping.Statuses.Investigated.RedmineStatusIDs[0]
		}
	case "investigating":
		if len(cfg.Mapping.Statuses.Investigating.RedmineStatusIDs) > 0 {
			return cfg.Mapping.Statuses.Investigating.RedmineStatusIDs[0]
		}
	case "uninvestigated":
		if len(cfg.Mapping.Statuses.Uninvestigated.RedmineStatusIDs) > 0 {
			return cfg.Mapping.Statuses.Uninvestigated.RedmineStatusIDs[0]
		}
	}
	return cfg.Redmine.CreateDefaultStatusID
}

func findRingRedmineValue(cfg *config.Config, ringID string) string {
	if strings.TrimSpace(ringID) == "" {
		return ""
	}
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
