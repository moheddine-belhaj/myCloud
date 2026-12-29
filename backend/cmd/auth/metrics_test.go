package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moheddine-belhaj/mycloud/backend/internal/metrics"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestAuthMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := newAuthMetrics(reg)

	if n, _ := testutil.GatherAndCount(reg); n != 7 {
		t.Fatalf("series before any event = %d, want 7 (pre-created at 0)", n)
	}
	m.LoginLocked("account_ip")
	m.LoginLocked("account_ip")
	m.RateLimitError("check")
	m.InviteRequested()

	if got := testutil.ToFloat64(m.locked.WithLabelValues("account_ip")); got != 2 {
		t.Errorf("locked account_ip = %v, want 2", got)
	}
	if got := testutil.ToFloat64(m.errs.WithLabelValues("check")); got != 1 {
		t.Errorf("errors check = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.requests); got != 1 {
		t.Errorf("invite requests = %v, want 1", got)
	}
}

func TestInstrumentSeesPatternThroughProtect(t *testing.T) {
	reg := metrics.New("test")
	h := reg.Instrument(newMux(nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/auth/version", nil))

	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	want := `mycloud_http_requests_total{code="200",method="GET",route="GET /api/auth/version"} 1`
	if !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("metrics miss %q", want)
	}
}
