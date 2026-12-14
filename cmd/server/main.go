package main

import (
	"context"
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
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
	"github.com/hsrv/redmine-tech-radar/internal/server"
)

func main() {
	configPath := flag.String("config", "", "Path to YAML configuration file")
	demoMode := flag.Bool("demo", false, "Run with built-in sample data without connecting to Redmine")
	listenAddr := flag.String("listen", "", "Override server listen address (e.g. 127.0.0.1:8080)")
	checkConfig := flag.Bool("check-config", false, "Validate configuration and test Redmine connectivity, then exit")
	flag.Parse()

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
		log.Println("Starting in DEMO mode (built-in sample data, Redmine connection disabled)")
		provider = redmine.NewDemoProvider(cfg)
	} else {
		log.Printf("Connecting to Redmine at %s (project=%s)", cfg.Redmine.BaseURL, cfg.Redmine.ProjectID)
		provider = redmine.NewClient(cfg)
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
