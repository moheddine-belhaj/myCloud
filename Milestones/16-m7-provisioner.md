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
| 4a | Apply and Delete for real: the two Applications, env prefixes, minimal RBAC, admission policy for the deployer |
| 4b | Secrets to Vault (write-only for the deployer), ExternalSecret in the tenant, pinned chart tags |
| 5a | Live status in the deployer: `WatchStatus` from Applications and tenant pods |
| 5b | Live status for users: SSE in deploy-api, phase history, metrics, alerts, Grafana row |
| 6 | Cleanup: `/api/whoami` moves to deploy-api, the old `api` app is removed |
| 7a | No more qa: remove the qa environment, promote dev → prod |
| 7b | deploy-api and deployer in prod |
| 7c | Demo tenant moves to the prod deployer, isolation test on a deployer-made tenant, M7 done |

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

## PR 3b: deploy-api ✅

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

## PR 4a: Apply and Delete for real ✅

```mermaid
sequenceDiagram
  participant D as deploy-api
  participant P as deployer (SA mycloud-dev/deployer)
  participant K as API server
  participant A as Argo CD
  D->>P: Apply(app, spec_json, revision)
  P->>P: Parse + Render(spec, user, env=dev, revision)
  P->>K: PATCH (server-side apply) base-dev-<user>-<app>
  K->>K: RBAC Role mycloud-deployer, policy deployer-applications
  P->>K: PATCH app-dev-<user>-<app>
  P-->>D: namespace t-dev-<user>-<app>, url https://<app>-<user>-dev.mohedine.dev
  A->>K: sync tenant-base (namespace, quota, policies), then tenant-app (retries until the namespace exists)
```

1. **Environments in the names**: charts `tenant-base` 0.2.0 and `tenant-app` 0.3.0 take `environment`
   (`""`, `dev`, `qa`): namespace `t-<env>-<user>-<app>`, host `<app>-<user>-<env>.mohedine.dev`. Prod (`""`) is
   unchanged, so the demo renders exactly as before. Go has the same rule (`deployspec.Namespace`, `Host`), a test
   keeps the enum equal in Go and both schemas, CI renders every example in prod and dev and refuses
   `environment=prod`. `specctl render -env`.
2. **`internal/kube`**: server-side apply and delete over HTTPS with the pod's token (re-read on every request),
   instead of client-go. Why: `backend/internal/kube/README.md`.
3. **Deployer `Apply`/`Delete`**: base, then app, with the same fields as the hand-written demo plus the label
   `mycloud.dev/managed-by: deployer`; delete in the reverse order; Kubernetes errors mapped to gRPC codes
   (`PermissionDenied`, `Unavailable`, …). Config `TENANT_ENV`, `ARGOCD_NAMESPACE`, `TENANT_REPO_URL`,
   `TENANT_CHART_REVISION`. A spec with secrets answers `Unimplemented` until 4b.
4. **`deploy/platform/deployer-access`**: Role (`create`, `patch`, `delete` on Applications in `argocd`), RoleBinding
   to the dev deployer, and the ValidatingAdmissionPolicy `deployer-applications`: the deployer may only write
   Applications of the tenant shape (right project per chart, this repo at `main` or a release tag, one source,
   values only inline, destination `t-` + its own name) and only change or delete those it labelled. Project
   `platform` may now deploy to `argocd`. The deployer's ServiceAccount gets a token (`automountToken: true`).
5. **deploy-api**: migration `00002_revision_url.sql`; the URL is what the deployer answered (only it knows the
   environment), no longer rebuilt from the spec. `501` now only means "secrets: after 4b".
6. **Tests**: the kube client against a fake API server (apply request, token rotation, errors); the deployer with
   a recording fake (both Applications field by field, dev and prod names, order, errors, delete); deploy-api end to
   end with the real deployer (`202` with the dev URL, both Applications written); the admission policy's 28 cases
   evaluated with cel-go against the deployer's real output (not in CI; in the cluster: dry runs in
   `Troubleshooting/deployer.md` §4).

Why an admission policy on top of RBAC: RBAC can only say "Applications in argocd". An Application in project
`platform` pointing at any folder would deploy anything anywhere, so a bug or a leaked token in the deployer
would be cluster-admin with one step. The policy keeps the deployer to what `apps.go` builds. Rules and reasons:
`deploy/platform/deployer-access/README.md`.

Done when: `POST /api/deployments` with the demo spec gives `202` and `https://demo-mohedine-dev.mohedine.dev`
serves the demo, the dry runs as the deployer are denied where they must be, and `DELETE` removes both
Applications and the namespace. Steps: [Troubleshooting/deployer.md](../Troubleshooting/deployer.md#4-m7-pr-4a-deploying-for-real).

## PR 4b: secrets and pinned charts ✅

```mermaid
flowchart LR
  D[deploy-api] -->|Apply + secret values| P[deployer<br/>SA mycloud-dev/deployer]
  P -->|role deployer-dev<br/>write, never read| V[(Vault<br/>secret/tenants/dev/user/app)]
  P -->|Applications: names + version<br/>chart at tenant-charts-vX.Y.Z| A[Argo CD]
  A --> ES[ExternalSecret secrets<br/>t-dev-user-app]
  ES -->|store vault-tenants<br/>role eso-tenants, read| V
  ES --> S[Secret secrets] --> W[pod web: env vars]
```

1. **Vault, write-only for the deployer**: policy `deployer-dev` (`create`, `update`, `patch` on
   `secret/data/tenants/dev/*`, metadata only otherwise) and Kubernetes auth role `deployer-dev` for the deployer's
   ServiceAccount. It can store and delete a tenant's secrets but never read one. Ansible
   (`infra/ansible/roles/vault_config`) now writes every role from one list, `vault_config_k8s_roles`, with the
   k3s API audience; the old default `vault` for the `eso` role was wrong and would have broken ESO on the next run.
2. **`internal/vault`**: login with the ServiceAccount token, metadata, write/merge, record names, destroy. Why no
   SDK and why no reads: `backend/internal/vault/README.md`.
3. **Deployer**: one entry per app at `tenants/<env>/<user>/<app>`. Values sent with a deploy are merged in; names
   the spec lists but that were never stored are `422 secrets.<NAME>`; the chart gets the names and the entry's
   version. Delete destroys the entry. Vault errors map to gRPC codes like Kubernetes ones. `VAULT_ADDR`,
   `VAULT_ROLE`; `system:auth-delegator` for the deployer so Vault can check its token.
4. **Charts**: `tenant-app` 0.4.0 has `secrets` (names, same rules as env) and `secretsVersion`; an ExternalSecret
   `secrets` (sync wave −1) and one env var per name. A new version re-syncs ESO and restarts the pod.
   `tenant-base` 0.3.0 labels everything with `mycloud.dev/tenant-env` (`prod`, `dev`, `qa`).
5. **Tenant isolation for secrets**: a second ClusterSecretStore `vault-tenants` (role `eso-tenants`, read-only on
   `secret/tenants/*`, only for tenant namespaces), and the admission policy `tenant-external-secrets`: a tenant's
   ExternalSecret must use that store, no `dataFrom`, no `sourceRef`, and only the key built from its namespace's
   labels.
6. **Pinned charts**: `deploy/charts/TENANT_CHARTS_VERSION`; workflow `tenant-charts.yml` checks a chart change
   comes with a new version, tags `tenant-charts-v<version>` after the merge and writes the tag into the dev
   deployer's values. Running tenants no longer follow `main`.
7. **Leftovers from PR 3b/4a**: `tr -d '\n'` in the Vault commands, a "password authentication failed" row with the
   real checks, the Postman collection in `Troubleshooting/postman/`, the plan with PR 7.
8. **Tests**: the Vault client against a fake Vault (create, merge, names, destroy, re-login on 403 and before
   expiry, no value in errors); the deployer with a fake Vault (first deploy, missing value, redeploy keeps,
   merge, no Vault, error codes, delete); deploy-api end to end with a secret; chart schema and Go rules for secret
   names; the new admission policy's 11 cases with cel-go; CI refuses bad secret names.

Done when: the demo with `GREETING` as a secret shows it on its page, a redeploy without the value keeps it, a new
value restarts the pod with it, the deployer can't read it back from Vault, another tenant's path is refused, and
`DELETE` removes the Vault entry. Steps: [Troubleshooting/deployer.md](../Troubleshooting/deployer.md#5-m7-pr-4b-secrets-and-pinned-charts).

## PR 5a: live status in the deployer ✅

```mermaid
flowchart LR
  C[deploy-api / grpcurl] -->|WatchStatus app| P[deployer]
  P -->|list + watch<br/>labels user/app/env| A[(Applications<br/>argocd)]
  P -->|list + watch<br/>RoleBinding from tenant-base| W[(web pods<br/>t-dev-user-app)]
  P -->|phase + message, on change| C
```

1. **`internal/kube`**: `List` and `Watch` (newline-delimited JSON events, bookmarks, `410 Gone` → list again;
   watches on a client without the 15 s timeout).
2. **Deployer `WatchStatus`** (`status.go`): lists the two Applications and the web pods, sends the phase, then
   watches both; when a watch ends (every ~5 minutes) it lists again. Sends only changes; ends after 30 minutes.
3. **Phase rule** (`phase.go`): Argo CD's sync result, then the newest pod of the current revision: init
   container `build` → `BUILDING`, container `web` → `STARTING` / `RUNNING`, crashes and OOM → `FAILED` with the exit
   code, unschedulable → `PENDING`. The table is in `backend/internal/deployer/README.md`. Messages are safe to
   show; Argo CD's own messages stay in the log.
4. **Rights**: the Role on Applications gets `get`, `list`, `watch`. Pods: ClusterRole
   `mycloud-deployer-tenant-reader` (pods read only), bound per tenant namespace by `tenant-base` 0.4.0's
   RoleBinding `mycloud-deployer-read`, so the deployer never sees platform pods. `tenant-system` allows that
   RoleBinding (`tenants.yaml`, applied by hand before the merge). Tenants on older chart releases fall back to
   Argo CD's health. Chart release 1.1.0: the first release through the `tenant-charts` workflow.
5. **Tests**: list and watch against a fake API server; 20 phase cases; a stream following a deploy (pending →
   building → running, a watch timeout without a duplicate message, delete) and one without pod access that
   switches to pods once readable.

Why pods and not only Argo CD: the proto promises `BUILDING` and `STARTING`, and Argo CD only knows "Progressing"
for both. The build is the long part (clone, `npm ci`), so it's the one users wait on.

Done when grpcurl on `WatchStatus` shows pending → building → starting → running during a deploy, and deleted
after a delete. Steps: [Troubleshooting/deployer.md](../Troubleshooting/deployer.md#6-m7-pr-5a-live-status-watchstatus).

## PR 5b: live status for users ✅

```mermaid
flowchart LR
  B[browser<br/>EventSource] -->|GET …/events| A[deploy-api]
  A -->|history| DB[(revision_events)]
  A -->|WatchStatus| D[deployer]
  F[status follower<br/>one replica, advisory lock] -->|WatchStatus per app| D
  F -->|each change| DB
  A -->|phase in list and GET| B
```

1. **`GET /api/deployments/{name}/events`** (Server-Sent Events): the latest revision's recorded phases, then
   live ones from `WatchStatus`, each change once, `: ping` every 15 s, reconnecting to the deployer with backoff.
   `?until=final` closes after running/failed/deleted (curl, Postman). No write timeout on this route, no
   buffering headers.
2. **Status follower**: one replica (Postgres advisory lock on a dedicated connection) follows every live app
   with an applied revision and writes each phase change to `revision_events` (migration `00003`). The list and
   `GET` show `phase` and `phaseMessage`, also with nobody watching, and a later crash shows as `failed`.
3. **Metrics, alerts, dashboard**: open streams, phase changes, time to running, follower leader, followed apps;
   alerts `MyCloudDeployFailures`, `MyCloudDeployerUnreachable`, `MyCloudStatusFollowerDown`, and
   `MyCloudSlowRequests` leaves `/events` out; a "Deployments (M7)" row in the MyCloud dashboard.
4. **Postman**: "Events until running" follows the deploy in folder 4 and checks building → running, each change
   once; `GET` checks the recorded phase.
5. **Tests**: SSE format, order, dedupe and `until=final`; refusals (other user 404, bad query 400, no session
   401); heartbeat over a real connection; the follower recording, showing phases in list and `GET`, holding and
   releasing the lock, metrics; end to end with the real deployer over gRPC streaming; rule tests for the three
   new alerts and the excluded route (promtool).

Done when `curl -sN …/events?until=final` shows a deploy from pending to running as it happens, the list shows
`running` afterwards without anyone watching, and the dashboard row fills. Steps:
[Troubleshooting/deploy-api.md](../Troubleshooting/deploy-api.md#3b-live-status-m7-pr-5b).

## PR 6: cleanup, the old api is gone ✅

The first hello-world service `api` (M0–M4: `/version` and `/api/whoami`) has no job left: auth, deploy-api and the
deployer cover every route. Removed:

| What | Where |
|---|---|
| Code | `backend/cmd/api` |
| Manifests (Deployment, Service, both Ingresses, ServiceMonitor, NetworkPolicy, dev/qa/prod overlays) | `deploy/apps/api` → the ApplicationSet `mycloud` deletes `api-dev`, `api-qa`, `api-prod` and their objects |
| CI image | `backend.yml` matrix: `auth`, `deployer`, `deploy-api`; the Dockerfile's default `SERVICE` is `auth` |
| Database access | `api` no longer in the db NetworkPolicy |
| Logs and dashboard | Alloy turns `level` into a label for `auth`, `deploy-api`, `deployer` (was `auth`, `api`); the log panels follow |

`/api/whoami` (shows the identity ForwardAuth attached) moves to deploy-api as **`/api/deployments/_whoami`**,
under deploy-api's existing route, so no new Ingress path is needed. The docs that used it (`auth_service.md`,
`rate_limiting.md`) now use it or `/api/auth/version`.

Left on purpose: the CNPG bootstrap database `app` and its Secret `db-app` (CNPG creates them with the cluster;
nothing uses them now), and the image `mycloud-api` in GHCR (delete it there by hand if you like). Without the
`api` Ingress `/` on `cloud[-dev].mohedine.dev`, the bare host answers Traefik's `404` until a frontend takes it.

Done when `api-*` Applications and every `api` object are gone in all environments, all other apps stay Synced and
Healthy, and `/api/deployments/_whoami` answers through Traefik. Steps:
[Troubleshooting/deploy-api.md](../Troubleshooting/deploy-api.md#5-m7-pr-6-the-old-api-is-gone).

## PR 7a: no more qa ✅

Two environments are enough for one person on two small nodes: **dev** gets every push, **prod** gets what was
tested in dev, after an approval. qa cost a third of the platform's CPU and memory (auth, Redis, Postgres and
soon deploy-api and the deployer, all a third time) and every M7 change had an "and in qa too" step.

| Removed | Where |
|---|---|
| qa folders | `deploy/services/auth/qa`, `deploy/data/redis/qa`, `deploy/apps/{baseline,postgres,ghcr-pull}/overlays/qa`; the ApplicationSets then delete `*-qa` |
| `qa` as a tenant environment | `deployspec.Environments`, both tenant chart schemas (release 1.2.0: tenant-base 0.5.0, tenant-app 0.5.0), `specctl -env` |
| qa in policies | admission policy `deployer-applications` (`mycloud-(dev|prod)`), ClusterSecretStore `vault` (`^mycloud-(dev|prod)$`) |
| qa in promote | `promote.yml`: no input, always dev → prod with the `prod` environment's approval; also copies the deployer's `TENANT_CHART_REVISION` once prod has a deployer (PR 7b) |
| qa in docs | READMEs, troubleshooting, roadmap (milestones before M7 stay as written: they are history) |

`qa` stays a reserved user name, so no account can ever be called that.

By hand after the merge (`Troubleshooting/qa-removal.md`): delete the namespace `mycloud-qa`, the Vault entries
under `secret/mycloud/qa`, the Cloudflare hostname, Access application and WAF host, and the GitHub environment
`qa`; then promote once.

Done when no `*-qa` app or object is left, `cloud-qa.mohedine.dev` no longer resolves, `vault kv list
secret/mycloud/qa` is empty, and a promote run brings dev's versions to prod.

## PR 7b: deploy-api and the deployer in prod ✅

| What | Where |
|---|---|
| deploy-api in prod (`cloud.mohedine.dev/api/deployments`) | `deploy/services/deploy-api/prod/values.yaml` |
| deployer in prod (`TENANT_ENV: ""`: tenants `t-<user>-<app>`, `<app>-<user>.mohedine.dev`; Vault role `deployer-prod`) | `deploy/services/deployer/prod/values.yaml` |
| The `deploy` role and database in every environment | `deploy/apps/postgres/base/{databaserole,database}-deploy.yaml` (moved from the dev overlay); prod's password from `secret/mycloud/prod/deploy-db` (`overlays/prod/external-secret-deploy.yaml`) |
| Rights | RoleBinding `mycloud-deployer-prod` in `argocd`, and the prod deployer in the `system:auth-delegator` binding (`deploy/platform/deployer-access/rbac.yaml`). The admission policy already matched `mycloud-(dev|prod)`; tenant-base already binds `mycloud-prod/deployer` to read pods |
| Vault | policy `deployer-prod.hcl` (write `secret/tenants/prod/*`, read nothing) and role `deployer-prod` in `infra/ansible/roles/vault_config` |
| Versions | both start at `sha-REPLACEME`; `promote.yml` copies dev's image tags and the deployer's `TENANT_CHART_REVISION` (from PR 7a) |

The hand-written demo in `tenants.yaml` keeps `t-mohedine-demo` until PR 7c; the prod deployer can't take it
over (the admission policy refuses Applications it didn't create), so a prod deploy named `demo` answers `502`
until then.

By hand: before the merge the Vault entry `secret/mycloud/prod/deploy-db` and the playbook (role
`deployer-prod`); after the merge one promote. Steps: [Troubleshooting/deployer.md](../Troubleshooting/deployer.md#7-m7-pr-7b-deploy-api-and-the-deployer-in-prod).

Done when deploy-api and the deployer run in prod with dev's versions, a prod deploy (`hello`) reaches
`https://hello-mohedine.mohedine.dev` through the live events, the prod deployer can write but not read
`secret/tenants/prod/*` and nothing of dev, and deleting it removes everything.

## PR 7c: the demo moves to the prod deployer ✅

| What | Where |
|---|---|
| The demo's two Applications leave the repo; `tenants.yaml` keeps only the projects `tenant-system` and `tenants` | `deploy/argocd/tenants.yaml` |
| The demo is deployed through the prod deploy-api from `demo.json`, at the same address `https://demo-mohedine.mohedine.dev` | `backend/internal/deployspec/testdata/valid/demo.json` |
| CI no longer compares `demo.json` with the hand-written Application (gone); `TestRenderDemo` still pins its values | `.github/workflows/backend.yml` |
| The isolation test also checks that the demo was made by the deployer (33 checks) | `scripts/tenant-isolation-test.sh` |

The deployer names its Applications exactly like the M6 demo (`base-mohedine-demo`, `app-mohedine-demo`), but the
admission policy won't let it take over ones it didn't create. So the hand-written pair is deleted first, then the
spec is deployed: a few minutes of downtime, and the demo's database starts empty. Taking them over in place
(adding the label by hand) was possible, but would have left the hand-written fields (`revision: "2"`,
`targetRevision: main`) mixed with the deployer's.

By hand, after the merge: delete the two Applications, deploy `demo.json`, run the isolation test. Steps:
[Troubleshooting/deployer.md](../Troubleshooting/deployer.md#8-m7-pr-7c-the-demo-moves-to-the-prod-deployer).

Done when the demo answers at its old address from Applications labelled `mycloud.dev/managed-by: deployer`, and
`scripts/tenant-isolation-test.sh` ends with `33 checks, 0 failed`.

## Outcome

One `curl` with a spec deploys a tenant app: deploy-api checks and stores it, the deployer turns it into two Argo CD
Applications over gRPC, secrets go to Vault without the platform ever reading them back, and the user follows
pending → building → running live over SSE. Nothing about a tenant is written by hand any more, the deployer can't
touch anything but tenant Applications, and the isolation test passes against a tenant it made. Two environments
remain (dev, prod), and one promote moves images and the tenant chart release from dev to prod.

Setup and checks: [Troubleshooting/deployer.md](../Troubleshooting/deployer.md),
[Troubleshooting/deploy-api.md](../Troubleshooting/deploy-api.md).
