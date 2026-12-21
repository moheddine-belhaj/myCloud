package deployapi

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/store"
	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
)

// phaseEvents returns the phases of an SSE body, in order.
func phaseEvents(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "data: ") {
			i := strings.Index(line, `"phase":"`)
			rest := line[i+len(`"phase":"`):]
			out = append(out, rest[:strings.Index(rest, `"`)])
		}
	}
	return out
}

// TestPhaseName maps the deployer's enum to the stored names.
func TestPhaseName(t *testing.T) {
	if phaseName(deployerv1.Phase_PHASE_BUILDING) != PhaseBuilding || phaseName(deployerv1.Phase_PHASE_UNSPECIFIED) != "" {
		t.Fatal("phase names")
	}
	for _, p := range phases {
		if isFinal(p) != (p == PhaseRunning || p == PhaseFailed || p == PhaseDeleted) {
			t.Errorf("isFinal(%s)", p)
		}
	}
}

// TestEventsUntilFinal streams live phases and closes after running.
func TestEventsUntilFinal(t *testing.T) {
	h, fd, _ := newTestAPI(t)
	if rec := call(h, mo, http.MethodPost, "/api/deployments", body(specFor("blog"))); rec.Code != http.StatusAccepted {
		t.Fatalf("deploy %d %s", rec.Code, rec.Body)
	}
	fd.setWatch(deployerv1.Phase_PHASE_PENDING, deployerv1.Phase_PHASE_PENDING, deployerv1.Phase_PHASE_BUILDING, deployerv1.Phase_PHASE_RUNNING, deployerv1.Phase_PHASE_FAILED)
	rec := call(h, mo, http.MethodGet, "/api/deployments/blog/events?until=final", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%d %s", rec.Code, rec.Header())
	}
	if got := strings.Join(phaseEvents(rec.Body.String()), ","); got != "pending,building,running" {
		t.Fatalf("phases %s (repeat dropped, stops at running)\n%s", got, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "event: phase\ndata: {") || !strings.Contains(rec.Body.String(), `"revision":1`) {
		t.Fatalf("SSE format:\n%s", rec.Body)
	}
}

// TestEventsRefusals checks ownership, the query and the session.
func TestEventsRefusals(t *testing.T) {
	h, _, _ := newTestAPI(t)
	call(h, mo, http.MethodPost, "/api/deployments", body(specFor("blog")))
	for _, c := range []struct {
		u    user
		path string
		code int
	}{
		{ali, "/api/deployments/blog/events", http.StatusNotFound},
		{mo, "/api/deployments/nope/events", http.StatusNotFound},
		{mo, "/api/deployments/blog/events?until=forever", http.StatusBadRequest},
		{user{}, "/api/deployments/blog/events", http.StatusUnauthorized},
	} {
		if rec := call(h, c.u, http.MethodGet, c.path, ""); rec.Code != c.code {
			t.Errorf("%s as %q: %d, want %d", c.path, c.u.name, rec.Code, c.code)
		}
	}
}

// TestEventsHeartbeat keeps an idle stream alive with comment lines over a real connection.
func TestEventsHeartbeat(t *testing.T) {
	old := heartbeat
	heartbeat = 20 * time.Millisecond
	t.Cleanup(func() { heartbeat = old })
	h, fd, _ := newTestAPI(t)
	call(h, mo, http.MethodPost, "/api/deployments", body(specFor("blog")))
	fd.setWatch(deployerv1.Phase_PHASE_STARTING)
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/deployments/blog/events", nil)
	req.Header.Set(identity.HeaderUserID, mo.id)
	req.Header.Set(identity.HeaderUserRole, identity.RoleUser)
	req.Header.Set(identity.HeaderUserName, mo.name)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sawPhase := false
	for sc.Scan() {
		sawPhase = sawPhase || strings.Contains(sc.Text(), `"phase":"starting"`)
		if sc.Text() == ": ping" && sawPhase {
			return
		}
	}
	t.Fatalf("no phase then heartbeat before the stream ended: %v", sc.Err())
}

// TestFollower records phase changes without a viewer, shows them in the API, and holds the lock.
func TestFollower(t *testing.T) {
	oldF, oldL := followInterval, leaderRetry
	followInterval, leaderRetry = 20*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { followInterval, leaderRetry = oldF, oldL })
	h, fd, pool := newTestAPI(t)
	call(h, mo, http.MethodPost, "/api/deployments", body(specFor("blog")))
	fd.setWatch(deployerv1.Phase_PHASE_PENDING, deployerv1.Phase_PHASE_BUILDING, deployerv1.Phase_PHASE_BUILDING, deployerv1.Phase_PHASE_RUNNING)

	svc := NewService(pool, fd)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { svc.RunFollower(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		d := decode[Deployment](t, call(h, mo, http.MethodGet, "/api/deployments/blog", ""))
		if d.Phase == PhaseRunning && d.PhaseMessage == "phase_running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("follower didn't record running: %+v", d)
		}
		time.Sleep(20 * time.Millisecond)
	}
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM revision_events`).Scan(&n)
	if n != 3 {
		t.Fatalf("%d events, want 3 (the repeated building is dropped)", n)
	}
	list := decode[struct{ Apps []Deployment }](t, call(h, mo, http.MethodGet, "/api/deployments", "")).Apps
	if len(list) != 1 || list[0].Phase != PhaseRunning {
		t.Fatalf("list %+v", list)
	}
	if testutil.ToFloat64(svc.metrics.leader) != 1 || testutil.ToFloat64(svc.metrics.followed) != 1 ||
		testutil.ToFloat64(svc.metrics.changes.WithLabelValues(PhaseRunning)) != 1 || testutil.CollectAndCount(svc.metrics.timeToRunning) != 1 {
		t.Fatal("follower metrics")
	}
	other, _ := pool.Acquire(context.Background())
	if locked, _ := store.New(other).TryFollowerLock(context.Background(), followerLockKey); locked {
		t.Fatal("a second replica got the follower lock")
	}
	rec := call(h, mo, http.MethodGet, "/api/deployments/blog/events?until=final", "")
	if got := strings.Join(phaseEvents(rec.Body.String()), ","); got != "pending,building,running" {
		t.Fatalf("history replay: %s", got)
	}

	cancel()
	<-done
	locked, _ := store.New(other).TryFollowerLock(context.Background(), followerLockKey)
	other.Release()
	if !locked {
		t.Fatal("lock not released after the follower stopped")
	}
}

// TestWhoami echoes the identity ForwardAuth attached, and needs one.
func TestWhoami(t *testing.T) {
	h, _, _ := newTestAPI(t)
	rec := call(h, mo, http.MethodGet, "/api/deployments/_whoami", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"mohedine"`) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, rec.Header())
	}
	if rec := call(h, user{}, http.MethodGet, "/api/deployments/_whoami", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without identity: %d", rec.Code)
	}
}
