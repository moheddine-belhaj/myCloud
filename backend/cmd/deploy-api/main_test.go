package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/database"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/migrations"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployer"
	"github.com/moheddine-belhaj/mycloud/backend/internal/grpcserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
	"github.com/moheddine-belhaj/mycloud/backend/internal/kube"
	"github.com/moheddine-belhaj/mycloud/backend/internal/testdb"
	"github.com/moheddine-belhaj/mycloud/backend/internal/vault"
)

// recordingKube stands in for the Kubernetes API: it keeps the paths it was asked to apply.
type recordingKube struct{ applied []string }

// Apply records the path.
func (k *recordingKube) Apply(_ context.Context, path string, _ any, _ string) error {
	k.applied = append(k.applied, path)
	return nil
}

// Delete does nothing.
func (k *recordingKube) Delete(context.Context, string) error { return nil }

// List finds nothing.
func (k *recordingKube) List(context.Context, string, string) ([]json.RawMessage, string, error) {
	return nil, "", nil
}

// Watch ends at once.
func (k *recordingKube) Watch(context.Context, string, string, string, func(kube.Event) error) error {
	return nil
}

// memSecrets stands in for Vault: it keeps names and versions only.
type memSecrets struct{ names map[string][]string }

// Metadata answers what was stored.
func (m *memSecrets) Metadata(_ context.Context, path string) (*vault.Metadata, error) {
	if m.names[path] == nil {
		return nil, nil
	}
	return &vault.Metadata{CurrentVersion: 1, Names: m.names[path]}, nil
}

// Write accepts the values without keeping them.
func (m *memSecrets) Write(context.Context, string, map[string]string, bool) (int, error) {
	return 1, nil
}

// SetNames keeps the names.
func (m *memSecrets) SetNames(_ context.Context, path string, names []string, _ int) error {
	m.names[path] = names
	return nil
}

// Destroy forgets the entry.
func (m *memSecrets) Destroy(_ context.Context, path string) error {
	delete(m.names, path)
	return nil
}

// TestEndToEndWithRealDeployer runs deploy-api against the real deployer (dev environment) over
// in-memory gRPC, with a recording Kubernetes API: the deployer validates again, writes both
// Applications and answers the dev URL, which deploy-api stores and shows.
func TestEndToEndWithRealDeployer(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := grpcserver.New(grpcserver.NewMetrics(prometheus.NewRegistry()), quiet)
	cfg := deployer.DefaultConfig
	cfg.Env = "dev"
	k := &recordingKube{}
	sec := &memSecrets{names: map[string][]string{}}
	deployerv1.RegisterDeployerServiceServer(srv, deployer.New(cfg, k, sec))
	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = grpcserver.Serve(ctx, srv, lis, time.Second, nil) }()

	reg := prometheus.NewRegistry()
	conn, client, err := deployapi.DialDeployer("passthrough:///bufnet", reg,
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	pool := testdb.New(t)
	if err := database.NewMigrator(pool, migrations.FS).Up(ctx); err != nil {
		t.Fatal(err)
	}
	h := newMux(deployapi.NewHandler(deployapi.NewService(pool, client), "test"))

	uid := uuid.NewString()
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/deployments", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(identity.HeaderUserID, uid)
		r.Header.Set(identity.HeaderUserRole, identity.RoleUser)
		r.Header.Set(identity.HeaderUserName, "mohedine")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	spec, _ := os.ReadFile("../../internal/deployspec/testdata/valid/demo.json")
	rec := post(`{"spec":` + string(spec) + `}`)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"url":"https://demo-mohedine-dev.mohedine.dev"`) {
		t.Fatalf("deploy through the real deployer = %d %s, want 202 with the dev URL", rec.Code, rec.Body)
	}
	if len(k.applied) != 2 || !strings.HasSuffix(k.applied[0], "/base-dev-mohedine-demo") || !strings.HasSuffix(k.applied[1], "/app-dev-mohedine-demo") {
		t.Fatalf("applied %v", k.applied)
	}
	if n := testutil.CollectAndCount(reg, "mycloud_deploy_api_deployer_calls_total"); n != 1 {
		t.Fatalf("%d call metric series, want 1", n)
	}

	shop := `{"spec":{"version":1,"name":"shop","services":[{"id":"api","type":"node","repo":"https://github.com/a/b","secrets":["STRIPE_KEY"]}]}`
	if rec := post(shop + `}`); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"secrets.STRIPE_KEY"`) {
		t.Fatalf("first deploy without the secret = %d %s, want 422 naming secrets.STRIPE_KEY", rec.Code, rec.Body)
	}
	if rec := post(shop + `,"secrets":{"STRIPE_KEY":"sk_test_only"}}`); rec.Code != http.StatusAccepted || strings.Contains(rec.Body.String(), "sk_test_only") {
		t.Fatalf("deploy with the secret = %d %s, want 202 without the value", rec.Code, rec.Body)
	}
	if rec := post(shop + `}`); rec.Code != http.StatusAccepted {
		t.Fatalf("redeploy with the stored secret = %d %s, want 202", rec.Code, rec.Body)
	}

	r := httptest.NewRequest(http.MethodGet, "/api/deployments/demo/events?until=final", nil)
	r.Header.Set(identity.HeaderUserID, uid)
	r.Header.Set(identity.HeaderUserRole, identity.RoleUser)
	r.Header.Set(identity.HeaderUserName, "mohedine")
	ev := httptest.NewRecorder()
	h.ServeHTTP(ev, r)
	if ev.Code != http.StatusOK || !strings.Contains(ev.Body.String(), `"phase":"deleted"`) {
		t.Fatalf("events through the real deployer = %d %s, want the stream with deleted (the recording API has no Applications)", ev.Code, ev.Body)
	}
}

// TestMaxApps checks MAX_APPS_PER_USER.
func TestMaxApps(t *testing.T) {
	for v, want := range map[string]int{"": deployapi.DefaultMaxApps, "5": 5} {
		if n, err := maxApps(func(string) string { return v }); err != nil || n != want {
			t.Errorf("%q: %d %v", v, n, err)
		}
	}
	for _, bad := range []string{"0", "-1", "two"} {
		if _, err := maxApps(func(string) string { return bad }); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// TestProbes checks the health routes are mounted.
func TestProbes(t *testing.T) {
	h := newMux(deployapi.NewHandler(nil, "test"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz = %d", rec.Code)
	}
}
