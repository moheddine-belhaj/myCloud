# service (Helm chart)

One **generic chart** that deploys any MyCloud service: the Go services (auth, deploy-api, deployer) and, since M8,
the static frontend `web` (nginx).
Instead of copying Deployment/Service/Ingress YAML per service, a service is just a small values file.

## Files

- `Chart.yaml` – chart name and version.
- `values.yaml` – default values (resources, security context, probes port...). Every service inherits these.
- `templates/` – Kubernetes manifests written as Go templates:
  - `_helpers.tpl` – reusable snippets (`service.name`, `service.selectorLabels`, `service.labels`). Files starting with `_` are not rendered on their own.
  - `deployment.yaml` – pods, probes (`/healthz`, `/readyz`), resources, hardened security context; with `tmpDir: true` an `emptyDir` at `/tmp` (see [Static sites](#static-sites-m8)).
  - `service.yaml` – ClusterIP Service in front of the pods; with `internalPort` set, a second port `internal` that no Ingress uses (auth's ForwardAuth endpoint).
  - `ingress.yaml` – Traefik Ingress, rendered only when `ingress.enabled: true`. `ingress.middlewares` adds the `router.middlewares` annotation (`<namespace>-<name>@kubernetescrd`, built by the helper `service.middlewares`).
  - `middlewares.yaml` – only with `forwardAuth.provide: true` (auth): the Traefik Middlewares `forwardauth` and `strip-identity` for the namespace (see below).
  - `networkpolicy.yaml` – only with `networkPolicy.enabled: true`: the pods accept ingress only from the Traefik pods (`traefikNamespace` + `traefikLabels`), on ports `http` and `internal`; with `metrics.enabled` also from the Prometheus pods (`prometheusNamespace` + `prometheusLabels`) on port `metrics` only. With `networkPolicy.denyEgress: true` the pods may not open any connection (Egress without rules).
  - `servicemonitor.yaml` – only with `metrics.enabled: true`: Prometheus scrapes `/metrics` on the Service port `metrics` (see [Metrics](#metrics-m5)).
  - `serviceaccount.yaml` – only with `serviceAccount.create: true`: an own ServiceAccount, without a token unless `serviceAccount.automountToken` (see [gRPC services](#grpc-services-m7)).
  - `externalsecret.yaml` – one `ExternalSecret` per `externalSecrets` entry: ESO copies a Vault path into a Secret (sync wave -1, so it exists before the pods start).

## Templating concepts used

- **Go templates**: `{{ .Values.x }}` reads a value, `{{- if ... }}` / `{{- range ... }}` add conditionals and loops.
- **`include` + `nindent`**: reuse the helper labels and indent them correctly inside the YAML.
- **`required`**: fails the render with a clear message if a mandatory value (image tag, environment) is missing.
- **`toYaml`**: copies a whole values block (`resources`, `securityContext`) into the manifest.
- **Release name = service name**: Argo CD sets `releaseName` to the service folder name, so `auth` becomes the Deployment, Service and label name.
- **Secrets from Vault**: `externalSecrets` lists Vault paths (rendered with `tpl`, so `{{ .Values.environment }}` works); `secretEnv` maps env vars to Secret keys. Values never appear in Git.
- **Conditional database wiring**: with `database.enabled: true` the Deployment reads user/password from a Secret and builds `DATABASE_URL` using Kubernetes `$(VAR)` expansion.

## ForwardAuth (M4)

The auth release creates two Middlewares; any Ingress in the same namespace can list them in `ingress.middlewares`:

| Middleware | What it does |
|---|---|
| `strip-identity` | deletes client-sent `X-User-Id` / `X-User-Role` / `X-User-Name` (a header set to `""` is removed by Traefik) |
| `forwardauth` | asks `http://auth.<ns>.svc.cluster.local:8081/verify` first; on `200` copies `X-User-Id` / `X-User-Role` / `X-User-Name` onto the request, otherwise returns auth's `401`/`403` to the client |
| `ratelimit` | token bucket per client IP (`CF-Connecting-IP`): `average` requests per `period` with bursts up to `burst`; above that Traefik answers `429` (values `rateLimit.*`, created with `rateLimit.provide`) |

`forwardauth` sets two options explicitly (Traefik warns when they are left at their defaults):

- `trustForwardHeader: false`: Traefik drops the client's `X-Forwarded-*` headers and writes its own from the real
  request. `Verify` takes the method and host for its cross-site check from `X-Forwarded-Method`/`-Host`; trusting the
  client's values would let a cross-site `POST` claim to be a `GET`.
- `maxResponseBodySize: 4096`: `/verify` returns no body (200) or a one-line JSON error (401/403/500). A larger
  response is cut off by Traefik instead of being buffered without limit.

Order matters: `ratelimit` first (floods never reach ForwardAuth's database lookup), then `strip-identity`, then `forwardauth`. Public routes (auth's login, register) use `ratelimit` and `strip-identity`. Traefik's buckets live in memory: they reset when Traefik restarts, which is fine for a flood limit. How a service reads the headers: `backend/internal/identity/README.md`.

## Metrics (M5)

Every service listens on `METRICS_ADDR` (`:9090`, set by the chart) and serves only `GET /metrics` there.
`metrics.enabled: true` (auth sets it) adds:

| Object | What |
|---|---|
| container port + Service port `metrics` (`9090`) | never used by an Ingress |
| `ServiceMonitor` | Prometheus scrapes `/metrics` at its global interval (60 s), or `metrics.interval` |
| NetworkPolicy rule | only pods `app.kubernetes.io/name=prometheus` in `monitoring` may reach port `metrics` |

What the service exports: `backend/internal/metrics/README.md`.

## gRPC services (M7)

`grpc.enabled: true` turns the release into a gRPC service (the deployer):

| Object | HTTP service (default) | gRPC service |
|---|---|---|
| container port, env | `http`, `ADDR=:8080` | `grpc`, `GRPC_ADDR=:9000`, `GRPC_REFLECTION` |
| probes | `GET /readyz`, `GET /healthz` | Kubernetes' built-in `grpc:` probe → `grpc.health.v1.Health/Check` |
| Service port | `http` 80 | `grpc` 9000, `appProtocol: kubernetes.io/h2c` |
| NetworkPolicy | Traefik → `http` (+ `internal`) | only pods `app.kubernetes.io/name` in `grpc.clients`, same namespace → `grpc` |
| Ingress | optional | refused (`fail`): a gRPC service is never public |

`metrics` works the same for both. `serviceAccount.create: true` gives the pods their own ServiceAccount
(name = release); `automountToken` stays `false` until the service has a Role (deployer: M7 PR 4).

## Layered values (last wins)

1. `charts/service/values.yaml` – defaults
2. `deploy/services/<svc>/values.yaml` – per service
3. `deploy/services/<svc>/<env>/values.yaml` – per environment (host, image tag)

Try it locally:

```bash
helm template auth deploy/charts/service -n mycloud-dev \
  -f deploy/services/auth/values.yaml -f deploy/services/auth/dev/values.yaml
```

## Static sites (M8)

`web` (the Next.js frontend, `frontend/`) is plain files behind nginx, so it uses two options the Go services don't:

| Value | Why |
|---|---|
| `tmpDir: true` | The root filesystem stays read-only; nginx writes its pid and temp files to an `emptyDir` at `/tmp` (64 Mi). |
| `networkPolicy.denyEgress: true` | It only answers requests and never connects anywhere, so all egress is closed, DNS included. |

The `ADDR`/`METRICS_ADDR` variables the chart always sets are ignored by nginx. Probes: nginx answers `/healthz`
and `/readyz` itself (`frontend/nginx/default.conf`).
