package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	radarapp "github.com/hsrv/redmine-tech-radar"
	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/digest"
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
	"github.com/hsrv/redmine-tech-radar/internal/server"
)

func main() {
	configPath := flag.String("config", "", "Path to YAML configuration file")
	demoMode := flag.Bool("demo", false, "Run with built-in sample data without connecting to Redmine")
	listenAddr := flag.String("listen", "", "Override server listen address (e.g. 127.0.0.1:8080)")
	checkConfig := flag.Bool("check-config", false, "Validate configuration and test Redmine connectivity, then exit")
	notifyDigest := flag.Bool("notify-digest", false, "Send weekly digest notification to Microsoft Teams Webhook and exit")
	dryRun := flag.Bool("dry-run", false, "Used with -notify-digest to print Teams Adaptive Card JSON without sending")
	discoverRedmine := flag.Bool("discover-redmine", false, "Inspect Redmine metadata and generate a config.yaml template")
	redmineURLFlag := flag.String("redmine-url", "", "Redmine base URL for -discover-redmine (or REDMINE_BASE_URL env)")
	projectFlag := flag.String("project", "", "Redmine project identifier for -discover-redmine (or REDMINE_PROJECT_ID env)")
	outFile := flag.String("out", "", "Output file path for -discover-redmine (prints to stdout if empty)")
	postIssue := flag.Bool("post-issue", false, "Create a Redmine issue from a JSON draft file (-input) using config.yaml mappings")
	inputFile := flag.String("input", "", "Path to JSON draft file for -post-issue")
	flag.Parse()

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

	if *postIssue {
		runPostIssue(cfg, provider, *inputFile, *dryRun)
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
	payload := digest.BuildTeamsAdaptiveCard(cfg, summary)

	if dryRun {
		pretty, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Println(string(pretty))
		return
	}

	if err := digest.SendTeamsWebhook(ctx, cfg.Digest.WebhookURL, payload, 15*time.Second); err != nil {
		log.Fatalf("digest: failed to send Teams webhook: %v", err)
	}
	log.Printf("Weekly digest sent to Microsoft Teams (investigated=%d, topVoted=%d, newlyAdded=%d)",
		len(summary.NewlyInvestigated), len(summary.TopVotedUninvestigated), len(summary.NewlyAdded))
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

func runPostIssue(cfg *config.Config, provider redmine.Provider, inputPath string, dryRun bool) {
	if inputPath == "" {
		log.Fatalf("post-issue: -input <draft.json> is required")
	}
	raw, err := os.ReadFile(inputPath)
	if err != nil {
		log.Fatalf("post-issue: failed to read %s: %v", inputPath, err)
	}
	// Strip UTF-8 BOM if written by Windows PowerShell 5.1 Set-Content -Encoding UTF8.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var in redmine.PostIssueInput
	if err := json.Unmarshal(raw, &in); err != nil {
		log.Fatalf("post-issue: invalid JSON in %s: %v", inputPath, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Redmine.TimeoutSeconds)*time.Second)
	defer cancel()

	// Check existing items for potential duplicates before posting.
	if existing, err := provider.ListItems(ctx); err == nil {
		dups := redmine.FindDuplicateCandidates(existing, in.Name)
		if len(dups) > 0 {
			fmt.Println("WARNING: Potential duplicate technologies already registered:")
			for _, d := range dups {
				fmt.Printf("  - #%d %s [%s / %s] %s\n", d.ID, d.Name, d.RingID, d.InvestigationStatus, d.RedmineURL)
			}
		}
	}

	payload, err := redmine.BuildRichIssuePayload(cfg, in)
	if err != nil {
		log.Fatalf("post-issue: %v", err)
	}

	if dryRun || cfg.DemoMode {
		pretty, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Println("=== Dry-run Redmine Issue Payload ===")
		fmt.Println(string(pretty))
		return
	}

	client, ok := provider.(*redmine.Client)
	if !ok {
		log.Fatalf("post-issue: requires Redmine client (demo_mode must be false)")
	}
	created, err := client.PostRichIssue(ctx, in)
	if err != nil {
		log.Fatalf("post-issue: %v", err)
	}
	fmt.Printf("Created Redmine issue #%d: %s\nURL: %s\n", created.ID, created.Name, created.RedmineURL)
}
