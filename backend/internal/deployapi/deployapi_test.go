package deployapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/database"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/migrations"
	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
	"github.com/moheddine-belhaj/mycloud/backend/internal/testdb"
)

// fakeDeployer records calls and answers with err (nil = OK).
type fakeDeployer struct {
	mu      sync.Mutex
	applies []*deployerv1.ApplyRequest
	deletes []*deployerv1.DeleteRequest
	err     error

	watch      []*deployerv1.WatchStatusResponse
	watchCalls int
}

// Apply records the request.
func (f *fakeDeployer) Apply(_ context.Context, in *deployerv1.ApplyRequest, _ ...grpc.CallOption) (*deployerv1.ApplyResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applies = append(f.applies, in)
	if f.err != nil {
		return nil, f.err
	}
	return &deployerv1.ApplyResponse{Namespace: "t-" + in.App.User + "-" + in.App.App, Url: "https://" + in.App.App + "-" + in.App.User + "-dev.mohedine.dev", Revision: in.Revision}, nil
}

// Delete records the request.
func (f *fakeDeployer) Delete(_ context.Context, in *deployerv1.DeleteRequest, _ ...grpc.CallOption) (*deployerv1.DeleteResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes = append(f.deletes, in)
	if f.err != nil {
		return nil, f.err
	}
	return &deployerv1.DeleteResponse{}, nil
}

// WatchStatus answers the scripted phases, then waits until the caller cancels.
func (f *fakeDeployer) WatchStatus(ctx context.Context, _ *deployerv1.WatchStatusRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[deployerv1.WatchStatusResponse], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.watchCalls++
	return &fakeWatch{ctx: ctx, msgs: append([]*deployerv1.WatchStatusResponse{}, f.watch...)}, nil
}

// fakeWatch is a WatchStatus stream with fixed messages.
type fakeWatch struct {
	grpc.ClientStream
	ctx  context.Context
	msgs []*deployerv1.WatchStatusResponse
}

// Recv returns the next message, or blocks until the stream's context ends.
func (w *fakeWatch) Recv() (*deployerv1.WatchStatusResponse, error) {
	if len(w.msgs) > 0 {
		m := w.msgs[0]
		w.msgs = w.msgs[1:]
		return m, nil
	}
	<-w.ctx.Done()
	return nil, status.FromContextError(w.ctx.Err()).Err()
}

// setWatch scripts the phases WatchStatus answers.
func (f *fakeDeployer) setWatch(phases ...deployerv1.Phase) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.watch = nil
	for _, p := range phases {
		f.watch = append(f.watch, &deployerv1.WatchStatusResponse{Phase: p, Message: strings.ToLower(p.String()), Time: timestamppb.Now()})
	}
}

// setErr changes the fake's answer.
func (f *fakeDeployer) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

// newTestAPI returns the real router on a fresh, migrated database and a fake deployer.
func newTestAPI(t *testing.T) (http.Handler, *fakeDeployer, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	if err := database.NewMigrator(pool, migrations.FS).Up(context.Background()); err != nil {
		t.Fatal(err)
	}
	fd := &fakeDeployer{}
	mux := http.NewServeMux()
	NewHandler(NewService(pool, fd), "test").Routes(mux)
	return Protect(mux), fd, pool
}

// user is a caller as ForwardAuth would present it.
type user struct{ id, name string }

var (
	mo  = user{uuid.NewString(), "mohedine"}
	ali = user{uuid.NewString(), "alice"}
)

// call sends one request as u (empty u = no identity).
func call(h http.Handler, u user, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if u.id != "" {
		r.Header.Set(identity.HeaderUserID, u.id)
		r.Header.Set(identity.HeaderUserRole, identity.RoleUser)
		r.Header.Set(identity.HeaderUserName, u.name)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// specFor returns a minimal valid spec for app name.
func specFor(name string) string {
	return `{"version":1,"name":"` + name + `","services":[{"id":"web","type":"node","repo":"https://github.com/a/b"}]}`
}

// body wraps a spec (and optional secrets JSON) into a deploy request.
func body(spec string, secrets ...string) string {
	if len(secrets) > 0 {
		return `{"spec":` + spec + `,"secrets":` + secrets[0] + `}`
	}
	return `{"spec":` + spec + `}`
}

// decode reads a JSON response.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return v
}

// TestDeployAndRedeploy covers the happy path: revisions count up, defaults are stored, secrets aren't.
func TestDeployAndRedeploy(t *testing.T) {
	h, fd, pool := newTestAPI(t)
	demo, _ := os.ReadFile("../deployspec/testdata/valid/shop.json")

	rec := call(h, mo, http.MethodPost, "/api/deployments", body(string(demo), `{"STRIPE_KEY":"sk_test_secret_value"}`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("deploy = %d %s", rec.Code, rec.Body)
	}
	d := decode[Deployment](t, rec)
	if d.App != "shop" || d.Revision != 1 || d.Status != StatusApplied || d.URL != "https://shop-mohedine-dev.mohedine.dev" {
		t.Fatalf("got %+v", d)
	}
	if got := fd.applies[0]; got.App.User != "mohedine" || got.Revision != "1" || got.Secrets["STRIPE_KEY"] != "sk_test_secret_value" {
		t.Fatalf("deployer got %+v", got)
	}
	var stored string
	if err := pool.QueryRow(context.Background(), `SELECT spec::text FROM revisions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "sk_test_secret_value") || !strings.Contains(stored, `"start": "serve:prod"`) {
		t.Fatalf("stored spec: %s", stored)
	}
	if rec := call(h, mo, http.MethodPost, "/api/deployments", body(string(demo))); decode[Deployment](t, rec).Revision != 2 {
		t.Fatalf("redeploy = %s", rec.Body)
	}
	got := decode[Deployment](t, call(h, mo, http.MethodGet, "/api/deployments/shop", ""))
	if got.Revision != 2 || len(got.Revisions) != 2 || len(got.Spec) == 0 || got.URL != d.URL {
		t.Fatalf("get = %+v", got)
	}
	list := decode[struct{ Apps []Deployment }](t, call(h, mo, http.MethodGet, "/api/deployments", "")).Apps
	if len(list) != 1 || list[0].URL != d.URL {
		t.Fatalf("list = %+v (the URL must be the one the deployer answered, it knows its environment)", list)
	}
}

// TestRefusals checks the error keys for bad requests, before the deployer is called.
func TestRefusals(t *testing.T) {
	h, fd, _ := newTestAPI(t)
	cases := []struct {
		name   string
		u      user
		body   string
		status int
		key    string
		field  string
	}{
		{"no identity", user{}, body(specFor("demo")), http.StatusUnauthorized, "", ""},
		{"no username", user{uuid.NewString(), ""}, body(specFor("demo")), http.StatusConflict, "username_required", ""},
		{"bad port", mo, body(`{"version":1,"name":"demo","services":[{"id":"web","type":"node","repo":"https://github.com/a/b","port":22}]}`), http.StatusUnprocessableEntity, "invalid_spec", "spec.services[0].port"},
		{"no spec", mo, `{}`, http.StatusUnprocessableEntity, "invalid_spec", "spec"},
		{"unlisted secret", mo, body(specFor("demo"), `{"OTHER":"x"}`), http.StatusUnprocessableEntity, "invalid_spec", "secrets.OTHER"},
		{"unknown field", mo, `{"spec":{},"image":"nginx"}`, http.StatusBadRequest, "invalid_json", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := call(h, c.u, http.MethodPost, "/api/deployments", c.body)
			if rec.Code != c.status {
				t.Fatalf("status %d %s, want %d", rec.Code, rec.Body, c.status)
			}
			if c.key == "" {
				return
			}
			e := decode[errorResponse](t, rec)
			if e.Error != c.key {
				t.Fatalf("error %q, want %q", e.Error, c.key)
			}
			if c.field != "" && (len(e.Fields) == 0 || e.Fields[0].Path != c.field) {
				t.Fatalf("fields %+v, want %s", e.Fields, c.field)
			}
		})
	}
	if len(fd.applies) != 0 {
		t.Fatalf("the deployer was called %d times for refused requests", len(fd.applies))
	}
}

// TestAppLimit checks the per-user limit, also under concurrent requests.
func TestAppLimit(t *testing.T) {
	h, _, _ := newTestAPI(t)
	var wg sync.WaitGroup
	codes := make(chan int, 6)
	for _, name := range []string{"one", "two", "three", "four", "five", "six"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- call(h, mo, http.MethodPost, "/api/deployments", body(specFor(name))).Code
		}()
	}
	wg.Wait()
	close(codes)
	ok := 0
	for c := range codes {
		if c == http.StatusAccepted {
			ok++
		} else if c != http.StatusConflict {
			t.Fatalf("unexpected status %d", c)
		}
	}
	if ok != DefaultMaxApps {
		t.Fatalf("%d apps created, want %d", ok, DefaultMaxApps)
	}
	if rec := call(h, ali, http.MethodPost, "/api/deployments", body(specFor("one"))); rec.Code != http.StatusAccepted {
		t.Fatalf("another user's limit is separate: %d %s", rec.Code, rec.Body)
	}
}

// TestDeployerAnswers maps each deployer outcome onto the HTTP answer and the stored state.
func TestDeployerAnswers(t *testing.T) {
	h, fd, pool := newTestAPI(t)
	rejected, _ := status.New(codes.InvalidArgument, "bad").WithDetails(&errdetails.BadRequest{
		FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: "spec_json.services[0].repo", Description: "nope"}},
	})
	cases := []struct {
		err    error
		status int
		key    string
	}{
		{status.Error(codes.Unimplemented, "PR 4"), http.StatusNotImplemented, "not_implemented"},
		{status.Error(codes.Unavailable, "down"), http.StatusServiceUnavailable, "deployer_unavailable"},
		{status.Error(codes.DeadlineExceeded, "slow"), http.StatusServiceUnavailable, "deployer_unavailable"},
		{status.Error(codes.PermissionDenied, "rbac"), http.StatusBadGateway, "deployer_error"},
		{rejected.Err(), http.StatusUnprocessableEntity, "invalid_spec"},
	}
	for _, c := range cases {
		fd.setErr(c.err)
		rec := call(h, mo, http.MethodPost, "/api/deployments", body(specFor("demo")))
		if rec.Code != c.status || decode[errorResponse](t, rec).Error != c.key {
			t.Fatalf("%v: %d %s", c.err, rec.Code, rec.Body)
		}
	}
	var apps int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM apps`).Scan(&apps)
	if apps != 0 {
		t.Fatalf("%d apps left after failed first deploys, want 0 (they hold no slot)", apps)
	}
	fd.setErr(nil)
	call(h, mo, http.MethodPost, "/api/deployments", body(specFor("demo")))
	fd.setErr(rejected.Err())
	rec := call(h, mo, http.MethodPost, "/api/deployments", body(specFor("demo")))
	if e := decode[errorResponse](t, rec); len(e.Fields) == 0 || e.Fields[0].Path != "spec.services[0].repo" {
		t.Fatalf("deployer violations not mapped: %+v", e)
	}
	got := decode[Deployment](t, call(h, mo, http.MethodGet, "/api/deployments/demo", ""))
	if got.Status != StatusRejected || got.Revision != 2 || got.Revisions[1].Status != StatusApplied {
		t.Fatalf("history after a rejected redeploy: %+v", got)
	}
}

// TestDeleteAndOwnership checks delete, reuse of the name, and that users only see their own apps.
func TestDeleteAndOwnership(t *testing.T) {
	h, fd, pool := newTestAPI(t)
	call(h, mo, http.MethodPost, "/api/deployments", body(specFor("demo")))

	if rec := call(h, ali, http.MethodGet, "/api/deployments/demo", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("alice sees mohedine's app: %d", rec.Code)
	}
	if rec := call(h, ali, http.MethodDelete, "/api/deployments/demo", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("alice deleted mohedine's app: %d", rec.Code)
	}
	if apps := decode[map[string][]Deployment](t, call(h, ali, http.MethodGet, "/api/deployments", ""))["apps"]; len(apps) != 0 {
		t.Fatalf("alice lists %d apps", len(apps))
	}
	if rec := call(h, mo, http.MethodGet, "/api/deployments/NOT-valid", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("bad name: %d", rec.Code)
	}

	fd.setErr(status.Error(codes.Unimplemented, "PR 4"))
	if rec := call(h, mo, http.MethodDelete, "/api/deployments/demo", ""); rec.Code != http.StatusNotImplemented {
		t.Fatalf("delete while unimplemented: %d", rec.Code)
	}
	if apps := decode[map[string][]Deployment](t, call(h, mo, http.MethodGet, "/api/deployments", ""))["apps"]; len(apps) != 1 {
		t.Fatal("a failed delete must keep the app")
	}
	fd.setErr(nil)
	if rec := call(h, mo, http.MethodDelete, "/api/deployments/demo", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if fd.deletes[len(fd.deletes)-1].App.User != "mohedine" {
		t.Fatal("deployer got the wrong owner")
	}
	if rec := call(h, mo, http.MethodPost, "/api/deployments", body(specFor("demo"))); decode[Deployment](t, rec).Revision != 1 {
		t.Fatalf("a deleted name starts over at revision 1: %s", rec.Body)
	}
	var events int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE actor_name = 'mohedine'`).Scan(&events)
	if events < 4 {
		t.Fatalf("%d audit events, want at least 4", events)
	}
}

// TestMetaRoutesAndCrossSite checks _version, _schema and the cross-origin guard.
func TestMetaRoutesAndCrossSite(t *testing.T) {
	h, _, _ := newTestAPI(t)
	if rec := call(h, user{}, http.MethodGet, "/api/deployments/_schema", ""); rec.Code != http.StatusOK || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("schema: %d", rec.Code)
	}
	if rec := call(h, user{}, http.MethodGet, "/api/deployments/_version", ""); !strings.Contains(rec.Body.String(), "deploy-api") {
		t.Fatalf("version: %s", rec.Body)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/deployments", strings.NewReader(body(specFor("demo"))))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set(identity.HeaderUserID, mo.id)
	r.Header.Set(identity.HeaderUserRole, identity.RoleUser)
	r.Header.Set(identity.HeaderUserName, mo.name)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST: %d", rec.Code)
	}
}
