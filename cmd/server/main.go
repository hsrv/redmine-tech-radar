package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	radarapp "github.com/hsrv/redmine-tech-radar"
	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/digest"
	"github.com/hsrv/redmine-tech-radar/internal/metrics"
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
	"github.com/hsrv/redmine-tech-radar/internal/report"
	"github.com/hsrv/redmine-tech-radar/internal/server"
)

// Version is injected at build time via -ldflags "-X main.Version=vX.Y.Z".
var Version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "Print version and exit")
	configPath := flag.String("config", "", "Path to YAML configuration file")
	demoMode := flag.Bool("demo", false, "Run with built-in sample data without connecting to Redmine")
	listenAddr := flag.String("listen", "", "Override server listen address (e.g. 127.0.0.1:8080)")
	checkConfig := flag.Bool("check-config", false, "Validate configuration and test Redmine connectivity, then exit")
	notifyDigest := flag.Bool("notify-digest", false, "Send weekly digest notification to Microsoft Teams Webhook and exit")
	dryRun := flag.Bool("dry-run", false, "Used with -notify-digest to print Teams Adaptive Card JSON without sending")
	monthlyReport := flag.Bool("monthly-report", false, "Print monthly Redmine + access trend report and exit")
	reportMonths := flag.Int("months", 6, "Number of months to include in -monthly-report (1-36)")
	reportFormat := flag.String("format", "md", "Output format for -monthly-report: md or csv")
	discoverRedmine := flag.Bool("discover-redmine", false, "Inspect Redmine metadata and generate a config.yaml template")
	redmineURLFlag := flag.String("redmine-url", "", "Redmine base URL for -discover-redmine (or REDMINE_BASE_URL env)")
	projectFlag := flag.String("project", "", "Redmine project identifier for -discover-redmine (or REDMINE_PROJECT_ID env)")
	outFile := flag.String("out", "", "Output file path for -discover-redmine (prints to stdout if empty)")
	flag.Parse()

	if *showVersion {
		fmt.Printf("redmine-tech-radar %s\n", Version)
		return
	}

	if *discoverRedmine {
		runDiscoverRedmine(*demoMode, *redmineURLFlag, *projectFlag, *outFile)
		return
	}

	if *demoMode {
		_ = os.Setenv("RADAR_DEMO_MODE", "true")
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}
	if *listenAddr != "" {
		cfg.Server.Listen = *listenAddr
	}

	if *checkConfig {
		runCheckConfig(cfg)
		return
	}

	var provider redmine.Provider
	if cfg.DemoMode {
		provider = redmine.NewDemoProvider(cfg)
	} else {
		provider = redmine.NewClient(cfg)
	}

	if *notifyDigest {
		runNotifyDigest(cfg, provider, *dryRun)
		return
	}

	if *monthlyReport {
		runMonthlyReport(cfg, provider, *reportMonths, *reportFormat)
		return
	}

	if cfg.DemoMode {
		log.Println("Starting in DEMO mode (built-in sample data, Redmine connection disabled)")
	} else {
		log.Printf("Connecting to Redmine at %s (project=%s)", cfg.Redmine.BaseURL, cfg.Redmine.ProjectID)
	}

	webFS, err := radarapp.WebDistFS()
	if err != nil {
		log.Fatalf("failed to load embedded web assets: %v", err)
	}

	srv := server.New(cfg, provider, webFS)
	srv.SetVersion(Version)
	go func() {
		warmCtx, warmCancel := context.WithTimeout(context.Background(), time.Duration(cfg.Redmine.TimeoutSeconds)*time.Second)
		defer warmCancel()
		if err := srv.Warmup(warmCtx); err != nil {
			log.Printf("Initial cache warmup skipped: %v", err)
		}
	}()
	httpServer := &http.Server{
		Addr:              cfg.Server.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("Redmine Tech Radar listening on http://%s%s", cfg.Server.Listen, cfg.Server.BasePath)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	_ = srv.FlushMetrics()
}

func runMonthlyReport(cfg *config.Config, provider redmine.Provider, months int, format string) {
	if months <= 0 {
		months = 6
	}
	timeout := time.Duration(cfg.Redmine.TimeoutSeconds) * time.Second
	if timeout < 30*time.Second {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	items, err := provider.ListItems(ctx)
	if err != nil {
		log.Fatalf("monthly-report: failed to fetch items: %v", err)
	}

	now := time.Now()
	windowStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -(months - 1), 0)
	details := report.CollectDetails(ctx, provider, items, windowStart)

	store, err := metrics.Open(strings.TrimSpace(cfg.Server.MetricsFile))
	if err != nil {
		log.Printf("monthly-report: warning: failed to read metrics_file (%v), access columns will be 0", err)
	}

	rows := report.BuildMonthlyReport(details, store, now, months)
	if strings.EqualFold(strings.TrimSpace(format), "csv") {
		fmt.Print(report.FormatCSV(rows))
		return
	}
	fmt.Print(report.FormatMarkdown(rows))
}

func runCheckConfig(cfg *config.Config) {
	fmt.Println("=== Redmine Tech Radar 設定診断 (--check-config) ===")
	if cfg.DemoMode {
		for _, r := range redmine.ValidateDemoDiagnostics(cfg) {
			fmt.Printf("[OK] %s: %s\n", r.Name, r.Detail)
		}
		fmt.Println("診断完了: 問題ありません。")
		return
	}

	client := redmine.NewClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Redmine.TimeoutSeconds)*time.Second)
	defer cancel()

	results, allOK := client.RunDiagnostics(ctx)
	for _, r := range results {
		mark := "OK"
		if !r.OK {
			mark = "NG"
		}
		fmt.Printf("[%s] %s: %s\n", mark, r.Name, r.Detail)
	}
	if !allOK {
		fmt.Println("診断完了: 一部設定に問題があります。config.yaml を確認してください。")
		os.Exit(1)
	}
	fmt.Println("診断完了: すべてのチェックに合格しました。")
}

func runNotifyDigest(cfg *config.Config, provider redmine.Provider, dryRun bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Redmine.TimeoutSeconds)*time.Second)
	defer cancel()

	items, err := provider.ListItems(ctx)
	if err != nil {
		log.Fatalf("digest: failed to fetch items: %v", err)
	}

	summary := digest.BuildSummary(items, time.Now(), cfg.Digest.Days, cfg.Digest.TopVotesLimit)
	if strings.TrimSpace(cfg.Mapping.RingFieldName) != "" {
		summary.RingFieldName = strings.TrimSpace(cfg.Mapping.RingFieldName)
	} else if rfp, ok := provider.(interface{ RingFieldName() string }); ok {
		summary.RingFieldName = strings.TrimSpace(rfp.RingFieldName())
	}
	payload := digest.BuildTeamsAdaptiveCard(cfg, summary)

	if dryRun {
		pretty, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Println(string(pretty))
		return
	}

	if err := digest.SendTeamsWebhook(ctx, cfg.Digest.WebhookURL, payload, 15*time.Second); err != nil {
		log.Fatalf("digest: failed to send Teams webhook: %v", err)
	}
	log.Printf("Weekly digest sent to Microsoft Teams (investigated=%d, ringMoved=%d, topVoted=%d, newlyAdded=%d, archived=%d)",
		len(summary.NewlyInvestigated), len(summary.RingMoved), len(summary.TopVotedUninvestigated), len(summary.NewlyAdded), len(summary.NewlyArchived))
}

func runDiscoverRedmine(demo bool, baseURL, projectID, outPath string) {
	var info *redmine.DiscoveryInfo
	if demo {
		info = redmine.DemoDiscoveryInfo()
	} else {
		if baseURL == "" {
			baseURL = os.Getenv("REDMINE_BASE_URL")
		}
		if projectID == "" {
			projectID = os.Getenv("REDMINE_PROJECT_ID")
		}
		apiKey := os.Getenv("REDMINE_API_KEY")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		var err error
		info, err = redmine.Discover(ctx, baseURL, apiKey, projectID)
		if err != nil {
			log.Fatalf("discover-redmine failed: %v", err)
		}
	}

	rendered := redmine.RenderConfigYAML(info)
	if outPath != "" {
		if err := os.WriteFile(outPath, []byte(rendered), 0600); err != nil {
			log.Fatalf("failed to write %s: %v", outPath, err)
		}
		fmt.Printf("Generated configuration template at %s\n", outPath)
		return
	}
	fmt.Print(rendered)
}
