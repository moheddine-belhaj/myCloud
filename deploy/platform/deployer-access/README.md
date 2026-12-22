# deployer-access

What the deployer may do in the cluster (M7 PR 4a; Vault token check in PR 4b). Argo CD app `deployer-access` (project `platform`, in
`deploy/argocd/platform.yaml`).

```mermaid
flowchart LR
  P[deployer pod<br/>SA mycloud-dev or mycloud-prod/deployer] -->|PATCH / DELETE applications| API[API server]
  API --> R{RBAC<br/>Role mycloud-deployer}
  R -->|allowed verb, resource, namespace| V{admission policy<br/>deployer-applications}
  V -->|tenant shape only| A[(Applications in argocd)]
  A --> AR[Argo CD] -->|project tenant-system / tenants<br/>t-* only, short kind list| T[tenant namespace]
```

Three layers, each one alone would not be enough:

| Layer | File | Answers |
|---|---|---|
| RBAC | `rbac.yaml` | **which** verbs on **which** resource: `create`, `patch`, `delete`, and since PR 5a `get`, `list`, `watch` on `applications` in `argocd`; read on pods only in tenant namespaces (below) |
| Admission policy | `validatingadmissionpolicy.yaml` | **which Applications**: only the exact shape `internal/deployer` builds |
| AppProjects | `deploy/argocd/tenants.yaml` | **what an Application may deploy**: `t-*` namespaces, a short list of kinds |

RBAC can't look inside an object: with only the Role, the deployer could create an Application in project
`platform` that deploys anything anywhere. The policy closes that.

`rbac.yaml` also has the ClusterRole `mycloud-deployer-tenant-reader` (PR 5a): get/list/watch on pods. It is
not bound cluster-wide: each tenant's `tenant-base` binds it in its own namespace (RoleBinding
`mycloud-deployer-read`), so the deployer can read tenant pods for `WatchStatus` and never platform pods.

Both deployers get the same rights (RoleBindings `mycloud-deployer-dev` and `mycloud-deployer-prod`, M7 PR 7b);
what keeps them apart is the names: the dev deployer only ever writes `*-dev-*` Applications and `t-dev-*`
namespaces, the prod deployer the others, and neither can touch an Application it didn't create.

`rbac.yaml` also binds `system:auth-delegator` (PR 4b): Vault checks the deployer's token by sending a TokenReview
to the API server with that same token, so Vault stores no long-lived reviewer token. The role only allows asking
"is this token valid?" (TokenReview, SubjectAccessReview), the same as ESO has in `deploy/platform/secret-store`.

## The rules

The policy only matches requests from `system:serviceaccount:mycloud-(dev|prod):deployer`; Argo CD's own
updates and admins are not affected.

| Rule | Stops |
|---|---|
| An existing Application may only be changed or deleted if it carries `mycloud.dev/managed-by: deployer` (checked on `oldObject`) | taking over or deleting the hand-written demo, or any platform Application |
| A written Application must carry that label | Applications the policy can't recognise later |
| Name starts with `base-` or `app-` | anything else |
| `base-*` = project `tenant-system`, path `deploy/charts/tenant-base`, release `base`; `app-*` = project `tenants`, path `deploy/charts/tenant-app`, release `app` | the workload chart running with the guardrail project's rights (it may create Namespaces), or any other folder of the repo (`deploy/platform/…`) |
| repo `https://github.com/moheddine-belhaj/myCloud.git`, one `source` (no `sources`), `targetRevision` `main` or `tenant-charts-vX.Y.Z` | another repo; **`refs/pull/N/head`**, which GitHub serves for any fork's pull request, so anyone could otherwise supply the chart |
| no `chart`, `kustomize`, `directory`, `plugin`, `ref`; no `helm.valueFiles`, `values`, `parameters`, `fileParameters` | values from somewhere else: only `helm.valuesObject` is allowed, and Helm checks it against the chart's `values.schema.json` |
| destination server `https://kubernetes.default.svc`, no `name`, namespace = `t-` + the name without `base-`/`app-` | another cluster; another tenant's namespace (`app-dev-mohedine-demo` can only go to `t-dev-mohedine-demo`) |

Every denial says which rule failed (`reason: Forbidden`, so the deployer answers `PermissionDenied` and
deploy-api `502`). The rule list mirrors `internal/deployer/apps.go`; `TestApplyDev` checks the Go side.

## Test it

Server-side dry runs go through admission, and `--as` sends them as the deployer, so nothing is created:
`Troubleshooting/deployer.md` §4.
