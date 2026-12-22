# Deployer (M7)

gRPC service in `mycloud-dev` (dev only for now). Design: `docs/roadmap.md`; contract: `proto/README.md`;
values: `deploy/services/deployer/`.

## 1. After the merge

CI builds `ghcr.io/moheddine-belhaj/mycloud-deployer`, writes its tag into `deploy/services/deployer/dev/values.yaml`
and the ApplicationSet creates `deployer-dev` (nothing to apply by hand). Until that commit lands, the pod shows
`ImagePullBackOff` on `sha-REPLACEME`: wait for the `deploy(dev)` commit.

```bash
k -n argocd get application deployer-dev                 # Synced, Healthy
k -n mycloud-dev get pods -l app.kubernetes.io/name=deployer   # 1/1 Running (gRPC probes passing)
k -n mycloud-dev logs deploy/deployer                    # {"msg":"listening","grpc_addr":":9000",...,"reflection":true}
k -n mycloud-dev get svc deployer                        # 9000/TCP (grpc), 9090/TCP (metrics)
k -n mycloud-dev get networkpolicy deployer -o yaml      # from: app.kubernetes.io/name=deploy-api → grpc
```

## 2. Test with grpcurl

grpcurl is curl for gRPC. A throwaway pod **labelled as deploy-api** is allowed through the NetworkPolicy;
without the label it must be blocked. (If the image tag doesn't pull, use `fullstorydev/grpcurl:latest`.)

```bash
G='k -n mycloud-dev run grpcurl --rm -i --restart=Never --image=fullstorydev/grpcurl:v1.9.3'
L='--labels=app.kubernetes.io/name=deploy-api'
```

| Test | Command | Expect |
|---|---|---|
| List the API (reflection, dev) | `$G $L -- -plaintext deployer:9000 list` | `grpc.health.v1.Health`, `grpc.reflection.v1.ServerReflection`, `mycloud.deployer.v1.DeployerService` |
| Describe it | `$G $L -- -plaintext deployer:9000 describe mycloud.deployer.v1.DeployerService` | the three RPCs |
| Health | `$G $L -- -plaintext deployer:9000 grpc.health.v1.Health/Check` | `"status": "SERVING"` |
| Bad request | `$G $L -- -plaintext -d '{"app":{"user":"dev","app":"demo"},"specJson":"e30=","revision":"1"}' deployer:9000 mycloud.deployer.v1.DeployerService/Apply` | `Code: InvalidArgument`, violations on `app.user`, `spec_json.version`, `spec_json.name`, `spec_json.services` (`e30=` is base64 of `{}`) |
| Valid request | same with `"user":"mohedine"` and `"specJson"` = `base64 -w0 backend/internal/deployspec/testdata/valid/demo.json` | before PR 4a: `Code: Unimplemented`. From PR 4a it **really deploys** `t-dev-mohedine-demo` (answer: `namespace`, `url`, `revision`); remove it with `…/Delete -d '{"app":{"user":"mohedine","app":"demo"}}'` |
| **Blocked without the label** | `$G -- -plaintext -max-time 5 deployer:9000 list` | `context deadline exceeded` (the NetworkPolicy drops it) |
| Metrics | `k -n mycloud-dev port-forward deploy/deployer 9090` then `curl -s localhost:9090/metrics \| grep mycloud_grpc_server_handled_total` | one line per method and code you called |

Grafana → Explore → Prometheus: `sum by (method, code) (rate(mycloud_grpc_server_handled_total[5m]))`.

## 3. Problems

| Symptom | Cause | Fix |
|---|---|---|
| `ImagePullBackOff` on `sha-REPLACEME` | First deploy, CI hasn't written the tag yet | Wait for the `deploy(dev)` commit; check the `build` job (matrix `deployer`) |
| `ImagePullBackOff` with a real tag | `ghcr-pull` Secret missing in `mycloud-dev`, or the package isn't linked to the repo | `k -n mycloud-dev get externalsecret,secret ghcr-pull`; GitHub → Packages → `mycloud-deployer` → repo access |
| Pod not Ready, events `Readiness probe failed: … service unhealthy` or `connection refused` | Server not listening on 9000, or crashed | `k -n mycloud-dev logs deploy/deployer --previous` |
| grpcurl `Failed to list services: server does not support the reflection API` | `GRPC_REFLECTION` is false (any env but dev) | Use `-import-path proto -proto mycloud/deployer/v1/deployer.proto` from a machine with the repo, or test in dev |
| grpcurl `context deadline exceeded` **with** the label | Pod in another namespace, or wrong label | Same namespace `mycloud-dev`, label exactly `app.kubernetes.io/name=deploy-api` |
| CI job `proto`: "backend/gen is out of date" | The `.proto` changed without `buf generate`, or other plugin versions | `proto/README.md` → Changing a contract |
| CI job `test`: `missing go.sum entry` | `go mod tidy` not run after adding gRPC | `cd backend && go mod tidy`, commit `go.mod` and `go.sum` |

## 4. M7 PR 4a: deploying for real

Before merging: PR 3b is merged and works (`Troubleshooting/deploy-api.md`), so deploy-api can call the deployer.

### After the merge

```bash
k apply -f deploy/argocd/platform.yaml                 # platform may now deploy to argocd; adds app deployer-access
k -n argocd get application deployer-access            # Synced, Healthy
k get validatingadmissionpolicy,validatingadmissionpolicybinding deployer-applications
k -n argocd get role,rolebinding | grep deployer       # mycloud-deployer, mycloud-deployer-dev
k -n argocd get application deployer-dev               # Synced, Healthy, after CI wrote the new image tag
k -n mycloud-dev logs deploy/deployer | grep listening # "tenant_env":"dev","argocd_namespace":"argocd","chart_revision":"main"
```

### RBAC: exactly three verbs, one place

```bash
AS=--as=system:serviceaccount:mycloud-dev:deployer
k auth can-i patch  applications.argoproj.io -n argocd $AS   # yes
k auth can-i delete applications.argoproj.io -n argocd $AS   # yes
k auth can-i get    applications.argoproj.io -n argocd $AS   # no before PR 5a, yes after (WatchStatus)
k auth can-i create applications.argoproj.io -n mycloud-dev $AS   # no
k auth can-i get secrets -n argocd $AS                       # no
k auth can-i create deployments -n t-mohedine-demo $AS       # no: only Argo CD deploys into tenants
```

### Admission policy: dry runs as the deployer

`--dry-run=server` goes through admission but stores nothing; `$AS` sends it as the deployer. Start from an
Application shaped like the deployer's:

```bash
cat > /tmp/good.yaml <<'YAML'
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: app-dev-mohedine-probe
  namespace: argocd
  labels: { mycloud.dev/managed-by: deployer }
spec:
  project: tenants
  source:
    repoURL: https://github.com/moheddine-belhaj/myCloud.git
    targetRevision: main
    path: deploy/charts/tenant-app
    helm: { releaseName: app, valuesObject: { user: mohedine, app: probe } }
  destination: { server: https://kubernetes.default.svc, namespace: t-dev-mohedine-probe }
YAML
try() { sed "$1" /tmp/good.yaml | k apply --dry-run=server $AS -f - 2>&1 | tail -1; }
```

| Test | Command | Expect |
|---|---|---|
| The deployer's shape | `try ''` | `application… created (server dry run)` |
| Project platform | `try 's/project: tenants/project: platform/'` | `denied … base-* must be chart tenant-base in project tenant-system, app-* chart tenant-app …` |
| Another folder | `try 's#deploy/charts/tenant-app#deploy/platform/monitoring#'` | denied, same rule |
| A fork's pull request | `try 's#targetRevision: main#targetRevision: refs/pull/1/head#'` | `denied … source must be this repo at main or a tenant-charts-vX.Y.Z tag` |
| Another repo | `try 's#moheddine-belhaj/myCloud#evil/charts#'` | denied, same rule |
| Another tenant's namespace | `try 's/namespace: t-dev-mohedine-probe/namespace: t-dev-alice-probe/'` | `denied … destination must be this cluster, namespace t-dev-mohedine-probe` |
| kube-system | `try 's/namespace: t-dev-mohedine-probe/namespace: kube-system/'` | denied, same rule |
| No label | `try '/managed-by/d'` | `denied … must carry mycloud.dev/managed-by=deployer` |
| Take over a platform app | `k -n argocd label application tenant-policies mycloud.dev/managed-by=deployer --dry-run=server $AS` | denied |
| Delete a platform app | `k -n argocd delete application tenant-policies --dry-run=server $AS` | `denied … may only change or delete Applications it created` |
| You (admin) are not limited | `sed 's/project: tenants/project: platform/' /tmp/good.yaml \| k apply --dry-run=server -f -` | `created (server dry run)` |

### End to end: deploy, open, delete

Setup of `$H`, `$C`, `$J`, `$SPEC`: `Troubleshooting/deploy-api.md` §3.

```bash
curl -s -H "$H" -H "$C" -H "$J" -d "{\"spec\":$SPEC}" localhost:8000/api/deployments | jq
#   202: "status":"applied", "url":"https://demo-mohedine-dev.mohedine.dev", "revision":1
k -n argocd get applications -l mycloud.dev/managed-by=deployer   # base-dev-mohedine-demo, app-dev-mohedine-demo
k -n argocd get application app-dev-mohedine-demo -w              # app retries until base made the namespace, then Synced/Healthy
k -n t-dev-mohedine-demo get pods,cluster,ingress                 # web (build init container, then Running), db-1
curl -s https://demo-mohedine-dev.mohedine.dev                    # the demo page, now with dev in the host
curl -s -H "$H" -H "$C" localhost:8000/api/deployments | jq '.apps[] | {app, status, url}'
curl -s -X DELETE -H "$H" -H "$C" localhost:8000/api/deployments/demo     # 202 {"app":"demo","status":"deleting"}
k -n argocd get applications -l mycloud.dev/managed-by=deployer   # gone (after the finalizers ran)
k get ns t-dev-mohedine-demo                                      # NotFound after a minute
```

The hand-written prod demo (`t-mohedine-demo`) keeps running the whole time: different names, and the deployer
can't touch it.

### Problems

| Symptom | Cause | Fix |
|---|---|---|
| Deployer pod `CrashLoopBackOff`, log `kubernetes client (is the ServiceAccount token mounted?)` | `serviceAccount.automountToken` not `true` | `deploy/services/deployer/values.yaml`; `k -n mycloud-dev get pod -l app.kubernetes.io/name=deployer -o jsonpath='{.items[0].spec.automountServiceAccountToken}'` |
| deploy-api `502 deployer_error`, deployer log `PermissionDenied … applications.argoproj.io … is forbidden` | Role or RoleBinding missing | `deployer-access` not synced: `k apply -f deploy/argocd/platform.yaml`; project `platform` needs the `argocd` destination |
| `502`, log `PermissionDenied … denied request: ValidatingAdmissionPolicy 'deployer-applications' …` | The deployer built something the policy refuses (a bug), or `TENANT_CHART_REVISION` is neither `main` nor `tenant-charts-vX.Y.Z` | The message names the rule; compare `internal/deployer/apps.go` with the policy |
| `502`, log `FailedPrecondition … no Kubernetes access` | The deployer runs outside a pod (local run) | Expected locally; in the cluster check `KUBERNETES_SERVICE_HOST` in the pod |
| `app-dev-…` stays `Unknown`/`Degraded` with `namespaces "t-dev-…" not found` | base hasn't created the namespace yet | Normal for up to a few minutes (retry with backoff); if it stays, look at `base-dev-…` |
| Application `ComparisonError … values don't meet the specifications of the schema` | Chart and deployer disagree (e.g. `environment` missing in an old chart) | The charts come from `main`: merge the chart change before or with the deployer |
| Delete answers `202` but the namespace stays `Terminating` | A finalizer is waiting (CNPG cluster) | `k -n t-dev-<user>-<app> get cluster,pods`; CNPG removes the database first, give it a minute |
| `curl` on the dev URL gives `404 page not found` | Traefik has no route for that host yet | The wildcard tunnel route (M6) sends every `*.mohedine.dev` to Traefik; check `k -n t-dev-… get ingress` shows the `-dev` host and the web pod is Ready |

## 5. M7 PR 4b: secrets and pinned charts

### Before the merge: Vault

The new Vault policies and roles come from Ansible. Run it on your PC, logged in to Vault as admin:

```bash
cd infra/ansible
ansible-playbook vault-configure.yml -K
vault policy read deployer-dev                                  # data: create/update/patch; metadata: read/create/update/delete
vault policy read eso-tenants                                   # secret/data/tenants/*: read
vault read -format=json auth/kubernetes/role/deployer-dev | jq '.data | {bound_service_account_names, bound_service_account_namespaces, token_policies, audience}'
vault read -field=audience auth/kubernetes/role/eso; echo        # https://kubernetes.default.svc.cluster.local
```

The last line matters: until this PR the playbook's default for the `eso` role's audience was `vault`, while the
store asks for the API's default audience. Running the old playbook would have broken every ExternalSecret; the
new one sets the same audience for all roles.

Apps without secrets don't need Vault, so nothing breaks if you run this after the merge, but apps with secrets
answer `PermissionDenied` until you do.

### After the merge

```bash
git fetch --tags && git tag -l 'tenant-charts-v*'                # tenant-charts-v1.0.0 (CI, workflow tenant-charts)
git log --oneline -3 origin/main                                 # deploy(dev): tenant-charts-v1.0.0 [skip ci]
k -n argocd get application deployer-access secret-store tenant-policies   # Synced, Healthy
k get clustersecretstore vault-tenants                           # STATUS Valid, READY True
k get validatingadmissionpolicy tenant-external-secrets
k get clusterrolebinding mycloud-deployer-vault-tokenreview
k -n mycloud-dev logs deploy/deployer | grep listening           # "chart_revision":"tenant-charts-v1.0.0","vault_role":"deployer-dev"
```

### Vault as the deployer: write yes, read no

Log in to Vault with a short-lived token of the deployer's ServiceAccount (piped in, never shown) and try what
the policy allows. `VAULT_TOKEN` then holds the deployer's Vault token for this shell only:

```bash
export VAULT_TOKEN=$(k -n mycloud-dev create token deployer --duration=10m \
  | vault write -field=token auth/kubernetes/login role=deployer-dev jwt=-)
printf 'probe' | vault kv put secret/tenants/dev/mohedine/probe TOKEN=-   # Success: version 1
vault kv get secret/tenants/dev/mohedine/probe                           # permission denied: can't read values
vault kv metadata get secret/tenants/dev/mohedine/probe                  # works: versions only
printf 'probe' | vault kv put secret/tenants/prod/mohedine/probe TOKEN=-  # permission denied: other environment
vault kv get secret/mycloud/dev/deploy-db                                # permission denied: platform secrets
vault kv metadata delete secret/tenants/dev/mohedine/probe               # Success: cleanup
unset VAULT_TOKEN
```

### Admission policy: tenants only read their own path

In the demo's namespace (labels `prod`/`mohedine`/`demo` once `base-mohedine-demo` has synced the new
chart):

```bash
cat > /tmp/es.yaml <<'YAML'
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: { name: probe, namespace: t-mohedine-demo }
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault-tenants }
  target: { name: probe }
  data:
    - secretKey: TOKEN
      remoteRef: { key: tenants/prod/mohedine/demo, property: TOKEN }
YAML
k apply --dry-run=server -f /tmp/es.yaml                                            # created (server dry run)
sed 's#tenants/prod/mohedine/demo#tenants/prod/alice/shop#' /tmp/es.yaml | k apply --dry-run=server -f -   # denied: every key must be tenants/prod/mohedine/demo
sed 's#tenants/prod/mohedine/demo#mycloud/prod/auth-db#' /tmp/es.yaml | k apply --dry-run=server -f -      # denied, same rule
sed 's/name: vault-tenants/name: vault/' /tmp/es.yaml | k apply --dry-run=server -f -                   # denied: must use vault-tenants
```

### End to end: a secret from Vault on the page

The demo app shows `GREETING` on its page, so making it a secret proves the whole path Vault → ExternalSecret →
pod. Postman does all of this, including a redeploy that keeps the value and one that changes it:
`Troubleshooting/postman/mycloud-deploy-api.postman_collection.json`, folder 4 (setup in its description). By hand,
with `$H`, `$C`, `$J` from `Troubleshooting/deploy-api.md` §3:

```bash
SPEC=$(jq '.services[0] |= (del(.env) | .secrets = ["GREETING"])' backend/internal/deployspec/testdata/valid/demo.json)
jq -n --argjson spec "$SPEC" '{spec: $spec, secrets: {GREETING: "Hello from Vault"}}' \
  | curl -s -H "$H" -H "$C" -H "$J" --data @- localhost:8000/api/deployments | jq '{status, revision, url}'
k -n t-dev-mohedine-demo get externalsecret secrets                             # SecretSynced, True
k -n t-dev-mohedine-demo get secret secrets -o jsonpath='{.data}' | jq 'keys'   # ["GREETING"] (names only)
curl -s https://demo-mohedine-dev.mohedine.dev | grep -o 'Hello from Vault'      # once the pod runs
vault kv metadata get secret/tenants/dev/mohedine/demo                          # as admin: version 1, custom_metadata secrets=GREETING

# without the value: 202, the stored one is kept; a spec listing a name never stored: 422 secrets.<NAME>
jq -n --argjson spec "$SPEC" '{spec: $spec}' | curl -s -H "$H" -H "$C" -H "$J" --data @- localhost:8000/api/deployments | jq .status

curl -s -X DELETE -H "$H" -H "$C" localhost:8000/api/deployments/demo           # 202
vault kv metadata get secret/tenants/dev/mohedine/demo                          # No value found: the entry is gone
```

### Problems

| Symptom | Cause | Fix |
|---|---|---|
| Deploy with secrets: `502`, deployer log `PermissionDenied … vault login as deployer-dev … permission denied` | Role missing, wrong ServiceAccount/namespace, or wrong audience | Run the playbook; `vault read auth/kubernetes/role/deployer-dev` |
| Same, `… login … service account token not valid` or `TokenReview` error | The deployer can't have its token checked | `k get clusterrolebinding mycloud-deployer-vault-tokenreview` (deployer-access synced?) |
| `502`, log `PermissionDenied … write secrets … permission denied` | Policy `deployer-dev` missing or old | `vault policy read deployer-dev`; run the playbook |
| `502`, log `FailedPrecondition … no Vault access: VAULT_ADDR is not set` | Deployer values without `VAULT_ADDR` | `deploy/services/deployer/values.yaml` |
| `503 deployer_unavailable`, log `Unavailable … Vault is sealed` or `i/o timeout` | Vault sealed, or the VPS / Tailscale down | `vault status`; the same path ESO uses (`k get clustersecretstore`) |
| `422`, `secrets.GREETING: no value stored yet` | First deploy without the value, or the entry was deleted | Send the value once; later deploys may leave it out |
| ExternalSecret `SecretSyncedError`, `permission denied` | Role `eso-tenants` or its policy missing | Run the playbook; `k describe clustersecretstore vault-tenants` |
| ExternalSecret refused: `denied … tenant-external-secrets … no tenant-env/user/app labels yet` | The namespace comes from tenant-base < 0.3.0 | Wait for `base-…` to sync (it retries); `k get ns t-… --show-labels` |
| Pod `CreateContainerConfigError: secret "secrets" not found` | ESO hasn't synced yet | Normally gone in seconds (sync wave −1); `k -n t-… describe externalsecret secrets` |
| Old value after changing a secret | The pod didn't restart | The pod annotation `mycloud.dev/secrets-version` must have changed: `k -n t-… get deploy web -o jsonpath='{.spec.template.metadata.annotations}'` |
| Application `ComparisonError … unable to resolve 'tenant-charts-v…'` | The tag doesn't exist (CI failed, or pushed by hand without the tag) | `git ls-remote --tags origin`; re-run the `tenant-charts` workflow |
| PR check `tenant-charts / version` fails | A tenant chart changed without a new `TENANT_CHARTS_VERSION`, or the tag exists | Bump `deploy/charts/TENANT_CHARTS_VERSION` |

## 6. M7 PR 5a: live status (WatchStatus)

### Before the merge

`tenant-base` 0.4.0 adds a RoleBinding to every tenant namespace. The project `tenant-system` must allow it
**before** that chart syncs, or every base sync fails with `RoleBinding is not permitted in project`:

```bash
k apply -f deploy/argocd/tenants.yaml
k -n argocd get appproject tenant-system -o jsonpath='{.spec.namespaceResourceWhitelist[*].kind}'; echo   # … Middleware RoleBinding
```

### After the merge

```bash
git fetch --tags && git tag -l 'tenant-charts-v*'                  # … tenant-charts-v1.1.0
k get clusterrole mycloud-deployer-tenant-reader
AS=--as=system:serviceaccount:mycloud-dev:deployer
k auth can-i watch applications.argoproj.io -n argocd $AS          # yes
k auth can-i list pods -n kube-system $AS                          # no: never platform pods
```

### Watch a deploy live

Two terminals. In the first, the deployer's gRPC port and the stream (reflection is on in dev):

```bash
k -n mycloud-dev port-forward svc/deployer 9000:9000 &
grpcurl -plaintext -d '{"app":{"user":"mohedine","app":"demo"}}' \
  localhost:9000 mycloud.deployer.v1.DeployerService/WatchStatus
```

In the second, deploy the demo through deploy-api (`Troubleshooting/deploy-api.md` §3, or Postman folder 4). The
first terminal should print, one message each:

| Phase | Message |
|---|---|
| `PHASE_DELETED` | not deployed (before the deploy) |
| `PHASE_PENDING` | preparing the namespace → waiting for the pod |
| `PHASE_BUILDING` | cloning the repo and installing dependencies |
| `PHASE_STARTING` | starting (or waiting for its secrets) |
| `PHASE_RUNNING` | running |

Then delete the app: `PHASE_PENDING` "deleting" (the app Application is gone, base not yet) and `PHASE_DELETED`.
Afterwards: `k -n t-dev-mohedine-demo get rolebinding mycloud-deployer-read` exists while the app runs.

To see a failure, deploy a spec whose `build.script` doesn't exist in the repo: `PHASE_FAILED` "the build exited
with code 1, retrying".

### Problems

| Symptom | Cause | Fix |
|---|---|---|
| base Application `SyncFailed`: `resource rbac.authorization.k8s.io:RoleBinding is not permitted in project tenant-system` | `tenants.yaml` not re-applied | `k apply -f deploy/argocd/tenants.yaml`, then Sync the base Application |
| Stream shows `STARTING`/`RUNNING` but never `BUILDING`; deployer log `list pods … 403` | The tenant runs chart release < 1.1.0 (no RoleBinding), so the deployer falls back to Argo CD's view | Redeploy the app: the Applications then use the new tag |
| grpcurl: `FailedPrecondition … no Kubernetes access` | Deployer running outside a pod | Expected locally |
| Stream ends after 30 minutes | By design: the caller reconnects | deploy-api does this in PR 5b |
| `FAILED` "the platform could not apply this revision" | Argo CD gave up syncing (after its retries) | The real reason is on the Application: `k -n argocd get application app-dev-<user>-<app> -o jsonpath='{.status.operationState.message}'` |

## 7. M7 PR 7b: deploy-api and the deployer in prod

### Before the merge (on your PC, logged in to Vault as admin)

```bash
# 1. prod's deploy-api database password (hex, no line break)
openssl rand -hex 24 | tr -d '\n' | vault kv put secret/mycloud/prod/deploy-db username=deploy password=-
vault kv get -field=password secret/mycloud/prod/deploy-db | wc -c      # 48

# 2. Vault policy and role for the prod deployer (the patch adds them to the playbook)
cd infra/ansible && ansible-playbook vault-configure.yml --limit localhost -K && cd -
vault policy read deployer-prod                                          # tenants/prod/* only
vault read -field=token_policies auth/kubernetes/role/deployer-prod      # [deployer-prod]
```

### After the merge

Argo CD creates `deploy-api-prod` and `deployer-prod` with the placeholder tag `sha-REPLACEME`, so their pods wait
for an image (`ImagePullBackOff`) until the first promote. Promote right away:

GitHub → Actions → **promote** → Run workflow → approve. The commit `promote: dev → prod (… deploy-api=sha-… deployer=sha-… charts=tenant-charts-v…)`
brings the images and the chart release tested in dev.

```bash
k -n argocd get application deploy-api-prod deployer-prod postgres-prod deployer-access   # Synced, Healthy
k -n mycloud-prod get pods -l 'app.kubernetes.io/name in (deploy-api,deployer)'          # 1/1 Running
k -n mycloud-prod get databaserole deploy -o jsonpath='{.status.applied}'; echo         # true
k -n mycloud-prod logs deploy/deployer | grep listening       # "tenant_env":"","chart_revision":"tenant-charts-v…","vault_role":"deployer-prod"
k -n mycloud-prod logs deploy/deploy-api | grep -E "status follower|listening"
AS=--as=system:serviceaccount:mycloud-prod:deployer
k auth can-i patch applications.argoproj.io -n argocd $AS    # yes
```

Vault as the prod deployer (write yes, read no, dev no):

```bash
export VAULT_TOKEN=$(k -n mycloud-prod create token deployer --duration=10m \
  | vault write -field=token auth/kubernetes/login role=deployer-prod jwt=-)
printf 'probe' | vault kv put secret/tenants/prod/mohedine/probe TOKEN=-   # Success
vault kv get secret/tenants/prod/mohedine/probe                           # permission denied
printf 'probe' | vault kv put secret/tenants/dev/mohedine/probe TOKEN=-    # permission denied
vault kv metadata delete secret/tenants/prod/mohedine/probe               # cleanup
unset VAULT_TOKEN
```

### A real prod deploy, end to end

Same as dev (`Troubleshooting/deploy-api.md` §3), with `H='Host: cloud.mohedine.dev'` and a session from prod's
auth (log in at `https://cloud.mohedine.dev`). Use another name than `demo`: the hand-written prod demo still owns
`t-mohedine-demo` until PR 7c (§8), and the admission policy refuses to let the deployer touch it (`502`, log
`may only change or delete Applications it created`).

```bash
SPEC=$(jq '.name = "hello"' backend/internal/deployspec/testdata/valid/demo.json)
curl -s -H "$H" -H "$C" -H "$J" -d "{\"spec\":$SPEC}" localhost:8000/api/deployments | jq '{status, url}'
#   "url": "https://hello-mohedine.mohedine.dev"   (no -dev: prod naming)
curl -sN -H "$H" -H "$C" "localhost:8000/api/deployments/hello/events?until=final"   # … running
curl -s https://hello-mohedine.mohedine.dev | grep -o 'Hello[^<]*'
k -n argocd get applications -l mycloud.dev/tenant-env=prod                          # base-mohedine-hello, app-mohedine-hello
curl -s -X DELETE -H "$H" -H "$C" localhost:8000/api/deployments/hello               # 202
```

### Problems

| Symptom | Cause | Fix |
|---|---|---|
| `deploy-api-prod` / `deployer-prod` `ImagePullBackOff` | Tag still `sha-REPLACEME` | Run promote |
| promote: `deploy-api has no valid tag in dev` | dev's values still have the placeholder | Push once to main so CI writes the tags |
| deploy-api prod `/readyz` fails: `password authentication failed for user "deploy"` | The Vault entry was written after the pod started, or has a line break | `Troubleshooting/deploy-api.md` §4 (the same fix, with `prod`) |
| Prod deploy with secrets: `PermissionDenied … login as deployer-prod` | Role or policy missing | Run the playbook (step 2 above) |
| Prod deploy of `demo`: `502`, deployer log `may only change or delete Applications it created` | The hand-written prod demo owns those names | Expected until PR 7c; use another name |
| Prod tenant Applications `unable to resolve 'main'`… or run `main` | `TENANT_CHART_REVISION` not promoted yet | Run promote; it copies dev's `tenant-charts-v…` |

## 8. M7 PR 7c: the demo moves to the prod deployer

The merge changes nothing in the cluster: Argo CD doesn't watch `deploy/argocd/tenants.yaml`, and `k apply` never
deletes what was removed from a file. The move is by hand, after the merge, with §7 done (prod deployer running).
`https://demo-mohedine.mohedine.dev` is down from step 1 until the new build runs (a few minutes), and the visit
counter starts again at 1: the demo's database goes with its namespace.

### 1. Remove the hand-written demo

```bash
k -n argocd get application base-mohedine-demo app-mohedine-demo -L mycloud.dev/managed-by   # MANAGED-BY empty
k -n argocd delete application app-mohedine-demo      # the finalizer removes the app, its database and the wire
k -n argocd delete application base-mohedine-demo     # then the namespace
k wait --for=delete namespace/t-mohedine-demo --timeout=10m
```

### 2. Deploy it through the prod API

Setup of `$C`, `$J` and the port-forward: `Troubleshooting/deploy-api.md` §3, with a session from prod's auth.

```bash
H='Host: cloud.mohedine.dev'
SPEC=$(cat backend/internal/deployspec/testdata/valid/demo.json)
curl -s -H "$H" -H "$C" -H "$J" -d "{\"spec\":$SPEC}" localhost:8000/api/deployments | jq '{status, url}'
#   "status": "applied", "url": "https://demo-mohedine.mohedine.dev"
curl -sN -H "$H" -H "$C" "localhost:8000/api/deployments/demo/events?until=final"   # pending … building … running
```

### 3. Check

| Test | Command | Expect |
|---|---|---|
| Made by the deployer | `k -n argocd get application base-mohedine-demo app-mohedine-demo -L mycloud.dev/managed-by,mycloud.dev/tenant-env` | both `deployer`, `prod`, Synced, Healthy |
| Pinned charts | `k -n argocd get application app-mohedine-demo -o jsonpath='{.spec.source.targetRevision}'` | `tenant-charts-v…`, not `main` |
| Same address | open `https://demo-mohedine.mohedine.dev` twice | `Hello from MyCloud`, `Visit #1`, then `Visit #2` |
| Listed | `curl -s -H "$H" -H "$C" localhost:8000/api/deployments \| jq '.apps[].app'` | `"demo"` |
| Isolation | `scripts/tenant-isolation-test.sh` | `33 checks, 0 failed`; the last line `demo made by the deployer` |
| The deployer may change its own | `k -n argocd delete application app-mohedine-demo --dry-run=server --as=system:serviceaccount:mycloud-prod:deployer` | `deleted (server dry run)` |

The isolation test needs `kubectl` itself (the `k` alias doesn't reach a script); `KUBECTL=…` changes it.

### Problems

| Symptom | Cause | Fix |
|---|---|---|
| Deploy `502`, deployer log `may only change or delete Applications it created` | A hand-written Application `base-`/`app-mohedine-demo` is still there | Step 1 |
| Base Application `SyncFailed`: `namespace t-mohedine-demo is being terminated` | Deployed before the old namespace was gone | Wait; it retries, or `k wait --for=delete …` then deploy again |
| Namespace stuck `Terminating` | A finalizer (CNPG cluster) left behind | `k -n t-mohedine-demo get cluster,pvc`; `k get ns t-mohedine-demo -o jsonpath='{.status.conditions}'` |
| Isolation test `demo made by the deployer` ❌ `by hand` | Step 1 or 2 not done | Steps 1–2 |
| Back to the old demo | Something is wrong and the address must work now | `curl -s -X DELETE -H "$H" -H "$C" localhost:8000/api/deployments/demo`, wait for the namespace to go, then `git show <commit before PR 7c>:deploy/argocd/tenants.yaml \| k apply -f -` |
