# Roadmap: M7–M12, microservices and gRPC

Done so far: [Milestones/](../Milestones/README.md) (foundation, auth M1–M4, monitoring M5, tenant runtime M6,
provisioner M7).
This page is the plan from the provisioner on. Each milestone gets its own file in `Milestones/` when it starts.

## Services

MyCloud is split by responsibility, one Go service per job, each with its own data and its own credentials.
No service reads another service's tables.

| Service | Since | Owns | Exposes | Talks to |
|---|---|---|---|---|
| `auth` | M1 | users and usernames, invites, sessions, 2FA (own database) | REST `/api/auth/*`, ForwardAuth `/verify` | Postgres, Redis |
| `deploy-api` | M7 | projects, deployments, specs, status history (own database) | REST `/api/deployments/*` + SSE, behind ForwardAuth | its Postgres, `deployer` and later `assistant` over **gRPC** |
| `deployer` | M7 | nothing stored: the cluster is its state | **gRPC** `DeployerService`, inside the cluster only | Kubernetes API (Argo CD Applications), Vault `secret/tenants/*` |
| `assistant` | M11 | prompts, the LLM key | **gRPC** `AssistantService`, inside the cluster only | an LLM API |

`api` (today only `/api/whoami` and `/version`) is folded into `deploy-api` at the end of M7 (PR 6) and removed.

```mermaid
flowchart LR
  B[Browser<br/>canvas] -->|REST + SSE| T[Traefik<br/>ForwardAuth · rate limit]
  T --> AUTH[auth]
  T --> DAPI[deploy-api]
  AUTH --> ADB[(auth DB)]
  DAPI --> DDB[(deploy DB)]
  DAPI ==>|gRPC| DEP[deployer]
  DAPI -.->|gRPC, M11| AS[assistant]
  DEP -->|Applications| ARGO[Argo CD]
  DEP -->|secret/tenants/*| V[(Vault)]
  ARGO --> TEN[t-user-app]
```

## Where gRPC goes, and why there

**`deploy-api` → `deployer`** is the one internal call that needs what gRPC gives:

| Need | How gRPC covers it |
|---|---|
| A strict contract between two services that change separately | One `.proto` file, generated Go code on both sides; CI fails on a breaking change (`buf breaking`) |
| Live status: building → starting → running / failed | **Server streaming** `WatchStatus`: the deployer pushes events from its Kubernetes watches; `deploy-api` forwards them to the browser over SSE |
| A deploy must not hang forever | Deadlines travel with every call; when the browser goes away, the context is cancelled down the chain |
| The deployer is the most powerful thing in the platform (creates Argo CD Applications, writes Vault) | Its whole surface is three methods; it has no Ingress, and a NetworkPolicy lets only `deploy-api` pods reach its gRPC port |
| Health and metrics like every other service | `grpc.health.v1` with Kubernetes' native gRPC probes; Prometheus interceptors on the same `:9090` metrics port |

**`deploy-api` → `assistant`** (M11) uses it again: generating an explanation is slow and arrives in pieces,
which is a server stream, and the LLM key stays in one pod that nothing public can reach.

Where gRPC is **not** used:

| Path | Stays | Why |
|---|---|---|
| Browser → platform | REST (OpenAPI) + SSE | Works through Cloudflare, Traefik and ForwardAuth as they are; gRPC-Web would need a translating proxy |
| Traefik → `auth` (ForwardAuth) | HTTP | Traefik's ForwardAuth only speaks HTTP |
| `deploy-api` → `auth` | no call | ForwardAuth already gives `deploy-api` the user (`X-User-Id`) |
| Prometheus → services | HTTP `/metrics` | That is what Prometheus scrapes |

Security of the gRPC hop: in M7, network-level only (NetworkPolicy, no Ingress, ClusterIP), plus the
deployer validates every spec again (it never trusts `deploy-api`'s validation). mTLS between services
(cert-manager) comes in M10.

### Contract

```
proto/
├── buf.yaml                       lint (STANDARD) and breaking-change rules
├── buf.gen.yaml                   protoc-gen-go + protoc-gen-go-grpc → backend/gen/
└── mycloud/
    ├── deployer/v1/deployer.proto
    └── assistant/v1/assistant.proto        (M11)
```

Generated code is committed, and CI checks it is up to date (like `sqlc diff` today).

The spec itself travels as JSON inside the request, not as protobuf messages: `internal/deployspec` (M7 PR 1) is
the one definition of the spec, and both services run the same `Parse` and `Render` on it. A second, protobuf copy
of the spec would be one more place to drift.

```proto
syntax = "proto3";
package mycloud.deployer.v1;

service DeployerService {
  rpc Apply(ApplyRequest) returns (ApplyResponse);
  rpc Delete(DeleteRequest) returns (DeleteResponse);
  rpc WatchStatus(WatchStatusRequest) returns (stream WatchStatusResponse);
}

message AppRef {
  string user = 1;                       // [a-z][a-z0-9]{2,19}, same rule as tenant-base
  string app = 2;
}

message ApplyRequest {
  AppRef app = 1;
  bytes spec_json = 2;                   // deployment spec v1 (internal/deployspec), parsed and validated again
  string revision = 3;                   // bumped by deploy-api on every redeploy
  map<string, string> secrets = 4;       // values for the spec's secret names: to Vault, never stored or logged
}
message ApplyResponse { string namespace = 1; string url = 2; string revision = 3; }
message DeleteRequest { AppRef app = 1; }
message DeleteResponse {}
message WatchStatusRequest { AppRef app = 1; }

message WatchStatusResponse {
  Phase phase = 1;
  string message = 2;                    // short, safe to show the user
  int64 time_unix_ms = 3;
}

enum Phase {
  PHASE_UNSPECIFIED = 0;
  PHASE_PENDING = 1;
  PHASE_BUILDING = 2;
  PHASE_STARTING = 3;
  PHASE_RUNNING = 4;
  PHASE_FAILED = 5;
  PHASE_DELETED = 6;
}
```

```mermaid
sequenceDiagram
  participant B as Browser
  participant D as deploy-api
  participant P as deployer
  participant K as Argo CD / Kubernetes
  B->>D: POST /api/deployments (spec)
  D->>D: validate, check the user's limits, store
  D->>P: Apply(app, spec) · deadline 10s
  P->>P: deployspec.Parse + Render again, secrets → Vault
  P->>K: server-side apply Applications base-<user>-<app>, app-<user>-<app>
  P-->>D: namespace, url
  D-->>B: 202 + deployment id
  B->>D: GET /api/deployments/{id}/events (SSE)
  D->>P: WatchStatus(app)
  K-->>P: Application / pod changes (watch)
  P-->>D: stream: BUILDING, STARTING, RUNNING
  D-->>B: SSE events
```

## Environments and tenants

dev and prod are platform environments (qa was removed in M7 PR 7a: on two small nodes it cost more than it
gave). Each runs its own `deploy-api` and `deployer`, in one cluster, so the deployers must never touch each
other's tenants:

| Platform env | Tenant namespace | Tenant host |
|---|---|---|
| prod | `t-<user>-<app>` | `<app>-<user>.mohedine.dev` |
| dev | `t-dev-<user>-<app>` | `<app>-<user>-dev.mohedine.dev` |

`dev` and `prod` (and `qa`, kept reserved) are reserved user names in `tenant-base`, so no real user collides
with a prefix.
Promoting the platform (`promote.yml`) never copies or restarts tenant apps.

**Chart release tags**: tenant Applications pin a Git tag (`tenant-base-0.2.0`, `tenant-app-0.3.0`), not `main`.
Each deployer has the chart versions it uses in its own values, so a chart change reaches dev tenants first and
prod tenants only when prod's pinned version is bumped, the same way an image is promoted. CI fails when a chart
changes without a version bump, and a workflow tags `<chart>-<version>` on `main`.

## M7: provisioner (microservices + gRPC) ✅

| PR | What |
|---|---|
| 1 | **Deployment spec v1** (`backend/internal/deployspec`): Go types, strict parsing, defaults, validation (the same rules as the charts' schemas, checked by a test), spec → chart values mapping, JSON Schema, `specctl`, examples, tests |
| 2 | **Proto and deployer skeleton**: `proto/` with buf (lint, breaking check, generated code check in CI), `cmd/deployer` gRPC server with health, metrics interceptors and full request validation (then `Unimplemented`); chart `service` gets a `grpc` block (gRPC probes, NetworkPolicy only from `deploy-api`, no Ingress) and an own ServiceAccount without rights; dev only |
| 3a | **Usernames in auth**: `users.username` (same rule as tenant owners), registration and CLI, `X-User-Name` through ForwardAuth, so deploy-api knows the owner name for `t-<user>-<app>` |
| 3b | **deploy-api**: REST (OpenAPI) `POST/GET/DELETE /api/deployments`, own database (goose + sqlc), per-user limits (number of apps), audit log, gRPC client with deadlines and retries on `Unavailable` |
| 4a | **Apply and Delete for real**: the deployer builds the two Applications exactly like `deploy/argocd/tenants.yaml` (server-side apply, field manager `mycloud-deployer`, own small `internal/kube` client), env prefixes (`t-dev-<user>-<app>`, `<app>-<user>-dev`), RBAC: create/patch/delete Applications in `argocd` and nothing else, plus an admission policy that only lets the deployer write the tenant shape; deploy-api stores the URL the deployer answers |
| 4b | **Secrets and pinned charts**: secret values to Vault (role `deployer-dev`, write-only on `secret/tenants/dev/*`), an ExternalSecret in the tenant through a separate store `vault-tenants` (role `eso-tenants`), an admission policy pinning each tenant to its own Vault path; tenant charts released as `tenant-charts-vX.Y.Z` tags by CI and the dev deployer pointed at the tag |
| 5a | **Live status in the deployer**: `WatchStatus` lists and watches the two Applications and the tenant's web pods and streams pending → building → starting → running / failed with safe messages; pods readable only in tenant namespaces (RoleBinding from `tenant-base` 0.4.0, chart release 1.1.0) |
| 5b | **Live status for users**: deploy-api serves SSE (`GET /api/deployments/{name}/events`) from `WatchStatus`, stores phase history, the revision's status follows it; metrics (applies by result, open streams), alerts (`DeployerDown`, failed applies), a Grafana row |
| 6 | **Cleanup**: `/api/whoami` moves to deploy-api as `/api/deployments/_whoami`, the old `api` app (Kustomize, CI entry, Ingress, db access, log labels) is removed |
| 7a | **No more qa**: the qa environment is removed (folders, Argo CD apps, namespace, Vault paths, Cloudflare hostname, the `qa` value in the deployer, charts and policies); `promote.yml` goes dev → prod with approval and takes the images and the tenant chart release along |
| 7b | **deploy-api and deployer in prod**: prod folders (`TENANT_ENV: ""`), RoleBinding and Vault role `deployer-prod`, the `deploy` database in prod |
| 7c | **The demo moves to the prod deployer** (same address), the isolation test runs against a deployer-made tenant, M7 done |

Done when: a `curl` with a spec gives a running app at its URL with live events over SSE, a delete removes it
and its namespace, and `scripts/tenant-isolation-test.sh` passes against a tenant the deployer created.

## M8–M12

| Milestone | What |
|---|---|
| M8 | Frontend (Next.js): animated home page, login, 2FA, invite registration, on `auth`'s REST API; its own service `web` (static export behind nginx). Plan: [Milestones/17-m8-frontend.md](../Milestones/17-m8-frontend.md) |
| M9 | Canvas MVP (React Flow): drag Node.js and Postgres blocks, wire them, Apply → `deploy-api`, live status over SSE; tenant apps go public (the testing Access application is removed) |
| M10 | Operate: tenant database backups and restore tests, tenant alerts, mTLS between services, first invited users |
| M11 | LLM layer: `assistant` gRPC service, `DraftSpec` (text → spec v1, checked by the same validation) and `ExplainFailure` (server stream: events + Loki logs → a plain explanation) |
| M12 | Custom domains (optional) |

## Later (not scheduled)

| Idea | What is decided | Open |
|---|---|---|
| Sign in with GitHub and Google | Lives in `auth` (no new service): one redirect route and one callback route per provider; auth links the provider identity to a user and hands out the same `__Host-session` cookie, so ForwardAuth, deploy-api and the frontend don't change. **Sign-up stays invite-only**: a first login with GitHub or Google only creates an account together with a valid invite code; it never creates one on a plain click. The login page gets "Continue with GitHub" and "Continue with Google" buttons | How exactly (flow for the invite code, linking to an existing account, 2FA together with a provider login) is decided before it's scheduled |
