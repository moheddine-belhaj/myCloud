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
k auth can-i get    applications.argoproj.io -n argocd $AS   # no (WatchStatus adds it in PR 5)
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
| Take over the demo | `k -n argocd label application app-mohedine-demo mycloud.dev/managed-by=deployer --dry-run=server $AS` | `denied … may only change or delete Applications it created` |
| Delete the demo | `k -n argocd delete application app-mohedine-demo --dry-run=server $AS` | denied, same rule |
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
