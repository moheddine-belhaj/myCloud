# metrics

Prometheus metrics for every MyCloud Go service (M5). Uses the official client
(`github.com/prometheus/client_golang`) with its own registry, so nothing leaks in from global state.

- `metrics.go` – `New(version)` registers the Go runtime, process and HTTP collectors plus `mycloud_build_info`;
  `Instrument` wraps a handler; `Server(addr)` is the separate metrics listener (only `GET /metrics`).
- `pool.go` – `WatchPool`: pgx pool numbers, read once per scrape.

## Metrics

| Metric | Type | Labels |
|---|---|---|
| `mycloud_http_requests_total` | counter | `method`, `route`, `code` |
| `mycloud_http_request_duration_seconds` | histogram (5 ms … 5 s) | `method`, `route` |
| `mycloud_build_info` | gauge, always 1 | `version` (image tag) |
| `mycloud_db_pool_{acquired,idle,total,max}_connections` | gauge | – |
| `go_*`, `process_*` | runtime and process | – |

Prometheus adds `namespace` (= environment), `service` and `pod` from the ServiceMonitor.

## Why the labels look like this

- `route` is the **ServeMux pattern** that matched (`POST /api/auth/login`, `GET /api/things/{id}`), never the raw path:
  `/api/things/42` and `/api/things/43` are one series. `Instrument` reads `Request.Pattern` after the handler
  returns, so it can wrap the whole chain (for example auth's `Protect`). No match, or rejected before routing
  (cross-site POST): `none`.
- `method` is one of the standard methods or `other`, so a client sending made-up methods can't create series.
- Exact status codes, not classes: the dashboard separates 401 (wrong password) from 429 (locked).

## Why a separate listener

`METRICS_ADDR` (default `:9090`) serves only `/metrics`. The public listener stays unchanged, no Ingress ever
routes to `9090`, and the NetworkPolicy lets only the Prometheus pods reach that port.
