# MyCloud

A small self-hosted deployment platform, in the spirit of Railway or Render, running on two mini-PCs at home.

Invited users sign in with a password plus two-factor authentication (TOTP), drag service blocks (Node.js,
PostgreSQL) onto a canvas, wire them together and click Apply. Go microservices turn that graph into an
isolated deployment in its own namespace, reachable at `<app>-<user>.mohedine.dev`. A wire is the security
model: it becomes the only network path between two blocks and injects the connection string.

The project is also a hands-on DevOps platform: Go services, Kubernetes, GitOps, multi-tenant isolation and
a layered security setup, all built and run from a home lab.

> **Status:** the platform foundation is in place: CI/CD with dev → prod promotion, Argo CD, CloudNativePG,
> Vault-backed secrets, the auth service (invite registration, sessions, TOTP 2FA with recovery codes),
> ForwardAuth, three-layer rate limiting, monitoring with Prometheus, Loki, Grafana and Telegram alerts (M5), and
> the tenant runtime (M6): an app from Git with its own Postgres, locked in its namespace and checked by an
> isolation test suite. In progress: the provisioner as microservices talking gRPC (M7), starting with the
> deployment spec v1. See [Roadmap](#roadmap).

## Tech stack

| Area | Technology |
|------|------------|
| Backend | Go microservices (stdlib `net/http`, `log/slog`), pgx + sqlc, goose migrations, OpenAPI (oapi-codegen) |
| Service-to-service (M7) | gRPC + Protocol Buffers (grpc-go, buf): `deploy-api` → `deployer`, with server streaming for live status; contracts in `proto/` |
| Frontend (planned) | Next.js + React + TypeScript, React Flow canvas, Framer Motion |
| Database | PostgreSQL (CloudNativePG operator): platform data and one database per tenant app |
| Cache / rate limits | Redis (own Helm chart, ACL user, no persistence), used for login rate-limit counters |
| Tenant isolation | Namespace per app: Pod Security `restricted`, ResourceQuota, LimitRange, default-deny NetworkPolicies, ValidatingAdmissionPolicies (CEL), separate Argo CD projects |
| Containers | Docker, distroless base images; tenant apps on official Node.js images only |
| Orchestration | k3s (lightweight Kubernetes), Traefik ingress |
| CI | GitHub Actions |
| Registry | GitHub Container Registry (GHCR, private) |
| CD | Argo CD + Kustomize (GitOps) |
| Secrets | HashiCorp Vault (self-hosted on a VPS) + External Secrets Operator |
| Networking | Cloudflare (DNS, WAF, Tunnel, rate-limit rule), Tailscale (admin access) |
| Edge auth / limits | Traefik ForwardAuth, `RateLimit` and strip-identity middlewares, NetworkPolicies |
| Observability | Prometheus, Alertmanager, Grafana (kube-prometheus-stack, trimmed for k3s); Loki + Alloy for logs |

## Architecture

```mermaid
flowchart LR
    U[Browser] -->|HTTPS| CF[Cloudflare<br/>DNS · WAF · DDoS]
    CF -->|Cloudflare Tunnel| T[Traefik<br/>ForwardAuth · rate limits]
    subgraph k3s["k3s cluster (cp1 + worker1)"]
        T --> FE[Frontend + canvas<br/>planned]
        T --> AUTH[auth]
        T --> DAPI[deploy-api<br/>M7]
        DAPI ==>|gRPC| DEP[deployer<br/>M7]
        AUTH --> PG[(PostgreSQL)]
        AUTH --> R[(Redis<br/>rate limits)]
        DEP -->|Argo CD Applications| TEN
        subgraph TEN["tenant namespace t-user-app"]
            APP[Node.js app] -->|wire| TDB[(Postgres)]
        end
        T -->|app-user.mohedine.dev| APP
        MON[Prometheus · Loki · Grafana] -.-> AUTH
    end
    V[(Vault on VPS)] -->|ESO over Tailscale| k3s
    ADMIN[Admin] -->|Tailscale| k3s
```

- **Microservices:** `auth`, `deploy-api` (public REST + SSE) and `deployer` (internal gRPC, the only service
  allowed to create tenants), later `assistant` (gRPC, LLM). Each owns its data and credentials; gRPC is used
  where a typed contract and streaming matter. Design: [docs/roadmap.md](docs/roadmap.md).
- **Single origin:** everything is served from one domain. `/` is the frontend and `/api/*` goes to the
  backend, so there is no CORS and sessions use secure cookies.
- **Tenant apps** run each in a namespace `t-<user>-<app>` with guardrails the tenant can't change: no access
  to the home LAN, Tailscale or other pods, only TCP 80/443 to the internet, only allow-listed images, a
  quota (see `deploy/charts/tenant-base/README.md`).
- **Rate limiting in three layers:** a Cloudflare rule on login/register, a Traefik `RateLimit`
  middleware per client IP, and failed-login counters (per account+IP, per IP, per account) in Redis
  inside the auth service. Redis is reachable only from auth pods and the limiter fails open if Redis is down.

## Project structure

```
myCloud/
├── backend/                   Go API
│   ├── cmd/                   entry points: api/, auth/, deployer/ (gRPC), deploy-api/
│   ├── config/                configuration from environment variables
│   ├── internal/
│   │   ├── health/            /healthz and /readyz probes
│   │   ├── auth/              register, login, sessions, TOTP 2FA
│   │   ├── identity/          trusted X-User-Id from ForwardAuth
│   │   ├── metrics/           Prometheus metrics for every service
│   │   ├── kube/              minimal Kubernetes client: server-side apply, delete (deployer, M7)
│   │   ├── vault/             minimal Vault client: Kubernetes auth, write-only tenant secrets (deployer, M7)
│   │   └── deployspec/        deployment spec v1: parse, validate, map onto the tenant charts (M7)
│   ├── gen/                   Go code generated from proto/ (don't edit)
│   ├── tools/                 specctl: check specs, print chart values (not a service)
│   ├── migrations/            database migrations
│   ├── tests/                 integration tests
│   └── Dockerfile
├── frontend/                  web (M8): Next.js static export behind nginx, design system in src/ui/
├── deploy/
│   ├── apps/                  Kustomize apps: postgres/, baseline/, ghcr-pull/ (base + dev/prod overlays)
│   ├── charts/                Helm charts: service/ (generic: Go services and web), redis/, tenant-base/, tenant-app/
│   ├── data/                  per-env values for data services with their own chart (redis/)
│   ├── services/              per-service, per-env Helm values (auth/, deploy-api/, deployer/, web/)
│   ├── argocd/                Argo CD install, projects, ApplicationSets, platform and tenant apps
│   └── platform/              cloudflared, External Secrets store, monitoring, tenant admission policies
├── docs/                      roadmap.md (M7–M12, microservices and gRPC), architecture images
├── examples/                  demo-node-app/: the demo tenant app (M6)
├── infra/                     Ansible: Vault on a VPS (config, snapshots)
├── proto/                     gRPC contracts (buf): deployer/v1 (M7)
├── scripts/                   tenant-isolation-test.sh
└── .github/workflows/
    ├── backend.yml            test → validate manifests → build → deploy to dev
    ├── promote.yml            promote images and the tenant chart release dev → prod
    └── tenant-charts.yml      release the tenant charts as tenant-charts-vX.Y.Z
```

## Deployment

### Infrastructure

MyCloud runs on a **two-node k3s cluster** of Fujitsu Esprimo Q958 mini-PCs at home:

| Node | Role |
|------|------|
| `cp1` | Kubernetes control plane (also runs workloads) |
| `worker1` | Worker node |

![MyCloud architecture](docs/architecture/preview_infra.png)


- The home connection has **no public IPv4 and no open ports**. Public traffic reaches the cluster only
  through a **Cloudflare Tunnel**, at `cloud.mohedine.dev`.
- Cluster administration (`kubectl`, SSH) is possible **only over Tailscale**.

### Environments

Both environments run in the same cluster, each in its own namespace (qa was removed in M7 PR 7a: on two
small nodes it cost more than it gave):

| Environment | Namespace | How it gets updated |
|-------------|-----------|---------------------|
| dev | `mycloud-dev` | Automatically on every push to `main` |
| prod | `mycloud-prod` | Manually, by promoting what runs in dev (requires approval) |

### CI/CD pipeline

```
push to main ─► test (go vet, go test -race)
             ─► build images ghcr.io/moheddine-belhaj/mycloud-<service>:sha-<commit>
                (auth, deploy-api, deployer)
             ─► commit the new tags to deploy/services/<service>/dev/values.yaml
             ─► Argo CD syncs mycloud-dev

Actions ▸ promote  ─► (approve) copy dev's image tags and chart release to prod  ─► Argo CD syncs mycloud-prod
```

Each image is **built once and promoted**: prod runs the exact image that was tested in dev.
Git is the single source of truth. Argo CD watches `main` and applies whatever the overlays say.

## Run locally

Requires Go 1.26+ (and Docker for the container build).

```bash
cd backend
go test -race ./...
go run ./cmd/deployer         # gRPC on :9000, validates only outside the cluster
DATABASE_URL=postgres://… go run ./cmd/deploy-api   # :8080, see Troubleshooting/local_test.md

curl localhost:8080/healthz   # {"status":"ok"}
curl localhost:8080/api/deployments/_version
```

With Docker:

```bash
cd backend
docker build --build-arg VERSION=local --build-arg SERVICE=deploy-api -t mycloud-deploy-api:local .
docker run --rm -p 8080:8080 -e DATABASE_URL=postgres://… mycloud-deploy-api:local
```

## Roadmap

Each milestone is documented in [`Milestones/`](Milestones/README.md); the plan from M7 on, with the
microservices and gRPC design, is in [`docs/roadmap.md`](docs/roadmap.md).

| Milestone | What | Status |
|---|---|---|
| Foundation | k3s, Traefik, Cloudflare Tunnel, Tailscale, CI/CD, Argo CD, dev/prod, Vault + ESO, audit logging | Done |
| M1–M3 | Auth service: invites, argon2id, sessions, TOTP 2FA | Done |
| M4 | ForwardAuth, NetworkPolicies, Redis, three-layer rate limiting | Done |
| M5 | Monitoring: Prometheus, Grafana, Loki, Alloy, alerts to Telegram | Done |
| M6 | Tenant runtime: isolated namespace, Node.js app from Git, Postgres, wildcard subdomain, isolation tests | Done |
| M7 | Provisioner as microservices: `deploy-api` (REST + SSE) and `deployer` (gRPC), spec v1, live status | Done |
| M8 | Frontend: animated home page, login, 2FA, invite registration (`web`, Next.js) | In progress |
| M9 | Canvas (MVP): drag, wire, Apply | Planned |
| M10 | Operate: backups and restore tests, tenant alerts, mTLS between services, first invited users | Planned |
| M11 | LLM layer: `assistant` gRPC service, text to canvas, failed-deploy explainer | Planned |
| M12 | Custom domains (optional) | Planned |

## Author

Mohedine Belhaj
