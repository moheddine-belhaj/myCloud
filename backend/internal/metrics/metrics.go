// Package metrics collects Prometheus metrics for a MyCloud service and serves
// them on a separate, cluster-only listener (METRICS_ADDR). See README.md.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// durationBuckets cover a fast route (a few ms) up to a slow argon2id login.
var durationBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5}

// knownMethods bounds the method label; anything else is counted as "other".
var knownMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true,
}

// Registry holds the collectors of one service. A nil *Registry records nothing.
type Registry struct {
	reg      *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// New returns a Registry with the Go runtime, process, build info and HTTP collectors.
func New(version string) *Registry {
	reg := prometheus.NewRegistry()
	r := &Registry{
		reg: reg,
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mycloud_http_requests_total",
			Help: "HTTP requests by method, route pattern and status code.",
		}, []string{"method", "route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mycloud_http_request_duration_seconds",
			Help:    "HTTP request duration by method and route pattern.",
			Buckets: durationBuckets,
		}, []string{"method", "route"}),
	}
	build := prometheus.NewGauge(prometheus.GaugeOpts{
		Name:        "mycloud_build_info",
		Help:        "Always 1; the version label is the image tag.",
		ConstLabels: prometheus.Labels{"version": version},
	})
	build.Set(1)
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		r.requests, r.duration, build,
	)
	return r
}

// Registerer lets a service add its own metrics to this Registry.
func (r *Registry) Registerer() prometheus.Registerer {
	return r.reg
}

// Handler serves GET /metrics and nothing else.
func (r *Registry) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{Registry: r.reg}))
	return mux
}

// Server returns the metrics listener with short timeouts; Prometheus scrapes it once a minute.
func (r *Registry) Server(addr string) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           r.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

// Instrument counts and times every request that next serves. The route label is the
// ServeMux pattern that matched (for example "POST /api/auth/login"), read after next
// returns; requests that matched no pattern, or were rejected before routing, get "none".
func (r *Registry) Instrument(next http.Handler) http.Handler {
	if r == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, req)
		method, route := methodLabel(req.Method), routeLabel(req.Pattern)
		r.duration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
		r.requests.WithLabelValues(method, route, strconv.Itoa(rec.status)).Inc()
	})
}

// methodLabel keeps the label set small whatever method a client sends.
func methodLabel(m string) string {
	if knownMethods[m] {
		return m
	}
	return "other"
}

// routeLabel turns an empty pattern into "none".
func routeLabel(pattern string) string {
	if pattern == "" {
		return "none"
	}
	return pattern
}

// statusRecorder remembers the status code written by the handler.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

// WriteHeader records the first status code and passes it on.
func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

// Write marks the header as written with the default 200.
func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the original writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
