# grpcserver

The gRPC server every MyCloud gRPC service is built with (M7), so all of them behave the same way.

| Piece | What it does |
|---|---|
| `New(metrics, log)` | `grpc.Server` with the interceptors below, max request 256 KiB, keepalive limits |
| unary + stream interceptors | recover a panic (client gets `Internal`, the log gets the stack), count and time the call, one log line |
| `NewMetrics(reg)` | `mycloud_grpc_server_handled_total{service,method,code}`, `mycloud_grpc_server_handling_seconds{service,method}` on the service's `/metrics` |
| `Serve(ctx, srv, lis, timeout, beforeStop)` | serves until `ctx` ends (SIGTERM), runs `beforeStop` (health → `NOT_SERVING`), `GracefulStop`, then a hard `Stop` after `timeout` |

The log line has service, method, status code and duration, **never** the request or response: an
`ApplyRequest` carries secret values.

Interceptors are gRPC's middleware: a function wrapped around every handler, like `metrics.Instrument`
around an `http.Handler`. A stream (`WatchStatus`) is one call from open to close, so its duration is the
whole stream.
