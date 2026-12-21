package main

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	reflectionpb "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/grpcserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/metrics"
	"github.com/moheddine-belhaj/mycloud/backend/internal/vault"
)

// dial starts the real server on an in-memory listener and returns a client connection.
func dial(t *testing.T, cfg config) *grpc.ClientConn {
	t.Helper()
	srv, hs := newServer(cfg, metrics.New("test"), nil, nil)
	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- grpcserver.Serve(ctx, srv, lis, time.Second, hs.Shutdown) }()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close()
		cancel()
		<-done
	})
	return conn
}

// TestHealth checks the overall and the DeployerService health status, as the kubelet probes them.
func TestHealth(t *testing.T) {
	h := healthpb.NewHealthClient(dial(t, config{}))
	for _, svc := range []string{"", "mycloud.deployer.v1.DeployerService"} {
		resp, err := h.Check(context.Background(), &healthpb.HealthCheckRequest{Service: svc})
		if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
			t.Fatalf("%q: %v %v", svc, resp, err)
		}
	}
}

// TestApplyOverTheWire sends a real gRPC request: a bad spec comes back as InvalidArgument.
func TestApplyOverTheWire(t *testing.T) {
	c := deployerv1.NewDeployerServiceClient(dial(t, config{}))
	_, err := c.Apply(context.Background(), &deployerv1.ApplyRequest{
		App:      &deployerv1.AppRef{User: "mohedine", App: "demo"},
		SpecJson: []byte(`{"version":1,"name":"demo","services":[]}`),
		Revision: "1",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument, got %v", err)
	}
}

// TestReflectionOnlyWhenEnabled checks the server describes itself only with GRPC_REFLECTION=true.
// The Send error is ignored on purpose: when the server rejects the stream first, Send returns
// io.EOF and the real status (Unimplemented) only comes from Recv.
func TestReflectionOnlyWhenEnabled(t *testing.T) {
	for _, on := range []bool{false, true} {
		stream, err := reflectionpb.NewServerReflectionClient(dial(t, config{reflection: on})).ServerReflectionInfo(context.Background())
		if err == nil {
			_ = stream.Send(&reflectionpb.ServerReflectionRequest{MessageRequest: &reflectionpb.ServerReflectionRequest_ListServices{}})
			_, err = stream.Recv()
		}
		if on && err != nil {
			t.Fatalf("reflection on: %v", err)
		}
		if !on && status.Code(err) != codes.Unimplemented {
			t.Fatalf("reflection off: want Unimplemented, got %v", err)
		}
	}
}

// TestLoadConfig checks the defaults and a bad GRPC_REFLECTION value.
func TestLoadConfig(t *testing.T) {
	cfg, err := loadConfig(func(string) string { return "" })
	if err != nil || cfg.grpcAddr != ":9000" || cfg.metricsAddr != ":9090" || cfg.reflection {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}
	if cfg.tenants.Env != "" || cfg.tenants.ArgoNamespace != "argocd" || cfg.tenants.ChartRevision != "main" {
		t.Fatalf("tenant defaults: %+v", cfg.tenants)
	}
	env := map[string]string{"TENANT_ENV": "dev", "ARGOCD_NAMESPACE": "gitops", "TENANT_CHART_REVISION": "tenant-charts-v1"}
	cfg, err = loadConfig(func(k string) string { return env[k] })
	if err != nil || cfg.tenants.Env != "dev" || cfg.tenants.ArgoNamespace != "gitops" || cfg.tenants.ChartRevision != "tenant-charts-v1" {
		t.Fatalf("tenant settings: %+v %v", cfg.tenants, err)
	}
	env = map[string]string{"VAULT_ADDR": "https://vault.example:8200", "VAULT_ROLE": "deployer-dev"}
	cfg, err = loadConfig(func(k string) string { return env[k] })
	if err != nil || cfg.vault.Role != "deployer-dev" || cfg.vault.JWTFile != saTokenFile {
		t.Fatalf("vault settings: %+v %v", cfg.vault, err)
	}
	if vaultClient(cfg.vault, false) != nil || vaultClient(vault.Config{}, true) != nil || vaultClient(cfg.vault, true) == nil {
		t.Fatal("vault client only in a pod with VAULT_ADDR")
	}
	for k, v := range map[string]string{"GRPC_REFLECTION": "maybe", "TENANT_ENV": "prod", "VAULT_ADDR": "https://vault.example:8200"} {
		if _, err := loadConfig(func(name string) string { return map[string]string{k: v}[name] }); err == nil {
			t.Errorf("accepted %s=%s", k, v)
		}
	}
}

// TestVaultAddrMustBeHTTPS refuses a plain-HTTP Vault: the ServiceAccount token would travel in clear.
func TestVaultAddrMustBeHTTPS(t *testing.T) {
	env := map[string]string{"VAULT_ADDR": "http://vault.example:8200", "VAULT_ROLE": "deployer-dev"}
	if _, err := loadConfig(func(k string) string { return env[k] }); err == nil {
		t.Fatal("accepted http://")
	}
}

// TestKubeClientInAPodNeedsAToken fails at startup instead of running without access.
func TestKubeClientInAPodNeedsAToken(t *testing.T) {
	if _, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"); err == nil {
		t.Skip("running in a pod")
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.43.0.1")
	t.Setenv("KUBERNETES_SERVICE_PORT", "443")
	if _, err := kubeClient(os.Getenv); err == nil {
		t.Fatal("started without the ServiceAccount files")
	}
	if k, err := kubeClient(func(string) string { return "" }); k != nil || err != nil {
		t.Fatalf("outside a pod: %v %v", k, err)
	}
}

// TestRunStopsOnCancel runs the real listeners on free ports and stops them.
func TestRunStopsOnCancel(t *testing.T) {
	env := map[string]string{"GRPC_ADDR": "127.0.0.1:0", "METRICS_ADDR": "127.0.0.1:0"}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, func(k string) string { return env[k] }) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run didn't stop")
	}
}
