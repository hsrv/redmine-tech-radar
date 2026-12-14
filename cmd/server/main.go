package main

import (
	"context"
	"flag"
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
