package main

import (
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth"
	"github.com/prometheus/client_golang/prometheus"
)

// authMetrics turns auth's rate-limit events into Prometheus counters (M5).
type authMetrics struct {
	locked *prometheus.CounterVec
	errs   *prometheus.CounterVec
}

var _ auth.Recorder = (*authMetrics)(nil)

// newAuthMetrics registers the auth counters on reg.
func newAuthMetrics(reg prometheus.Registerer) *authMetrics {
	m := &authMetrics{
		locked: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mycloud_auth_login_locked_total",
			Help: "Login attempts refused with 429 by the failed-login limiter, by rule.",
		}, []string{"rule"}),
		errs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mycloud_auth_ratelimit_errors_total",
			Help: "Redis errors in the failed-login limiter (the request was allowed), by operation.",
		}, []string{"op"}),
	}
	for _, rule := range []string{"account_ip", "ip", "account"} {
		m.locked.WithLabelValues(rule)
	}
	for _, op := range []string{"check", "count", "reset"} {
		m.errs.WithLabelValues(op)
	}
	reg.MustRegister(m.locked, m.errs)
	return m
}

// LoginLocked counts one refused attempt.
func (m *authMetrics) LoginLocked(rule string) {
	m.locked.WithLabelValues(rule).Inc()
}

// RateLimitError counts one Redis error.
func (m *authMetrics) RateLimitError(op string) {
	m.errs.WithLabelValues(op).Inc()
}
