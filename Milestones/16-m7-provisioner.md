# 16 · M7: Provisioner (microservices + gRPC)

Goal: one API call deploys a tenant app, with no hand-edited YAML. The two Argo CD Applications written by hand in
M6 (`base-<user>-<app>`, `app-<user>-<app>`) are created by a `deployer` service, behind a public `deploy-api`,
with live status. Design and reasons: [docs/roadmap.md](../docs/roadmap.md).

```mermaid
sequenceDiagram
  participant U as curl (canvas in M9)
  participant D as deploy-api
  participant P as deployer
  participant A as Argo CD
  U->>D: POST /api/deployments (spec v1)
  D->>D: deployspec.Parse, limits, store
  D->>P: gRPC Apply
  P->>P: deployspec.Parse + Render again
  P->>A: base-<user>-<app>, app-<user>-<app>
  U->>D: GET /api/deployments/{id}/events (SSE)
  D->>P: gRPC WatchStatus (stream)
  A-->>P: building → starting → running
  P-->>D: events
  D-->>U: SSE
```

| PR | What |
|---|---|
| 1 | Deployment spec v1: Go types, strict parsing, defaults, validation, mapping onto the tenant charts, JSON Schema, `specctl` |
| 2 | `proto/` with buf, `deployer` gRPC skeleton (health, metrics, `Unimplemented`), NetworkPolicy, no rights yet |
| 3a | Usernames in auth: `users.username`, registration and CLI, `X-User-Name` through ForwardAuth |
| 3b | `deploy-api`: REST, own database, per-user limits, audit log, gRPC client |
| 4 | Apply and Delete for real: Applications, env prefixes, pinned chart tags, secrets to Vault, minimal RBAC |
| 5 | Live status: `WatchStatus` → SSE, metrics, alerts, Grafana row |
| 6 | Cleanup: `/api/whoami` moves to deploy-api, the old `api` app is removed |

## PR 1: deployment spec v1 ✅

```mermaid
flowchart LR
  J[spec JSON] --> P[Parse] --> R[Render] --> V[tenant-base + tenant-app values]
  P -. same rules .- CS[charts' values.schema.json]
  P -. same rules .- SS[spec.schema.json]
```

1. **Package `backend/internal/deployspec`**: a spec is one app (one Node.js block, optionally one Postgres block
   and the wire). `Parse` decodes strictly (unknown fields, trailing data and > 64 KiB are refused), fills
   defaults and validates; `Render(spec, user, revision)` validates again and returns the values of both charts.
   The user comes from the session, never from the spec. Errors list every problem with its path.
2. **The rules are the charts' rules**: same name patterns, reserved users and apps, repo hosts, npm script names,
   ports, env names. A test reads both charts' `values.schema.json` and fails when Go and the charts drift apart,
   so deploy-api will never accept a spec Argo CD would refuse. Rules between fields (wire direction, unique ids,
   a name in both `env` and `secrets`) are checked in Go only.
3. **`spec.schema.json`**, embedded: the same contract for editors, the canvas and LLM structured output (M11).
4. **Secrets are names only**: the spec lists `STRIPE_KEY`, never its value; values go to Vault in PR 4.
5. **`backend/tools/specctl`**: `validate`, `render`, `schema`, for trying specs by hand and for CI.
6. **CI**: every valid example renders through both charts (Helm runs their schemas) and passes kubeconform;
   `demo.json` must give **exactly** the manifests of the hand-written `app-mohedine-demo`; the valid examples
   pass `spec.schema.json`.

Done when: `go test ./internal/deployspec/ ./tools/...` passes, and the CI step "Render the deployment spec
examples through the tenant charts" prints `demo.json renders the same manifests as app-mohedine-demo`.

Details, field table and mapping: [backend/internal/deployspec/README.md](../backend/internal/deployspec/README.md).

## PR 2: proto and deployer skeleton ✅

```mermaid
flowchart LR
  P[proto/…/deployer.proto] -->|buf generate| G[backend/gen/…/deployerv1]
  G --> S[cmd/deployer<br/>gRPC :9000]
  G -.-> C[deploy-api, PR 3]
  C -. NetworkPolicy: only deploy-api .-> S
  K[kubelet] -->|grpc probe| S
  PR[Prometheus] -->|:9090| S
```

1. **Contract** `proto/mycloud/deployer/v1/deployer.proto`: `DeployerService` with `Apply`, `Delete` and the
   server stream `WatchStatus`; the spec travels as JSON (`spec_json`), secrets as a map that is never stored or
   logged. `buf.yaml` (lint STANDARD, breaking FILE), `buf.gen.yaml` → `backend/gen`, committed.
2. **`backend/internal/grpcserver`**: the server every gRPC service uses: panic recovery, metrics
   (`mycloud_grpc_server_handled_total`, `…_handling_seconds`), one log line per call without bodies, 256 KiB
   requests, keepalive, graceful stop with health `NOT_SERVING` first.
3. **`backend/internal/deployer`**: the service; every method validates its request in full
   (`InvalidArgument` + `BadRequest` field violations) and then answers `Unimplemented` until PR 4/5.
4. **`backend/cmd/deployer`**: gRPC on `:9000`, health service, reflection only with `GRPC_REFLECTION=true`
   (dev), metrics on `:9090`.
5. **Chart `service` 0.3.0**: an opt-in `grpc` block (gRPC port and probes, NetworkPolicy from named client
   pods only, Ingress refused) and an optional own ServiceAccount without a token. Auth renders unchanged.
6. **`deploy/services/deployer`**: dev only; `clients: [deploy-api]`; `promote.yml` skips services without a
   folder for the target environment.
7. **CI**: job `proto` (buf lint, buf breaking against `main`, generated code up to date); `deployer` in the
   build matrix; workflow also runs on `proto/**` changes.

Done when: `deployer-dev` is Healthy; grpcurl from a pod labelled `deploy-api` lists the service, gets
`SERVING`, `InvalidArgument` for a bad request and `Unimplemented` for a valid one; the same pod without the
label times out; `mycloud_grpc_server_handled_total` shows the calls. Steps:
[Troubleshooting/deployer.md](../Troubleshooting/deployer.md).

Fixes after the merge: `git apply` run from `backend/` had skipped every path outside it (apply patches from the
repo root); `buf.gen.yaml` lost `clean: true`, which deleted `backend/gen/README.md`; the reflection test reads the
status from `Recv` (a refused stream makes `Send` return `io.EOF`).

## PR 3a: usernames in auth ✅

Tenant names need an owner name (`t-<user>-<app>`, `<app>-<user>.mohedine.dev`), but accounts only had an email
and a UUID. The username belongs to identity, so auth owns it and hands it on like the user id.

```mermaid
sequenceDiagram
  participant B as Browser
  participant T as Traefik
  participant A as auth :8081/verify
  participant S as service (api, deploy-api)
  B->>T: request + session cookie (+ a forged X-User-Name)
  T->>T: strip-identity drops client X-User-*
  T->>A: GET /verify
  A-->>T: 200 X-User-Id, X-User-Role, X-User-Name
  T->>S: request + the three headers from auth
  S->>S: identity.FromRequest → Identity{UserID, Role, Name}
```

1. **Migration `00004_usernames.sql`**: `users.username`, optional (accounts from before M7), format
   `^[a-z][a-z0-9]{2,19}$`, unique. Reserved names (`admin`, `dev`, `prod`, …) are refused in Go.
2. **One rule**: `NormalizeUsername` lowercases and calls `deployspec.CheckUser`, the tenant owner rule, so every
   username is a valid tenant owner and no second copy of the rule exists.
3. **Registration** takes `username` (`400 invalid_username`, `409 username_taken`; the invite stays usable);
   `create-admin` needs `--username`; new CLI command `set-username` fills in a missing username and never changes
   one (the user's tenants are named after it). `/me` and `whoami` show it.
4. **ForwardAuth**: `/verify` adds `X-User-Name`; the `forwardauth` middleware copies it, `strip-identity` deletes
   a client-sent one; `identity.FromRequest` rejects a malformed name. Also sets `trustForwardHeader: false` and
   `maxResponseBodySize: 4096` (Traefik warnings; reasons in `deploy/charts/service/README.md`). Chart `service` 0.3.1.

Done when: existing accounts have a username (`set-username`), `whoami` shows `"name"`, a forged `X-User-Name`
is ignored, and the Traefik warnings about ForwardAuth are gone. Steps:
[Troubleshooting/auth_service.md](../Troubleshooting/auth_service.md#m7-pr-3a-usernames).

## PR 3b: deploy-api

```mermaid
flowchart LR
  C[curl / canvas] -->|/api/deployments| T[Traefik<br/>ratelimit · strip-identity · forwardauth]
  T --> D[deploy-api]
  D -->|own database| DB[(deploy:<br/>apps · revisions · audit_events)]
  D ==>|gRPC Apply / Delete| P[deployer]
```

1. **`backend/internal/deployapi`**: `POST/GET/DELETE /api/deployments`, `_schema`, `_version`. A deploy validates
   the spec (`deployspec.Parse`) and the secret names, then in one transaction under a per-owner lock checks the app
   limit (`MAX_APPS_PER_USER`, 2) and stores the next revision, then calls the deployer (10 s, retries on
   `Unavailable`) and records its answer. Users only see their own apps; secret values are never stored.
2. **Its own database** `deploy` (goose migration + sqlc): `apps`, `revisions` (full spec, status, deployer
   message), `audit_events` (also logged). A new app whose first deploy fails is removed again so it holds no slot.
3. **Errors** with stable keys and field paths in the request body, the same for deploy-api's and the deployer's
   checks: `422 invalid_spec`, `409 app_limit`/`username_required`, `501 not_implemented` (until PR 4),
   `503 deployer_unavailable`.
4. **`cmd/deploy-api`**, image `mycloud-deploy-api`, values in `deploy/services/deploy-api` (dev only); role,
   database and ExternalSecret `deploy-db` in the dev postgres overlay; the db NetworkPolicy lets deploy-api in.
5. **Tests**: the API against a real Postgres with a fake deployer (limit under concurrency, every deployer
   outcome, ownership, delete and reuse of a name), and end to end against the **real** deployer over in-memory
   gRPC (`501`).

Found while testing: writing the audit event for a refused deploy used a second database connection while holding
the owner lock; with 6 parallel requests and a pool of 5 that deadlocked. The audit write now happens after the
transaction.

Done when: `POST /api/deployments` with the demo spec through Traefik answers `501 not_implemented` (the chain up
to the deployer works), a bad spec gives `422` with field paths, the audit table has the attempts and
`mycloud_deploy_api_deployer_calls_total` counts them. Steps: [Troubleshooting/deploy-api.md](../Troubleshooting/deploy-api.md).
