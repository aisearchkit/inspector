package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/aisearchkit/inspector/internal/httpapi"
	"github.com/aisearchkit/inspector/internal/infrastructure/metrics/embedded"
	"github.com/aisearchkit/inspector/internal/infrastructure/persistence/sqlite"
	"github.com/aisearchkit/inspector/internal/platform/config"
	platformhttp "github.com/aisearchkit/inspector/internal/platform/httpclient"
	"github.com/aisearchkit/inspector/internal/platform/httpserver"
)

var version = "dev"

func main() {
	dataDir := flag.String("data-dir", config.Env("INSPECTOR_DATA_DIR", defaultDataDir()), "application data directory")
	addr := flag.String("listen", config.Env("INSPECTOR_LISTEN", "127.0.0.1:8080"), "HTTP listen address (default is localhost for safety)")
	dbPath := flag.String("db", config.Env("INSPECTOR_DB", ""), "SQLite database path (default: <data-dir>/data.db)")
	metricsPath := flag.String("metrics-dir", config.Env("INSPECTOR_METRICS_DIR", ""), "embedded performance metrics directory (default: <data-dir>/performance-metrics)")
	metricsRetention := flag.String("metrics-retention", config.Env("INSPECTOR_METRICS_RETENTION", "60m"), "performance history retention (5m to 6h)")
	flag.Parse()
	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "data.db")
	}
	if *metricsPath == "" {
		*metricsPath = filepath.Join(*dataDir, "performance-metrics")
	}
	st, err := sqlite.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	proxyURL, err := st.GetAppSetting("proxy_url")
	if err != nil {
		log.Fatalf("load application settings: %v", err)
	}
	if err := platformhttp.SetGlobalProxy(proxyURL); err != nil {
		log.Fatalf("load global proxy: %v", err)
	}
	retention, err := time.ParseDuration(*metricsRetention)
	if err != nil {
		log.Fatalf("invalid performance metrics retention %q: %v", *metricsRetention, err)
	}
	metricsStore, err := embedded.Open(*metricsPath, retention)
	if err != nil {
		log.Fatalf("open performance metrics storage: %v", err)
	}
	defer func() {
		if closeErr := metricsStore.Close(); closeErr != nil {
			log.Printf("close performance metrics storage: %v", closeErr)
		}
	}()
	api := httpapi.NewWithDependencies(httpapi.Dependencies{
		Clusters:            st,
		Inspections:         st,
		Diagnostics:         st,
		DiagnosticAlerts:    st,
		DiagnosticPages:     st,
		DiagnosticSchedules: st,
		Notifications:       st,
		Settings:            st,
		DevTools:            st,
		Performance:         metricsStore,
	})
	api.ProfileEnabled = config.RuntimeProfileEnabled()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.Start(ctx)
	app := httpserver.New(api.Handler(), staticHandler())
	listenErr := make(chan error, 1)
	go func() {
		log.Printf("Inspector %s listening on http://%s (database: %s, performance metrics: %s, retention: %s)", version, *addr, *dbPath, *metricsPath, metricsStore.PerformanceRetention())
		listenErr <- app.Listen(*addr)
	}()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(ch)
	select {
	case sig := <-ch:
		log.Printf("received %s, shutting down", sig)
	case listenErr := <-listenErr:
		if listenErr != nil {
			log.Printf("HTTP server stopped: %v", listenErr)
		}
	}
	cancel()
	api.Wait()
	if err := app.Shutdown(); err != nil {
		log.Printf("HTTP server shutdown: %v", err)
	}
}
func defaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "data", "inspect")
	}
	return platformDataDir(home, runtime.GOOS, os.Getenv("XDG_DATA_HOME"), os.Getenv("LOCALAPPDATA"))
}

func platformDataDir(home, goos, xdgDataHome, localAppData string) string {
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "inspect")
	case "windows":
		if localAppData != "" {
			return filepath.Join(localAppData, "inspect")
		}
		return filepath.Join(home, "AppData", "Local", "inspect")
	default:
		if filepath.IsAbs(xdgDataHome) {
			return filepath.Join(xdgDataHome, "inspect")
		}
		return filepath.Join(home, ".local", "share", "inspect")
	}
}
