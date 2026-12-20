package deployapi

import (
	"context"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
)

// serviceConfig retries Unavailable (deployer restarting) up to 3 times with backoff; Apply and
// Delete are safe to repeat. Each attempt is bounded by the caller's deadline (deployerTimeout).
const serviceConfig = `{
  "methodConfig": [{
    "name": [{"service": "mycloud.deployer.v1.DeployerService", "method": "Apply"},
             {"service": "mycloud.deployer.v1.DeployerService", "method": "Delete"}],
    "retryPolicy": {
      "maxAttempts": 3,
      "initialBackoff": "0.2s",
      "maxBackoff": "2s",
      "backoffMultiplier": 2,
      "retryableStatusCodes": ["UNAVAILABLE"]
    }
  }]
}`

// DialDeployer connects to the deployer (plain HTTP/2 inside the cluster; the NetworkPolicy lets
// only deploy-api in, mTLS comes in M10) and counts every call in reg. The connection is lazy:
// deploy-api starts even when the deployer is down.
func DialDeployer(addr string, reg prometheus.Registerer, extra ...grpc.DialOption) (*grpc.ClientConn, deployerv1.DeployerServiceClient, error) {
	calls := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "mycloud_deploy_api_deployer_calls_total",
		Help: "deploy-api calls to the deployer by method and gRPC code.",
	}, []string{"method", "code"})
	reg.MustRegister(calls)
	opts := append([]grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(serviceConfig),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: time.Minute, Timeout: 10 * time.Second}),
		grpc.WithChainUnaryInterceptor(countCalls(calls)),
	}, extra...)
	conn, err := grpc.NewClient(addr, opts...)
	if err != nil {
		return nil, nil, err
	}
	return conn, deployerv1.NewDeployerServiceClient(conn), nil
}

// countCalls records the gRPC code of every unary call, after retries.
func countCalls(calls *prometheus.CounterVec) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		err := invoker(ctx, method, req, reply, cc, opts...)
		calls.WithLabelValues(method[strings.LastIndex(method, "/")+1:], status.Code(err).String()).Inc()
		return err
	}
}
