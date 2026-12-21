// Command deployer runs the gRPC DeployerService (M7): the only MyCloud service that creates
// tenant apps, as Argo CD Applications. It has no HTTP API and no Ingress; deploy-api is its only
// caller. See cmd/README.md.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployer"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
	"github.com/moheddine-belhaj/mycloud/backend/internal/grpcserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/httpserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/kube"
	"github.com/moheddine-belhaj/mycloud/backend/internal/metrics"
	"github.com/moheddine-belhaj/mycloud/backend/internal/vault"
)

// version is overwritten at build time by the linker (Dockerfile).
var version = "dev"

const shutdownTimeout = 20 * time.Second

// config is read from the environment the chart sets.
type config struct {
	grpcAddr    string
	metricsAddr string
	reflection  bool
	tenants     deployer.Config
	vault       vault.Config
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

// loadConfig reads GRPC_ADDR, METRICS_ADDR, GRPC_REFLECTION, the tenant settings TENANT_ENV,
// ARGOCD_NAMESPACE, TENANT_REPO_URL and TENANT_CHART_REVISION, and VAULT_ADDR, VAULT_ROLE,
// VAULT_AUTH_PATH and VAULT_MOUNT, with defaults for local runs.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{grpcAddr: getenv("GRPC_ADDR"), metricsAddr: getenv("METRICS_ADDR"), tenants: deployer.DefaultConfig}
	cfg.tenants.Env = getenv("TENANT_ENV")
	if err := deployspec.CheckEnvironment(cfg.tenants.Env); err != nil {
		return cfg, fmt.Errorf("TENANT_ENV: %w", err)
	}
	for name, field := range map[string]*string{
		"ARGOCD_NAMESPACE":      &cfg.tenants.ArgoNamespace,
		"TENANT_REPO_URL":       &cfg.tenants.RepoURL,
		"TENANT_CHART_REVISION": &cfg.tenants.ChartRevision,
	} {
		if v := getenv(name); v != "" {
			*field = v
		}
	}
	cfg.vault = vault.Config{Addr: getenv("VAULT_ADDR"), Role: getenv("VAULT_ROLE"), AuthPath: getenv("VAULT_AUTH_PATH"),
		Mount: getenv("VAULT_MOUNT"), JWTFile: saTokenFile}
	if cfg.vault.Addr != "" && cfg.vault.Role == "" {
		return cfg, errors.New("VAULT_ROLE: required when VAULT_ADDR is set")
	}
	if cfg.vault.Addr != "" && !strings.HasPrefix(cfg.vault.Addr, "https://") {
		return cfg, errors.New("VAULT_ADDR: must be https://")
	}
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
func newServer(cfg config, reg *metrics.Registry, k deployer.Kube, sec deployer.Secrets) (*grpc.Server, *health.Server) {
	srv := grpcserver.New(grpcserver.NewMetrics(reg.Registerer()), slog.Default())
	deployerv1.RegisterDeployerServiceServer(srv, deployer.New(cfg.tenants, k, sec))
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
	k, err := kubeClient(getenv)
	if err != nil {
		return err
	}
	sec := vaultClient(cfg.vault, k != nil)
	reg := metrics.New(version)
	srv, hs := newServer(cfg, reg, k, sec)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errc := make(chan error, 2)
	go func() {
		errc <- grpcserver.Serve(ctx, srv, lis, shutdownTimeout, hs.Shutdown)
	}()
	go func() {
		errc <- httpserver.Run(ctx, reg.Server(cfg.metricsAddr), shutdownTimeout)
	}()
	slog.Info("listening", "grpc_addr", cfg.grpcAddr, "metrics_addr", cfg.metricsAddr, "reflection", cfg.reflection,
		"tenant_env", cfg.tenants.Env, "argocd_namespace", cfg.tenants.ArgoNamespace, "chart_revision", cfg.tenants.ChartRevision,
		"vault_role", cfg.vault.Role, "version", version)
	first := <-errc
	cancel()
	second := <-errc
	return errors.Join(first, second)
}

// kubeClient uses the pod's ServiceAccount. Outside a pod (local runs) the deployer starts
// without one and only validates; inside a pod a missing token or CA is a startup error.
func kubeClient(getenv func(string) string) (deployer.Kube, error) {
	if getenv("KUBERNETES_SERVICE_HOST") == "" {
		slog.Warn("not in a pod: no Kubernetes access, Apply and Delete answer FailedPrecondition")
		return nil, nil
	}
	c, err := kube.InCluster()
	if err != nil {
		return nil, fmt.Errorf("kubernetes client (is the ServiceAccount token mounted?): %w", err)
	}
	return c, nil
}

// saTokenFile is the pod's ServiceAccount token, also used to log in to Vault.
const saTokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"

// vaultClient logs in to Vault with the ServiceAccount (Kubernetes auth). Without VAULT_ADDR, or
// outside a pod, apps with secrets answer FailedPrecondition; apps without secrets still deploy.
func vaultClient(cfg vault.Config, inPod bool) deployer.Secrets {
	if cfg.Addr == "" || !inPod {
		slog.Warn("no Vault access: apps with secrets answer FailedPrecondition", "vault_addr", cfg.Addr, "in_pod", inPod)
		return nil
	}
	hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true, IdleConnTimeout: 90 * time.Second,
	}}
	return vault.New(cfg, hc)
}
