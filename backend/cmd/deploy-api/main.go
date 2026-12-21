// Command deploy-api runs the public deployments API (M7): REST under /api/deployments behind
// ForwardAuth, its own Postgres database, and the deployer as a gRPC client. See cmd/README.md.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/moheddine-belhaj/mycloud/backend/config"
	"github.com/moheddine-belhaj/mycloud/backend/internal/database"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/migrations"
	"github.com/moheddine-belhaj/mycloud/backend/internal/health"
	"github.com/moheddine-belhaj/mycloud/backend/internal/httpserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/metrics"
)

// version is overwritten at build time by the linker (Dockerfile).
var version = "dev"

// defaultDeployerAddr is the deployer's gRPC Service in the same namespace.
const defaultDeployerAddr = "dns:///deployer:9000"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "deploy-api"))
	if err := run(os.Getenv); err != nil {
		slog.Error("deploy-api stopped", "err", err)
		os.Exit(1)
	}
}

// newMux builds the router: probes plus the API, behind cross-origin protection.
func newMux(h *deployapi.Handler, checks ...health.Checker) http.Handler {
	mux := http.NewServeMux()
	health.New(checks...).Register(mux)
	h.Routes(mux)
	return deployapi.Protect(mux)
}

// maxApps reads MAX_APPS_PER_USER (default deployapi.DefaultMaxApps).
func maxApps(getenv func(string) string) (int, error) {
	v := getenv("MAX_APPS_PER_USER")
	if v == "" {
		return deployapi.DefaultMaxApps, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("MAX_APPS_PER_USER must be a number ≥ 1, got %q", v)
	}
	return n, nil
}

// run starts the server; migrations and the status follower run in the background, /readyz
// waits for the migrations.
func run(getenv func(string) string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	limit, err := maxApps(getenv)
	if err != nil {
		return err
	}
	deployerAddr := getenv("DEPLOYER_ADDR")
	if deployerAddr == "" {
		deployerAddr = defaultDeployerAddr
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	migrator := database.NewMigrator(pool, migrations.FS)
	go migrator.RunWithRetry(ctx)

	reg := metrics.New(version)
	reg.WatchPool(func() metrics.PoolStats { return pool.Stat() })
	conn, client, err := deployapi.DialDeployer(deployerAddr, reg.Registerer())
	if err != nil {
		return err
	}
	defer conn.Close()
	svc := deployapi.NewService(pool, client).WithMaxApps(limit).WithMetrics(deployapi.NewStatusMetrics(reg.Registerer()))
	go svc.RunFollower(ctx)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           reg.Instrument(newMux(deployapi.NewHandler(svc, version), database.Checker{Pool: pool}, migrator)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	slog.Info("listening", "addr", cfg.Addr, "metrics_addr", cfg.MetricsAddr, "deployer", deployerAddr, "max_apps", limit, "version", version)
	return httpserver.RunAll(ctx, cfg.ShutdownTimeout, srv, reg.Server(cfg.MetricsAddr))
}
