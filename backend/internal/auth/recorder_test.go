package auth

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type fakeRecorder struct {
	mu       sync.Mutex
	locked   map[string]int
	errs     map[string]int
	requests int
}

func newFakeRecorder() *fakeRecorder {
	return &fakeRecorder{locked: map[string]int{}, errs: map[string]int{}}
}

func (f *fakeRecorder) LoginLocked(rule string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locked[rule]++
}

func (f *fakeRecorder) RateLimitError(op string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errs[op]++
}

func (f *fakeRecorder) InviteRequested() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++
}

func newRecordedAPI(t *testing.T, l *Limiter, rec Recorder) (http.Handler, *Service) {
	t.Helper()
	s, _ := newTestService(t)
	mux := http.NewServeMux()
	NewHandler(s).WithLimiter(l).WithRecorder(rec).Routes(mux)
	return &testAPI{Protect(mux), s}, s
}

func TestRecorderCountsLockouts(t *testing.T) {
	l, _ := newTestLimiter(t)
	rec := newFakeRecorder()
	h, s := newRecordedAPI(t, l, rec)
	newUser(t, s, "mo@example.com", RoleUser)

	for range AccountIPLimit {
		loginFrom(h, "mo@example.com", "wrong password!", "203.0.113.7")
	}
	if rec.locked["account_ip"] != 0 {
		t.Fatalf("locked before the limit: %v", rec.locked)
	}
	mustTooMany(t, loginFrom(h, "mo@example.com", "wrong password!", "203.0.113.7"))
	if rec.locked["account_ip"] != 1 {
		t.Errorf("locked = %v, want account_ip once", rec.locked)
	}
	if len(rec.errs) != 0 {
		t.Errorf("errors = %v, want none", rec.errs)
	}
}

func TestRecorderCountsRedisErrors(t *testing.T) {
	l := NewLimiter(redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: 100 * time.Millisecond}))
	rec := newFakeRecorder()
	h, s := newRecordedAPI(t, l, rec)
	newUser(t, s, "mo@example.com", RoleUser)

	loginFrom(h, "mo@example.com", "wrong password!", "203.0.113.7")
	loginFrom(h, "mo@example.com", goodPassword, "203.0.113.7")

	want := map[string]int{"check": 2, "count": 1, "reset": 1}
	for op, n := range want {
		if rec.errs[op] != n {
			t.Errorf("errors[%s] = %d, want %d (all: %v)", op, rec.errs[op], n, rec.errs)
		}
	}
}

func TestWithRecorderNilKeepsNop(t *testing.T) {
	h := NewHandler(nil).WithRecorder(nil)
	h.rec.LoginLocked("ip")
	h.rec.RateLimitError("check")
}
