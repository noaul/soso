package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/noaul/soso/internal/httpapi"
	"github.com/noaul/soso/internal/service"
	"github.com/noaul/soso/internal/store"
	webui "github.com/noaul/soso/web"
)

var version = "dev"

func main() {
	listen := flag.String("listen", envOr("SOSO_LISTEN", "127.0.0.1:8090"), "HTTP listen address")
	dataPath := flag.String("data", envOr("SOSO_DATA", filepath.Join("data", "soso.db")), "SQLite database path")
	configPath := flag.String("config", envOr("SOSO_SINGBOX_CONFIG", filepath.Join("data", "sing-box.json")), "active sing-box config path")
	binary := flag.String("sing-box", envOr("SOSO_SINGBOX_BINARY", "sing-box"), "sing-box binary")
	serviceName := flag.String("service", envOr("SOSO_SINGBOX_SERVICE", "sing-box"), "systemd service name")
	dryRun := flag.Bool("dry-run", envBool("SOSO_DRY_RUN"), "validate structure without executing sing-box or systemctl")
	demo := flag.Bool("demo", envBool("SOSO_DEMO"), "seed RFC example data into an empty database")
	showVersion := flag.Bool("version", false, "print version")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	adminUser := os.Getenv("SOSO_ADMIN_USER")
	adminPassword := os.Getenv("SOSO_ADMIN_PASSWORD")
	if err := validateListen(*listen, adminUser, adminPassword); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(*dataPath), 0o750); err != nil {
		log.Fatalf("create data directory: %v", err)
	}
	db, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	if *demo {
		if err := db.SeedDemo(context.Background()); err != nil {
			log.Fatalf("seed demo workspace: %v", err)
		}
	}

	webFS, err := webui.FS()
	if err != nil {
		log.Fatalf("load embedded web assets: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	checker := service.Checker{Store: db, Timeout: 3 * time.Second, Interval: 30 * time.Second}
	if !*demo {
		checker.Start(ctx)
	}
	manager := service.Manager{Store: db, Binary: *binary, ConfigPath: *configPath, ServiceName: *serviceName, DryRun: *dryRun}
	api := httpapi.Server{Store: db, Manager: manager, Checker: checker, Web: webFS, AdminUser: adminUser, AdminPassword: adminPassword}
	server := &http.Server{
		Addr:              *listen,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	log.Printf("Soso %s listening on http://%s (dry-run=%t)", version, *listen, *dryRun)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}

func validateListen(address, username, password string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid listen address: %w", err)
	}
	host = strings.Trim(host, "[]")
	isLoopback := host == "localhost"
	if ip := net.ParseIP(host); ip != nil {
		isLoopback = ip.IsLoopback()
	}
	if !isLoopback && (username == "" || password == "") {
		return errors.New("SOSO_ADMIN_USER and SOSO_ADMIN_PASSWORD are required when listening outside loopback")
	}
	if (username == "") != (password == "") {
		return errors.New("SOSO_ADMIN_USER and SOSO_ADMIN_PASSWORD must both be set")
	}
	return nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envBool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
