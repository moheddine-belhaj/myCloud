package metrics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// newTestMux returns a mux with one route answering 201 and one answering 404 on purpose.
func newTestMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/things", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("GET /api/things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	return mux
}

func TestInstrumentLabelsByPatternAndStatus(t *testing.T) {
	r := New("test")
	h := r.Instrument(newTestMux())

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/things", nil),
		httptest.NewRequest(http.MethodPost, "/api/things", nil),
		httptest.NewRequest(http.MethodGet, "/api/things/42", nil),
		httptest.NewRequest(http.MethodGet, "/api/things/43", nil),
		httptest.NewRequest(http.MethodGet, "/nowhere", nil),
		httptest.NewRequest("BREW", "/api/things", nil),
	} {
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	cases := []struct {
		labels []string
		want   float64
	}{
		{[]string{"POST", "POST /api/things", "201"}, 2},
		{[]string{"GET", "GET /api/things/{id}", "404"}, 2},
		{[]string{"GET", "none", "404"}, 1},
		{[]string{"other", "none", "405"}, 1},
	}
	for _, c := range cases {
		if got := testutil.ToFloat64(r.requests.WithLabelValues(c.labels...)); got != c.want {
			t.Errorf("requests%v = %v, want %v", c.labels, got, c.want)
		}
	}
	if n := testutil.CollectAndCount(r.duration); n != 4 {
		t.Errorf("duration series = %d, want 4 (one per method and route)", n)
	}
}

func TestInstrumentNilRegistry(t *testing.T) {
	var r *Registry
	rec := httptest.NewRecorder()
	r.Instrument(newTestMux()).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/things", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
}

func TestStatusRecorderDefaultsTo200(t *testing.T) {
	r := New("test")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	r.Instrument(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok", nil))
	if got := testutil.ToFloat64(r.requests.WithLabelValues("GET", "GET /ok", "200")); got != 1 {
		t.Fatalf("requests = %v, want 1", got)
	}
}

func TestHandlerServesMetricsOnly(t *testing.T) {
	r := New("sha-abc1234")
	h := r.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`mycloud_build_info{version="sha-abc1234"} 1`, "go_goroutines", "process_resident_memory_bytes"} {
		if !strings.Contains(body, want) {
			t.Errorf("body misses %q", want)
		}
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /healthz on the metrics listener = %d, want 404", rec.Code)
	}
}

type fakeStats struct{ acquired, idle, total, max int32 }

func (f fakeStats) AcquiredConns() int32 { return f.acquired }
func (f fakeStats) IdleConns() int32     { return f.idle }
func (f fakeStats) TotalConns() int32    { return f.total }
func (f fakeStats) MaxConns() int32      { return f.max }

func TestWatchPool(t *testing.T) {
	r := New("test")
	r.WatchPool(func() PoolStats { return fakeStats{acquired: 2, idle: 3, total: 5, max: 10} })

	want := `
# HELP mycloud_db_pool_acquired_connections Connections in use.
# TYPE mycloud_db_pool_acquired_connections gauge
mycloud_db_pool_acquired_connections 2
# HELP mycloud_db_pool_max_connections Pool size limit.
# TYPE mycloud_db_pool_max_connections gauge
mycloud_db_pool_max_connections 10
`
	err := testutil.GatherAndCompare(r.reg, strings.NewReader(want),
		"mycloud_db_pool_acquired_connections", "mycloud_db_pool_max_connections")
	if err != nil {
		t.Fatal(err)
	}
}

func TestRegistererAddsServiceMetrics(t *testing.T) {
	r := New("test")
	c := prometheus.NewCounter(prometheus.CounterOpts{Name: "mycloud_test_total", Help: "test"})
	r.Registerer().MustRegister(c)
	c.Inc()
	if n, err := testutil.GatherAndCount(r.reg, "mycloud_test_total"); err != nil || n != 1 {
		t.Fatalf("GatherAndCount = %d, %v", n, err)
	}
}
