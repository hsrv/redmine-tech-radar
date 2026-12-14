package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":   "ok",
		"demoMode": s.cfg.DemoMode,
	})
}

func (s *Server) handleGetMeta(w http.ResponseWriter, r *http.Request) {
	p := s.buildRadarPayload(nil)
	writeJSON(w, http.StatusOK, model.MetaPayload{
		Title:          p.Title,
		AllowCreate:    p.AllowCreate,
		TextFormatting: p.TextFormatting,
		Quadrants:      p.Quadrants,
		Rings:          p.Rings,
		Statuses:       p.Statuses,
	})
}

func (s *Server) handleCheckDuplicate(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, "name クエリパラメータは必須です")
		return
	}
	if len([]rune(name)) > 120 {
		writeError(w, http.StatusBadRequest, "name は120文字以内で指定してください")
		return
	}

	var items []model.TechItem
	if cached, ok := s.radarCache.Get(); ok {
		items = cached.Items
	} else {
		var err error
		items, err = s.provider.ListItems(r.Context())
		if err != nil {
			writeError(w, http.StatusBadGateway, "Redmineからデータ取得に失敗しました")
			return
		}
		s.radarCache.Set(s.buildRadarPayload(items))
	}

	dups := redmine.FindDuplicateCandidates(items, name)
	if dups == nil {
		dups = []model.TechItem{}
	}
	writeJSON(w, http.StatusOK, model.DuplicateCheckResponse{
		Query:      name,
		Duplicates: dups,
	})
}

func (s *Server) handleGetRadar(w http.ResponseWriter, r *http.Request) {
	currentUser := s.extractTrustedUser(r)

	if cached, ok := s.radarCache.Get(); ok {
		cached.CurrentUser = currentUser
		writeJSON(w, http.StatusOK, cached)
		return
	}

	items, err := s.provider.ListItems(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "Redmineからデータ取得に失敗しました")
		return
	}

	payload := s.buildRadarPayload(items)
	s.radarCache.Set(payload)
	payload.CurrentUser = currentUser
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

	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Redmine.AllowCreate {
		writeError(w, http.StatusForbidden, "このサーバーでは調査リクエスト起票は無効化されています")
		return
	}

	if !s.verifySubmitToken(r) {
		writeError(w, http.StatusUnauthorized, "認証トークンが無効または不足しています")
		return
	}

	clientKey := extractClientIP(r)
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

	if err := validateCreateRequest(req, s.cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := s.provider.CreateItem(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Redmineへのチケット起票に失敗しました")
		return
	}

	s.radarCache.Invalidate()
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleVoteItem(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Redmine.AllowVote {
		writeError(w, http.StatusForbidden, "このサーバーでは投票機能は無効化されています")
		return
	}

	clientKey := extractClientIP(r)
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

	s.radarCache.Invalidate()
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

	return model.RadarPayload{
		Title:          s.cfg.Server.Title,
		DemoMode:       s.cfg.DemoMode,
		AllowCreate:    s.cfg.Redmine.AllowCreate,
		AllowVote:      s.cfg.Redmine.AllowVote,
		RecentDays:     s.cfg.Server.RecentDays,
		TextFormatting: s.cfg.Redmine.TextFormatting,
		DefaultTheme:   s.cfg.Server.DefaultTheme,
		CustomColors:   s.cfg.Server.RadarColors,
		FetchedAt:      time.Now(),
		Quadrants:      quadrants,
		Rings:          rings,
		Statuses:       statuses,
		Items:          items,
	}
}

func validateCreateRequest(req model.CreateItemRequest, cfg *config.Config) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("技術名は必須です")
	}
	if len([]rune(name)) > 120 {
		return errors.New("技術名は120文字以内で入力してください")
	}
	if req.QuadrantID != "" {
		validQ := false
		for _, q := range cfg.Mapping.Quadrants {
			if q.ID == req.QuadrantID {
				validQ = true
				break
			}
		}
		if !validQ {
			return errors.New("指定された象限IDは無効です")
		}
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

func (s *Server) verifySubmitToken(r *http.Request) bool {
	expected := strings.TrimSpace(s.cfg.Redmine.SubmitAPIToken)
	if expected == "" {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	var provided string
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		provided = strings.TrimSpace(auth[7:])
	} else {
		provided = strings.TrimSpace(r.Header.Get("X-Radar-Token"))
	}
	if len(provided) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func extractClientIP(r *http.Request) string {
	// Only trust RemoteAddr by default so clients cannot spoof X-Forwarded-For to bypass rate limits.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// extractTrustedUser reads the configured IIS/proxy auth header ONLY when RemoteAddr is in trusted_proxies.
func (s *Server) extractTrustedUser(r *http.Request) string {
	headerName := strings.TrimSpace(s.cfg.Server.TrustedUserHeader)
	if headerName == "" {
		return ""
	}
	remoteIP := extractClientIP(r)
	trusted := false
	for _, p := range s.cfg.Server.TrustedProxies {
		if strings.TrimSpace(p) == remoteIP {
			trusted = true
			break
		}
	}
	if !trusted {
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
