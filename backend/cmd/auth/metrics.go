package main

import (
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth"
	"github.com/prometheus/client_golang/prometheus"
)

// authMetrics turns auth's rate-limit events (M5) and new invite requests (M8) into Prometheus counters.
type authMetrics struct {
	locked   *prometheus.CounterVec
	errs     *prometheus.CounterVec
	requests prometheus.Counter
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
		requests: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mycloud_auth_invite_requests_total",
			Help: "Invite requests stored from /register; the MyCloudInviteRequested alert tells the admin.",
		}),
	}
	for _, rule := range []string{"account_ip", "ip", "account"} {
		m.locked.WithLabelValues(rule)
	}
	for _, op := range []string{"check", "count", "reset"} {
		m.errs.WithLabelValues(op)
	}
	reg.MustRegister(m.locked, m.errs, m.requests)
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

// InviteRequested counts one stored invite request.
func (m *authMetrics) InviteRequested() {
	m.requests.Inc()
}
