package grpcserver

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// TestUnaryPanicIsInternal checks a panicking handler gives codes.Internal and is counted.
func TestUnaryPanicIsInternal(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	info := &grpc.UnaryServerInfo{FullMethod: "/mycloud.test.v1.TestService/Boom"}
	_, err := unaryInterceptor(m, quiet)(context.Background(), nil, info, func(context.Context, any) (any, error) {
		panic("boom")
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("want Internal, got %v", err)
	}
	if got := testutil.ToFloat64(m.handled.WithLabelValues("mycloud.test.v1.TestService", "Boom", "Internal")); got != 1 {
		t.Fatalf("handled counter = %v", got)
	}
}

// TestStreamPanicIsInternal does the same for a stream handler.
func TestStreamPanicIsInternal(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	info := &grpc.StreamServerInfo{FullMethod: "/mycloud.test.v1.TestService/Watch"}
	err := streamInterceptor(m, quiet)(nil, nil, info, func(any, grpc.ServerStream) error { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("want Internal, got %v", err)
	}
}

// TestSplitMethod checks the metric labels.
func TestSplitMethod(t *testing.T) {
	s, m := splitMethod("/mycloud.deployer.v1.DeployerService/Apply")
	if s != "mycloud.deployer.v1.DeployerService" || m != "Apply" {
		t.Fatalf("got %q %q", s, m)
	}
}

// TestServeAndGracefulStop serves health over an in-memory listener, counts a call and stops on cancel.
func TestServeAndGracefulStop(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	srv := New(m, quiet)
	hs := health.NewServer()
	healthpb.RegisterHealthServer(srv, hs)
	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := false
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, srv, lis, 2*time.Second, func() { stopped = true }) }()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	resp, err := healthpb.NewHealthClient(conn).Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("health: %v %v", resp, err)
	}
	if got := testutil.ToFloat64(m.handled.WithLabelValues("grpc.health.v1.Health", "Check", "OK")); got != 1 {
		t.Fatalf("handled counter = %v", got)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve didn't return after cancel")
	}
	if !stopped {
		t.Fatal("beforeStop not called")
	}
}

// TestMessageSizeLimit checks requests above MaxMessageSize are refused.
func TestMessageSizeLimit(t *testing.T) {
	srv := New(NewMetrics(prometheus.NewRegistry()), quiet)
	healthpb.RegisterHealthServer(srv, health.NewServer())
	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = Serve(ctx, srv, lis, time.Second, nil) }()
	conn, _ := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer conn.Close()
	big := make([]byte, MaxMessageSize+1)
	_, err := healthpb.NewHealthClient(conn).Check(context.Background(), &healthpb.HealthCheckRequest{Service: string(big)})
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("want ResourceExhausted, got %v", err)
	}
}
