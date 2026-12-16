package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":   "ok",
		"version":  s.version,
		"demoMode": s.cfg.DemoMode,
	})
}

func (s *Server) handleGetIcon(w http.ResponseWriter, r *http.Request) {
	icon := strings.TrimSpace(s.cfg.Server.Icon)
	if icon == "" || !isLocalIconFile(icon) {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(icon)
	if err != nil || len(data) == 0 || len(data) > 2<<20 {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(icon))
	ct := ""
	switch ext {
	case ".png":
		ct = "image/png"
	case ".jpg", ".jpeg":
		ct = "image/jpeg"
	case ".gif":
		ct = "image/gif"
	case ".webp":
		ct = "image/webp"
	case ".ico":
		ct = "image/x-icon"
	case ".svg":
		ct = "image/svg+xml"
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func isLocalIconFile(icon string) bool {
	if strings.HasPrefix(icon, "http://") || strings.HasPrefix(icon, "https://") || strings.HasPrefix(icon, "data:") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(icon))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".svg":
		return true
	}
	return false
}

func resolveIconPayload(icon string) (string, bool) {
	icon = strings.TrimSpace(icon)
	if icon == "" {
		return "", false
	}
	if strings.HasPrefix(icon, "http://") || strings.HasPrefix(icon, "https://") {
		return icon, true
	}
	if isLocalIconFile(icon) {
		return "./api/icon", true
	}
	// Treat as emoji or short text symbol.
	return icon, false
}

func (s *Server) handleGetMeta(w http.ResponseWriter, r *http.Request) {
	p := s.buildRadarPayload(nil)
	writeJSON(w, http.StatusOK, model.MetaPayload{
		Title:          p.Title,
		Nickname:       p.Nickname,
		AllowCreate:    p.AllowCreate,
		TextFormatting: p.TextFormatting,
		Quadrants:      p.Quadrants,
		Rings:          p.Rings,
		Statuses:       p.Statuses,
	})
}

func (s *Server) fetchRadarPayload(ctx context.Context) (model.RadarPayload, error) {
	items, err := s.provider.ListItems(ctx)
	if err != nil {
		return model.RadarPayload{}, err
	}
	return s.buildRadarPayload(items), nil
}

func (s *Server) handleGetRadar(w http.ResponseWriter, r *http.Request) {
	currentUser := s.extractTrustedUser(r)

	payload, err := s.radarCache.GetOrFetch(r.Context(), s.fetchRadarPayload)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Redmineからデータ取得に失敗しました")
		return
	}

	payload.CurrentUser = currentUser
	s.metricsStore.Record(time.Now(), "radar", s.extractRateLimitKey(r))
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleGetItemDetail(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "不正なチケットIDです")
		return
	}

	detail, err := s.provider.GetItemDetail(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "チケット詳細を取得できませんでした")
		return
	}

	// Enrich related issues with radar metadata when they exist in the current radar cache.
	if len(detail.Relations) > 0 {
		if cached, ok := s.radarCache.Get(); ok {
			byID := make(map[int]model.TechItem, len(cached.Items))
			for _, it := range cached.Items {
				byID[it.ID] = it
			}
			for i := range detail.Relations {
				if match, found := byID[detail.Relations[i].ID]; found {
					detail.Relations[i].InRadar = true
					detail.Relations[i].Name = match.Name
					detail.Relations[i].RingID = match.RingID
					detail.Relations[i].InvestigationStatus = match.InvestigationStatus
					detail.Relations[i].RedmineURL = match.RedmineURL
				}
			}
		}
	}

	s.metricsStore.Record(time.Now(), "detail", s.extractRateLimitKey(r))
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleGetAttachmentImage(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "不正な添付ファイルIDです")
		return
	}

	data, contentType, _, err := s.provider.GetAttachmentContent(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "画像を取得できませんでした")
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Redmine.AllowCreate {
		writeError(w, http.StatusForbidden, "このサーバーでは調査リクエスト起票は無効化されています")
		return
	}

	clientKey := s.extractRateLimitKey(r)
	if !s.createLimiter.Allow(clientKey) {
		writeError(w, http.StatusTooManyRequests, "リクエスト回数が上限に達しました。しばらく待ってから再試行してください")
		return
	}

	// Limit request body to 64KB to prevent abuse.
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req model.CreateItemRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "リクエスト形式が不正です")
		return
	}

	if strings.TrimSpace(req.Requester) == "" {
		if trustedUser := s.extractTrustedUser(r); trustedUser != "" {
			req.Requester = trustedUser
		}
	}

	if err := validateCreateRequest(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := s.provider.CreateItem(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Redmineへのチケット起票に失敗しました")
		return
	}

	s.radarCache.Invalidate()
	s.metricsStore.Record(time.Now(), "create", clientKey)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleVoteItem(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Redmine.AllowVote {
		writeError(w, http.StatusForbidden, "このサーバーでは投票機能は無効化されています")
		return
	}

	clientKey := s.extractRateLimitKey(r)
	if !s.createLimiter.Allow("vote:" + clientKey) {
		writeError(w, http.StatusTooManyRequests, "リクエスト回数が上限に達しました。しばらく待ってから再試行してください")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "不正なチケットIDです")
		return
	}

	voter := s.extractTrustedUser(r)
	votes, err := s.provider.VoteItem(r.Context(), id, voter)
	if err != nil {
		writeError(w, http.StatusBadGateway, "投票の記録に失敗しました")
		return
	}

	// Update the cached item's vote count in-place (copy-on-write slice) to avoid triggering
	// an expensive full Redmine refetch on every vote while keeping all users in sync.
	updated := s.radarCache.UpdateIfPresent(func(p *model.RadarPayload) {
		cloned := make([]model.TechItem, len(p.Items))
		copy(cloned, p.Items)
		for i := range cloned {
			if cloned[i].ID == id {
				cloned[i].Votes = votes
				break
			}
		}
		p.Items = cloned
	})
	if !updated {
		s.radarCache.Invalidate()
	}
	s.metricsStore.Record(time.Now(), "vote", clientKey)
	writeJSON(w, http.StatusOK, model.VoteResponse{ID: id, Votes: votes})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	s.radarCache.Invalidate()
	writeJSON(w, http.StatusOK, map[string]string{"status": "refreshed"})
}

func (s *Server) buildRadarPayload(items []model.TechItem) model.RadarPayload {
	quadrants := make([]model.QuadrantMeta, 0, len(s.cfg.Mapping.Quadrants))
	for _, q := range s.cfg.Mapping.Quadrants {
		quadrants = append(quadrants, model.QuadrantMeta{ID: q.ID, Name: q.Name})
	}
	rings := make([]model.RingMeta, 0, len(s.cfg.Mapping.Rings))
	for _, r := range s.cfg.Mapping.Rings {
		rings = append(rings, model.RingMeta{ID: r.ID, Name: r.Name, Description: r.Description})
	}
	statuses := []model.StatusMeta{
		{ID: model.StatusInvestigated, Label: s.cfg.Mapping.Statuses.Investigated.Label},
		{ID: model.StatusInvestigating, Label: s.cfg.Mapping.Statuses.Investigating.Label},
		{ID: model.StatusUninvestigated, Label: s.cfg.Mapping.Statuses.Uninvestigated.Label},
	}

	if items == nil {
		items = []model.TechItem{}
	}

	qValues := make(map[string]string, len(s.cfg.Mapping.Quadrants))
	for _, q := range s.cfg.Mapping.Quadrants {
		val := q.RedmineValue
		if val == "" {
			val = q.Name
		}
		qValues[q.ID] = val
	}
	rValues := make(map[string]string, len(s.cfg.Mapping.Rings))
	for _, r := range s.cfg.Mapping.Rings {
		val := r.RedmineValue
		if val == "" {
			val = r.Name
		}
		rValues[r.ID] = val
	}
	redmineBaseURL := s.cfg.Redmine.BaseURL
	if redmineBaseURL == "" && s.cfg.DemoMode {
		redmineBaseURL = "https://redmine.example.local"
	}
	projectID := s.cfg.Redmine.ProjectID
	if projectID == "" && s.cfg.DemoMode {
		projectID = "tech-trends"
	}

	redmineMeta := &model.RedmineSkillMeta{
		BaseURL:               redmineBaseURL,
		ProjectID:             projectID,
		TrackerID:             s.cfg.Redmine.TrackerID,
		CreateDefaultStatusID: s.cfg.Redmine.CreateDefaultStatusID,
		QuadrantSource:        s.cfg.Mapping.QuadrantSource,
		QuadrantFieldID:       s.cfg.Mapping.QuadrantFieldID,
		RingFieldID:           s.cfg.Mapping.RingFieldID,
		TagsFieldID:           s.cfg.Mapping.TagsFieldID,
		QuadrantValues:        qValues,
		RingValues:            rValues,
		StatusIDs: map[string][]int{
			"uninvestigated": s.cfg.Mapping.Statuses.Uninvestigated.RedmineStatusIDs,
			"investigating":  s.cfg.Mapping.Statuses.Investigating.RedmineStatusIDs,
			"investigated":   s.cfg.Mapping.Statuses.Investigated.RedmineStatusIDs,
		},
	}

	iconVal, iconIsImg := resolveIconPayload(s.cfg.Server.Icon)

	return model.RadarPayload{
		Title:          s.cfg.Server.Title,
		Nickname:       s.cfg.Server.Nickname,
		Icon:           iconVal,
		IconIsImage:    iconIsImg,
		DemoMode:       s.cfg.DemoMode,
		AllowCreate:    s.cfg.Redmine.AllowCreate,
		AllowVote:      s.cfg.Redmine.AllowVote,
		RecentDays:     s.cfg.Server.RecentDays,
		TextFormatting: s.cfg.Redmine.TextFormatting,
		DefaultTheme:   s.cfg.Server.DefaultTheme,
		CustomColors:   s.cfg.Server.RadarColors,
		RedmineMeta:    redmineMeta,
		FetchedAt:      time.Now(),
		Quadrants:      quadrants,
		Rings:          rings,
		Statuses:       statuses,
		Items:          items,
	}
}

func validateCreateRequest(req model.CreateItemRequest) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("技術名は必須です")
	}
	if len([]rune(name)) > 120 {
		return errors.New("技術名は120文字以内で入力してください")
	}
	if len([]rune(req.Reason)) > 2000 {
		return errors.New("調査理由は2000文字以内で入力してください")
	}
	if len([]rune(req.Description)) > 10000 {
		return errors.New("本文は10000文字以内で入力してください")
	}
	if len(req.Tags) > 10 {
		return errors.New("タグは10個以内で指定してください")
	}
	for _, tag := range req.Tags {
		if len([]rune(strings.TrimSpace(tag))) > 40 {
			return errors.New("各タグは40文字以内で指定してください")
		}
		for _, r := range tag {
			if unicode.IsControl(r) {
				return errors.New("タグに不正な制御文字が含まれています")
			}
		}
	}
	if len([]rune(req.Requester)) > 60 {
		return errors.New("リクエスト者名は60文字以内で入力してください")
	}
	if ref := strings.TrimSpace(req.ReferenceURL); ref != "" {
		if len(ref) > 500 {
			return errors.New("参考URLが長すぎます")
		}
		u, err := url.Parse(ref)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("参考URLは http:// または https:// で始まる有効なURLを指定してください")
		}
	}
	return nil
}

func extractClientIP(r *http.Request) string {
	// Only trust RemoteAddr by default so clients cannot spoof X-Forwarded-For to bypass rate limits.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) isTrustedProxy(remoteIP string) bool {
	for _, p := range s.cfg.Server.TrustedProxies {
		if strings.TrimSpace(p) == remoteIP {
			return true
		}
	}
	return false
}

// extractRateLimitKey derives a per-user/per-client key for rate limiting.
// Behind a trusted reverse proxy (e.g. IIS), it uses the authenticated user header
// or X-Forwarded-For so multiple users do not collide on 127.0.0.1.
func (s *Server) extractRateLimitKey(r *http.Request) string {
	if user := s.extractTrustedUser(r); user != "" {
		return "user:" + user
	}
	remoteIP := extractClientIP(r)
	if s.isTrustedProxy(remoteIP) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if ip := net.ParseIP(first); ip != nil {
				return "ip:" + ip.String()
			}
		}
	}
	return "ip:" + remoteIP
}

// extractTrustedUser reads the configured IIS/proxy auth header ONLY when RemoteAddr is in trusted_proxies.
func (s *Server) extractTrustedUser(r *http.Request) string {
	headerName := strings.TrimSpace(s.cfg.Server.TrustedUserHeader)
	if headerName == "" {
		return ""
	}
	if !s.isTrustedProxy(extractClientIP(r)) {
		return ""
	}
	raw := strings.TrimSpace(r.Header.Get(headerName))
	if raw == "" {
		return ""
	}
	// Strip Windows DOMAIN\ prefix if present (e.g. "CORP\yamada" -> "yamada").
	if idx := strings.LastIndex(raw, `\`); idx >= 0 && idx+1 < len(raw) {
		raw = raw[idx+1:]
	}
	runes := []rune(raw)
	if len(runes) > 60 {
		raw = string(runes[:60])
	}
	return raw
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
