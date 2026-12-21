package deployer

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/kube"
)

const (
	testAppsPath = "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications"
	testPodsPath = "/api/v1/namespaces/t-dev-mohedine-demo/pods"
)

// watchKube serves lists from maps and watches from channels the test feeds.
type watchKube struct {
	fakeKube
	mu       sync.Mutex
	lists    map[string][]json.RawMessage
	listErr  map[string]error
	watches  map[string]chan kube.Event
	selector map[string]string
}

func newWatchKube() *watchKube {
	return &watchKube{lists: map[string][]json.RawMessage{}, listErr: map[string]error{}, selector: map[string]string{},
		watches: map[string]chan kube.Event{testAppsPath: make(chan kube.Event, 16), testPodsPath: make(chan kube.Event, 16)}}
}

// List answers the current list of path.
func (k *watchKube) List(_ context.Context, path, sel string) ([]json.RawMessage, string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.selector[path] = sel
	return append([]json.RawMessage{}, k.lists[path]...), "1", k.listErr[path]
}

// Watch passes events from the path's channel until it is closed (the API server's timeout).
func (k *watchKube) Watch(ctx context.Context, path, _, _ string, fn func(kube.Event) error) error {
	k.mu.Lock()
	ch := k.watches[path]
	k.mu.Unlock()
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return nil
			}
			if err := fn(ev); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// timeout ends the current watch of path; the next one gets a new channel.
func (k *watchKube) timeout(path string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	close(k.watches[path])
	k.watches[path] = make(chan kube.Event, 16)
}

// push sends an event on the current watch of path.
func (k *watchKube) push(path, typ string, obj any) {
	raw, _ := json.Marshal(obj)
	k.mu.Lock()
	ch := k.watches[path]
	k.mu.Unlock()
	ch <- kube.Event{Type: typ, Object: raw}
}

// recStream is a WatchStatus stream that hands every message to the test.
type recStream struct {
	grpc.ServerStream
	ctx context.Context
	out chan *deployerv1.WatchStatusResponse
}

// Context is the stream's context.
func (s *recStream) Context() context.Context { return s.ctx }

// Send records one message.
func (s *recStream) Send(m *deployerv1.WatchStatusResponse) error {
	s.out <- m
	return nil
}

// next waits for the next message.
func next(t *testing.T, out chan *deployerv1.WatchStatusResponse) (deployerv1.Phase, string) {
	t.Helper()
	select {
	case m := <-out:
		return m.GetPhase(), m.GetMessage()
	case <-time.After(3 * time.Second):
		t.Fatal("no status message")
	}
	return 0, ""
}

// quiet checks nothing more is sent for a moment.
func quiet(t *testing.T, out chan *deployerv1.WatchStatusResponse) {
	t.Helper()
	select {
	case m := <-out:
		t.Fatalf("unexpected message %v %q", m.GetPhase(), m.GetMessage())
	case <-time.After(150 * time.Millisecond):
	}
}

// raw turns a test object into JSON.
func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// startWatch runs WatchStatus for mohedine/demo in dev until the test ends.
func startWatch(t *testing.T, k Kube) (chan *deployerv1.WatchStatusResponse, chan error, context.CancelFunc) {
	t.Helper()
	cfg := DefaultConfig
	cfg.Env = "dev"
	ctx, cancel := context.WithCancel(context.Background())
	stream := &recStream{ctx: ctx, out: make(chan *deployerv1.WatchStatusResponse, 16)}
	done := make(chan error, 1)
	go func() {
		done <- New(cfg, k, nil).WatchStatus(&deployerv1.WatchStatusRequest{App: &deployerv1.AppRef{User: "mohedine", App: "demo"}}, stream)
	}()
	t.Cleanup(cancel)
	return stream.out, done, cancel
}

// TestWatchStatusFollowsTheApp walks one deploy: pending, building, running, a watch timeout, delete.
func TestWatchStatusFollowsTheApp(t *testing.T) {
	k := newWatchKube()
	base, appl := app("base-dev-mohedine-demo", "", "Synced", "Healthy", ""), app("app-dev-mohedine-demo", "2", "Synced", "Progressing", "")
	k.lists[testAppsPath] = []json.RawMessage{raw(base), raw(appl)}
	out, done, cancel := startWatch(t, k)

	if p, m := next(t, out); p != deployerv1.Phase_PHASE_PENDING || m != "waiting for the pod" {
		t.Fatalf("first: %v %q", p, m)
	}
	if k.selector[testAppsPath] != "mycloud.dev/managed-by=deployer,mycloud.dev/tenant-user=mohedine,mycloud.dev/tenant-app=demo,mycloud.dev/tenant-env=dev" ||
		k.selector[testPodsPath] != "mycloud.dev/component=web" {
		t.Fatalf("selectors %v", k.selector)
	}
	k.push(testPodsPath, "ADDED", pod("web-2", "2", time.Minute, buildRunning))
	if p, _ := next(t, out); p != deployerv1.Phase_PHASE_BUILDING {
		t.Fatalf("want building, got %v", p)
	}
	ready := pod("web-2", "2", time.Minute, webReady)
	k.push(testPodsPath, "MODIFIED", ready)
	if p, _ := next(t, out); p != deployerv1.Phase_PHASE_RUNNING {
		t.Fatalf("want running, got %v", p)
	}
	k.push(testPodsPath, "MODIFIED", ready)
	quiet(t, out)

	k.mu.Lock()
	k.lists[testPodsPath] = []json.RawMessage{raw(ready)}
	k.mu.Unlock()
	k.timeout(testPodsPath)
	quiet(t, out)

	k.push(testAppsPath, "DELETED", appl)
	k.push(testAppsPath, "DELETED", base)
	if p, m := next(t, out); p != deployerv1.Phase_PHASE_PENDING || m != "deleting" {
		t.Fatalf("app gone, base left: %v %q", p, m)
	}
	if p, m := next(t, out); p != deployerv1.Phase_PHASE_DELETED || m != "not deployed" {
		t.Fatalf("both gone: %v %q", p, m)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WatchStatus ended with %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("WatchStatus didn't end after cancel")
	}
}

// TestWatchStatusWithoutPodAccess falls back to Argo CD's view, then uses the pods once readable.
func TestWatchStatusWithoutPodAccess(t *testing.T) {
	old := podPoll
	podPoll = 50 * time.Millisecond
	t.Cleanup(func() { podPoll = old })
	k := newWatchKube()
	k.lists[testAppsPath] = []json.RawMessage{raw(app("base-dev-mohedine-demo", "", "Synced", "Healthy", "")), raw(app("app-dev-mohedine-demo", "2", "Synced", "Progressing", ""))}
	k.listErr[testPodsPath] = &kube.StatusError{Code: 403, Reason: "Forbidden"}
	out, _, _ := startWatch(t, k)

	if p, m := next(t, out); p != deployerv1.Phase_PHASE_STARTING || m != "starting" {
		t.Fatalf("without pods: %v %q", p, m)
	}
	k.mu.Lock()
	delete(k.listErr, testPodsPath)
	k.lists[testPodsPath] = []json.RawMessage{raw(pod("web-2", "2", time.Minute, buildRunning))}
	k.mu.Unlock()
	if p, _ := next(t, out); p != deployerv1.Phase_PHASE_BUILDING {
		t.Fatalf("pods readable again: %v", p)
	}
}
