# deployer

The `DeployerService` implementation (contract: `proto/mycloud/deployer/v1/deployer.proto`), run by
`cmd/deployer`. It is the only MyCloud service with rights in the cluster, so it trusts no caller: every request is
validated again, even though deploy-api already did.

| Method | Validates | Then |
|---|---|---|
| `Apply` | `app` (user and app names), `spec_json` (`deployspec.Parse`), spec name = `app.app`, `revision`, `secrets` (only names the spec lists, non-empty, ≤ 4 KiB) | stores the secret values in Vault (below), then server-side applies `base-[<env>-]<user>-<app>` and `app-[<env>-]<user>-<app>`; answers namespace, URL, revision |
| `Delete` | `app` | deletes the app Application, then base (a missing one is fine), then the Vault entry |
| `WatchStatus` | `app` | `Unimplemented` until PR 5 |

A bad request gets `InvalidArgument` with a `google.rpc.BadRequest` detail listing every field violation
(`app.user`, `spec_json.services[0].port`, `secrets.STRIPE_KEY`, …), so deploy-api can answer `422` with
the same list. Messages name a secret, never its value.

## The two Applications

`apps.go` builds them exactly like the hand-written demo tenant in `deploy/argocd/tenants.yaml`:

| | base | app |
|---|---|---|
| name | `base-[<env>-]<user>-<app>` | `app-[<env>-]<user>-<app>` |
| project | `tenant-system` | `tenants` |
| chart | `deploy/charts/tenant-base`, release `base` | `deploy/charts/tenant-app`, release `app` |
| values | `deployspec.Release.Base` inline (`valuesObject`) | `deployspec.Release.App` inline |
| sync | automated, prune, selfHeal | the same, plus retry 10× (15 s → 5 m) while base creates the namespace |

Both: repo `TENANT_REPO_URL` at `TENANT_CHART_REVISION`, destination this cluster and `t-[<env>-]<user>-<app>`,
finalizer `resources-finalizer.argocd.argoproj.io` (deleting the Application deletes what it created), labels
`mycloud.dev/managed-by: deployer` plus `tenant-user`, `tenant-app`, `tenant-env`, annotation `mycloud.dev/revision`.

The values go inline, so the repo holds no file per tenant and nothing is committed on a deploy.

## Secrets (M7 PR 4b)

```mermaid
sequenceDiagram
  participant D as deploy-api
  participant P as deployer
  participant V as Vault
  participant K as API server
  participant E as ESO (store vault-tenants)
  D->>P: Apply(spec lists GREETING, secrets {GREETING: …})
  P->>V: login (ServiceAccount, role deployer-dev)
  P->>V: metadata tenants/dev/<user>/<app>: stored names, version
  P->>V: write (create or merge) → version n, record names
  P->>K: Applications with secrets [GREETING], secretsVersion n
  K-->>E: ExternalSecret "secrets" (annotation version n changed)
  E->>V: read tenants/dev/<user>/<app>
  E->>K: Secret "secrets" in t-dev-<user>-<app>
```

- One Vault entry per app: `secret/tenants/<dev|qa|prod>/<user>/<app>`, one field per name
  (`deployspec.SecretPath`, the same as the chart's `tenant-app.secretPath`).
- Every name the spec lists needs a value, now or from an earlier deploy. The deployer can't read values, so it
  checks the names it recorded in the entry's metadata; a missing one is `InvalidArgument` on `secrets.<NAME>`.
- Values sent with a deploy are merged into the entry (`PATCH`): a redeploy without values keeps them, a redeploy
  with one value changes only that one.
- The chart gets the names and the entry's version (`secretsVersion`). A new version changes an annotation on the
  ExternalSecret, so ESO syncs at once, and on the pod template, so the pod restarts with the new values.
- Values never reach an Application, a log line or an error message.
- Without `VAULT_ADDR`, or outside a pod, an app with secrets answers `FailedPrecondition`; apps without secrets
  never talk to Vault.

## Errors from Kubernetes

| Kubernetes | gRPC | deploy-api |
|---|---|---|
| 403 / 401 (RBAC, or the admission policy `deployer-applications`) | `PermissionDenied` | `502 deployer_error` |
| 404 (Application CRD missing) | `FailedPrecondition` | `502` |
| 409 | `Aborted` | `502` |
| 429, 5xx, network | `Unavailable` | retried by the client, then `503` |
| anything else (e.g. 422: the deployer built a bad object) | `Internal` | `502` |
| no Kubernetes access (run outside a pod) | `FailedPrecondition` | `502` |

Vault failures map the same way: `403` (policy or role) → `PermissionDenied`, `503` (sealed) and network errors →
`Unavailable`, `404` (no KV engine) → `FailedPrecondition`.

If applying base fails, app is not applied. If base was applied and app failed, the next deploy applies both
again (server-side apply is idempotent).

## Environments

`TENANT_ENV` is `""` (prod), `dev` or `qa`. It goes into the chart values (`environment`) and the names, so three
deployers sharing one cluster and one Argo CD can never write the same tenant. Naming rules:
`backend/internal/deployspec/README.md`.
