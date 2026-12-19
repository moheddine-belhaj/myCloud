// Package grpcserver builds the gRPC server every MyCloud gRPC service uses (M7): panic
// recovery, Prometheus metrics, one log line per call, message size and keepalive limits,
// and a graceful stop. See README.md.
package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"runtime/debug"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
)

// MaxMessageSize caps every request: a spec is at most 64 KiB, secrets add a little.
const MaxMessageSize = 256 << 10

var durationBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}

// Metrics counts and times gRPC calls. Streams are timed until they end.
type Metrics struct {
	handled  *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// NewMetrics registers the gRPC collectors on reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		handled: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mycloud_grpc_server_handled_total",
			Help: "gRPC calls by service, method and status code.",
		}, []string{"service", "method", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mycloud_grpc_server_handling_seconds",
			Help:    "gRPC call duration by service and method; for streams, until the stream ends.",
			Buckets: durationBuckets,
		}, []string{"service", "method"}),
	}
	reg.MustRegister(m.handled, m.duration)
	return m
}

// New returns a server with the MyCloud interceptors and limits; register services on it.
func New(m *Metrics, log *slog.Logger, opts ...grpc.ServerOption) *grpc.Server {
	base := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(unaryInterceptor(m, log)),
		grpc.ChainStreamInterceptor(streamInterceptor(m, log)),
		grpc.MaxRecvMsgSize(MaxMessageSize),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 30 * time.Second, PermitWithoutStream: true}),
		grpc.KeepaliveParams(keepalive.ServerParameters{MaxConnectionIdle: 5 * time.Minute}),
	}
	return grpc.NewServer(append(base, opts...)...)
}

// Serve runs srv on lis until ctx ends, then runs beforeStop (e.g. health NOT_SERVING) and stops
// gracefully; calls still running after timeout are cut.
func Serve(ctx context.Context, srv *grpc.Server, lis net.Listener, timeout time.Duration, beforeStop func()) error {
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(lis) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	if beforeStop != nil {
		beforeStop()
	}
	done := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		srv.Stop()
	}
	if err := <-errc; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return err
	}
	return nil
}

// unaryInterceptor recovers panics, then records and logs every unary call.
func unaryInterceptor(m *Metrics, log *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			if p := recover(); p != nil {
				err = panicError(log, info.FullMethod, p)
			}
			m.observe(log, info.FullMethod, start, err)
		}()
		return handler(ctx, req)
	}
}

// streamInterceptor does the same for streaming calls.
func streamInterceptor(m *Metrics, log *slog.Logger) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		start := time.Now()
		defer func() {
			if p := recover(); p != nil {
				err = panicError(log, info.FullMethod, p)
			}
			m.observe(log, info.FullMethod, start, err)
		}()
		return handler(srv, ss)
	}
}

// panicError logs a recovered panic with its stack and hides it from the client.
func panicError(log *slog.Logger, method string, p any) error {
	log.Error("grpc panic", "method", method, "panic", p, "stack", string(debug.Stack()))
	return status.Error(codes.Internal, "internal error")
}

// observe records one finished call. Request and response bodies are never logged: they can hold secrets.
func (m *Metrics) observe(log *slog.Logger, fullMethod string, start time.Time, err error) {
	service, method := splitMethod(fullMethod)
	code := status.Code(err)
	elapsed := time.Since(start)
	if m != nil {
		m.handled.WithLabelValues(service, method, code.String()).Inc()
		m.duration.WithLabelValues(service, method).Observe(elapsed.Seconds())
	}
	level := slog.LevelInfo
	if code == codes.Internal || code == codes.Unknown || code == codes.DataLoss {
		level = slog.LevelError
	}
	log.Log(context.Background(), level, "grpc", "service", service, "method", method, "code", code.String(), "duration_ms", elapsed.Milliseconds())
}

// splitMethod turns "/pkg.Service/Method" into "pkg.Service" and "Method".
func splitMethod(full string) (string, string) {
	full = strings.TrimPrefix(full, "/")
	if i := strings.LastIndex(full, "/"); i >= 0 {
		return full[:i], full[i+1:]
	}
	return "unknown", full
}
