# deployapi

deploy-api (M7 PR 3b): the public REST API for deployments. It validates specs (`internal/deployspec`), enforces
per-user limits, keeps apps, revisions and an audit log in its own database (`deploy`), and asks the deployer to
apply or delete over gRPC. It has no rights in the cluster: only the deployer does.

```mermaid
sequenceDiagram
  participant C as curl / canvas (M9)
  participant T as Traefik + ForwardAuth
  participant D as deploy-api
  participant DB as Postgres "deploy"
  participant P as deployer (gRPC)
  C->>T: POST /api/deployments {spec, secrets}
  T->>D: + X-User-Id, X-User-Role, X-User-Name
  D->>D: deployspec.Parse, secret names
  D->>DB: tx: lock owner, app limit, app + revision N (status pending)
  D->>P: Apply(app, spec_json, revision N, secrets) · 10s, retry on Unavailable
  P-->>D: OK / InvalidArgument / Unimplemented / Unavailable
  D->>DB: revision N status + audit event
  D-->>C: 202 / 422 / 501 / 503
```

## Routes

All under `/api/deployments`, all behind ForwardAuth (`identity.Require`), and the caller needs a username
(`X-User-Name`, M7 PR 3a). A user only ever sees and changes their own apps.

| Route | Answer |
|---|---|
| `GET /api/deployments` | `200 {"apps":[{app, owner, revision, status, statusMessage, url, phase, phaseMessage, createdAt, updatedAt}]}` |
| `POST /api/deployments` | body `{"spec": <spec v1>, "secrets": {"NAME": "value"}}` → `202` with the deployment (`revision` counts up per app) |
| `GET /api/deployments/{name}` | `200` the app with its latest `spec`, its last 20 `revisions` and its current `phase` |
| `GET /api/deployments/{name}/events` | `200 text/event-stream`: the latest revision's phases (below). `?until=final` closes after `running`, `failed` or `deleted` |
| `DELETE /api/deployments/{name}` | `202 {"app", "status":"deleting"}` once the deployer accepted it |
| `GET /api/deployments/_schema` | the spec's JSON Schema (`application/schema+json`) |
| `GET /api/deployments/_version` | `{"service":"deploy-api","version":…}` |
| `GET /api/deployments/_whoami` | the identity ForwardAuth attached (`userId`, `role`, `name`): shows that strip-identity and forwardauth work. Was `/api/whoami` in the old `api` service (removed in M7 PR 6) |

`_schema` and `_version` start with `_`, which no app name can, so they never hide an app.

`status` says whether the deployer accepted a revision (`applied`); `phase` says what the app is doing now
(`pending`, `building`, `starting`, `running`, `failed`, `deleted`, with a short `phaseMessage`), as the status
follower last recorded it.

## Live status (M7 PR 5b)

```mermaid
sequenceDiagram
  participant B as browser (EventSource)
  participant A as deploy-api
  participant D as deployer
  participant DB as Postgres
  B->>A: GET /api/deployments/demo/events
  A->>DB: phases recorded for the latest revision
  A-->>B: event: phase (history)
  A->>D: WatchStatus(mohedine/demo)
  D-->>A: building … running
  A-->>B: event: phase (each change once), ": ping" every 15 s
  Note over A,D: stream ended (30 min, deployer restart) → reconnect with backoff
```

Each event is `event: phase` with `data: {"phase","message","revision","time"}`. The handler lifts the server's
30 s write timeout for this route only, and sends `Cache-Control: no-cache, no-transform` and
`X-Accel-Buffering: no` so nothing on the way buffers it. Traefik passes SSE through as is; Cloudflare doesn't
buffer `text/event-stream`, and the heartbeat keeps it under Cloudflare's 100 s idle limit. The browser's
`EventSource` reconnects by itself when a stream ends.

**Status follower** (`follower.go`): one goroutine per live app with an applied revision, each on a
`WatchStatus` stream, writes every phase change to `revision_events`. So the list and `GET` show the real phase
even when nobody watches, and a later crash shows up as `failed`. Only one replica follows: the one holding the
Postgres advisory lock `7351001` on a dedicated connection; the others try again every 30 s and take over when it
goes away (the lock dies with its connection). It looks for new, redeployed and deleted apps every 15 s.

Metrics: `mycloud_deploy_api_status_streams` (open browser streams), `mycloud_deploy_api_phase_changes_total{phase}`,
`mycloud_deploy_api_time_to_running_seconds` (deploy → first `running`), `mycloud_deploy_api_status_follower_leader`
(1 on the leading replica), `mycloud_deploy_api_followed_apps`. Alerts: `MyCloudDeployFailures`,
`MyCloudDeployerUnreachable`, `MyCloudStatusFollowerDown` (`deploy/platform/monitoring/rules`).

## Errors

Every error body is `{"error": "<key>", "message": "<sentence>", "fields": [{path, message}]}`; `fields` only for
spec problems, with paths into the request body (`spec.services[0].port`, `secrets.STRIPE_KEY`), whether the
problem was found here or by the deployer.

| Status | `error` | When |
|---|---|---|
| 400 | `invalid_json` | not one JSON object, or unknown fields |
| 401 | `unauthenticated` | no identity (never happens behind ForwardAuth) |
| 403 | `cross_origin` | a browser's cross-site write |
| 404 | `not_found` | no such app **of yours** |
| 409 | `username_required` | the account has no username (admin: `set-username`) |
| 409 | `app_limit` | `MAX_APPS_PER_USER` live apps already; redeploying one of them is fine |
| 413 / 415 | `body_too_large` / `unsupported_media_type` | over 128 KiB / not `application/json` |
| 422 | `invalid_spec` | the spec or the secrets break a rule (`fields`) |
| 501 | `not_implemented` | the deployer doesn't offer this yet (no route uses it since M7 PR 4b) |
| 502 | `deployer_error` | the deployer refused for another reason (logged): e.g. `PermissionDenied` from RBAC or the admission policy, `FailedPrecondition` when it has no Kubernetes access |
| 503 | `deployer_unavailable` | the deployer didn't answer in 10 s after retries |

## Data

| Table | Holds |
|---|---|
| `apps` | owner id and username, app name, `deleted_at` (a deleted app keeps its history; the name is free again) |
| `revisions` | every deploy: number, full spec with defaults filled in, who, when, `status` (`pending`, `applied`, `rejected`, `failed`), the deployer's message and `url` (migration `00002`) |
| `audit_events` | every deploy and delete with its outcome; also logged as `"msg":"audit"` (Loki) |
| `revision_events` | every phase change of a revision, written by the status follower (migration `00003`); the newest row is the current phase |

Rules worth knowing:

- **The URL comes from the deployer** and is stored on the revision: only the deployer knows its environment
  (`<app>-<user>-dev.mohedine.dev` in dev, `<app>-<user>.mohedine.dev` in prod), so deploy-api never builds it.
- **Secret values are never stored or logged**: they go to the deployer only, which writes them to Vault (PR 4b).
  The spec stores the secret **names**.
- **The app limit can't be raced**: the check and the insert run in one transaction under a per-owner advisory
  lock, using only that transaction's connection (a second one could deadlock when all pooled connections wait for
  the lock).
- **A new app whose first deploy isn't applied is removed again** (the attempt stays in `audit_events`). It never
  reached the cluster, so it shouldn't hold one of the user's slots. An existing app keeps a failed redeploy in its
  history, and its previous applied revision keeps running.
- The deployer validates every request again; deploy-api's own check is there to answer fast and with paths.

## gRPC client (`client.go`)

`DialDeployer` connects lazily (deploy-api starts even if the deployer is down), retries `Unavailable` up to 3
times with backoff (Apply and Delete are safe to repeat), bounds each call to 10 s, and counts every call in
`mycloud_deploy_api_deployer_calls_total{method, code}`. Plain HTTP/2 inside the cluster; the deployer's
NetworkPolicy lets only deploy-api's pods in; mTLS comes in M10.
