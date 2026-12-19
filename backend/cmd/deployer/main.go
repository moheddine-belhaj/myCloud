// Command deployer runs the gRPC DeployerService (M7): the only MyCloud service that will create
// tenant apps. It has no HTTP API and no Ingress; deploy-api is its only caller. See cmd/README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployer"
	"github.com/moheddine-belhaj/mycloud/backend/internal/grpcserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/httpserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/metrics"
)

// version is overwritten at build time by the linker (Dockerfile).
var version = "dev"

const shutdownTimeout = 20 * time.Second

// config is read from the environment the chart sets.
type config struct {
	grpcAddr    string
	metricsAddr string
	reflection  bool
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("deployer stopped", "err", err)
		os.Exit(1)
	}
}

// loadConfig reads GRPC_ADDR, METRICS_ADDR and GRPC_REFLECTION, with defaults for local runs.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{grpcAddr: getenv("GRPC_ADDR"), metricsAddr: getenv("METRICS_ADDR")}
	if cfg.grpcAddr == "" {
		cfg.grpcAddr = ":9000"
	}
	if cfg.metricsAddr == "" {
		cfg.metricsAddr = ":9090"
	}
	if v := getenv("GRPC_REFLECTION"); v != "" {
		on, err := strconv.ParseBool(v)
		if err != nil {
			return cfg, fmt.Errorf("GRPC_REFLECTION: %w", err)
		}
		cfg.reflection = on
	}
	return cfg, nil
}

// newServer builds the gRPC server with the DeployerService, health and, if enabled, reflection.
func newServer(cfg config, reg *metrics.Registry) (*grpc.Server, *health.Server) {
	srv := grpcserver.New(grpcserver.NewMetrics(reg.Registerer()), slog.Default())
	deployerv1.RegisterDeployerServiceServer(srv, deployer.New())
	hs := health.NewServer()
	healthpb.RegisterHealthServer(srv, hs)
	hs.SetServingStatus(deployerv1.DeployerService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	if cfg.reflection {
		reflection.Register(srv)
	}
	return srv, hs
}

// run serves gRPC and metrics until ctx ends or one of them fails.
func run(ctx context.Context, getenv func(string) string) error {
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	lis, err := net.Listen("tcp", cfg.grpcAddr)
	if err != nil {
		return err
	}
	reg := metrics.New(version)
	srv, hs := newServer(cfg, reg)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errc := make(chan error, 2)
	go func() {
		errc <- grpcserver.Serve(ctx, srv, lis, shutdownTimeout, hs.Shutdown)
	}()
	go func() {
		errc <- httpserver.Run(ctx, reg.Server(cfg.metricsAddr), shutdownTimeout)
	}()
	slog.Info("listening", "grpc_addr", cfg.grpcAddr, "metrics_addr", cfg.metricsAddr, "reflection", cfg.reflection, "version", version)
	first := <-errc
	cancel()
	second := <-errc
	return errors.Join(first, second)
}
