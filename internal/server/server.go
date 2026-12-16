package server

import (
	"context"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/cache"
	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/metrics"
	"github.com/hsrv/redmine-tech-radar/internal/model"
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
)

type Server struct {
	cfg           *config.Config
	provider      redmine.Provider
	radarCache    *cache.TTLCache[model.RadarPayload]
	createLimiter *FixedWindowLimiter
	metricsStore  *metrics.Store
	staticFS      fs.FS
	mux           *http.ServeMux
	version       string
}

func New(cfg *config.Config, provider redmine.Provider, staticFS fs.FS) *Server {
	ms, _ := metrics.Open(strings.TrimSpace(cfg.Server.MetricsFile))
	s := &Server{
		cfg:           cfg,
		provider:      provider,
		radarCache:    cache.New[model.RadarPayload](time.Duration(cfg.Redmine.CacheTTLSeconds) * time.Second),
		createLimiter: NewFixedWindowLimiter(cfg.Redmine.CreateRateLimitPerMin, time.Minute),
		metricsStore:  ms,
		staticFS:      staticFS,
		mux:           http.NewServeMux(),
		version:       "dev",
	}
	s.registerRoutes()
	return s
}

// FlushMetrics persists buffered access metrics to disk.
func (s *Server) FlushMetrics() error {
	return s.metricsStore.Flush()
}

// SetVersion sets the build version reported by /api/health.
func (s *Server) SetVersion(v string) {
	if trimmed := strings.TrimSpace(v); trimmed != "" {
		s.version = trimmed
	}
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/meta", s.handleGetMeta)
	s.mux.HandleFunc("GET /api/icon", s.handleGetIcon)
	s.mux.HandleFunc("GET /api/radar", s.handleGetRadar)
	s.mux.HandleFunc("GET /api/items/{id}", s.handleGetItemDetail)
	s.mux.HandleFunc("GET /api/attachments/{id}", s.handleGetAttachmentImage)
	s.mux.HandleFunc("POST /api/items", s.handleCreateItem)
	s.mux.HandleFunc("POST /api/items/{id}/vote", s.handleVoteItem)
	s.mux.HandleFunc("POST /api/refresh", s.handleRefresh)

	if s.staticFS != nil {
		fileServer := http.FileServer(http.FS(s.staticFS))
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusNotFound, "API endpoint not found")
				return
			}
			// Serve static files or fallback to index.html for SPA routes.
			cleanPath := strings.TrimPrefix(r.URL.Path, "/")
			if cleanPath == "" {
				cleanPath = "index.html"
			}
			if _, err := fs.Stat(s.staticFS, cleanPath); err != nil {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

func (s *Server) Handler() http.Handler {
	var h http.Handler = s.mux
	if bp := s.cfg.Server.BasePath; bp != "" {
		h = http.StripPrefix(bp, h)
	}
	return securityHeadersMiddleware(h)
}

// Warmup pre-populates the radar cache in the background so the first user request is fast.
func (s *Server) Warmup(ctx context.Context) error {
	_, err := s.radarCache.GetOrFetch(ctx, s.fetchRadarPayload)
	return err
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob: https:; style-src 'self' 'unsafe-inline'; script-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
