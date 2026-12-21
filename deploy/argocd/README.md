# argocd

GitOps entry point: Argo CD watches this repo (`main`) and makes the cluster match it.

- `install/` – installs Argo CD (upstream manifest, pinned version, no patches).
- `project.yaml` – AppProject `mycloud`: may only deploy to `mycloud-*` namespaces.
- `platform.yaml` – AppProject `platform` plus the platform apps: `cloudflared`, the `cnpg-operator` and `external-secrets` (Helm charts, pinned versions), `secret-store` (the Vault ClusterSecretStore), `monitoring` (kube-prometheus-stack + `deploy/platform/monitoring`, multi-source), `loki` and `alloy` (logs, values in `deploy/platform/monitoring`), `tenant-policies` (admission rules for tenant namespaces), `deployer-access` (the deployer's Role and admission policy, M7 PR 4a; this is why `platform` may also deploy to `argocd`). Applied by hand: `k apply -f deploy/argocd/platform.yaml`.
- `tenants.yaml` – AppProjects `tenant-system` (guardrails of each tenant namespace, chart `tenant-base`) and `tenants` (tenant workloads: a short list of namespaced kinds in `t-*` only), plus the demo tenant: `base-mohedine-demo` (guardrails) and `app-mohedine-demo` (the app from `examples/demo-node-app`, `https://demo-mohedine.mohedine.dev`). Applied by hand: `k apply -f deploy/argocd/tenants.yaml` (again **before** merging M7 PR 5a: `tenant-system` must allow the RoleBinding `mycloud-deployer-read` of `tenant-base` 0.4.0 before that chart syncs, or the base sync fails). From M7 PR 4a the deployer creates the same pair for every app (`base-[<env>-]<user>-<app>`, `app-[<env>-]<user>-<app>`, label `mycloud.dev/managed-by: deployer`); the hand-written demo stays, and the deployer can't touch it. See `Milestones/15-m6-tenant-runtime.md`.
- `applicationset.yaml` – **ApplicationSet** for Kustomize apps: one Argo app per folder `deploy/apps/<app>/overlays/<env>` (e.g. `postgres-dev`, `baseline-prod`).
- `applicationset-services.yaml` – ApplicationSet for Helm services: one app per `deploy/services/<svc>/<env>`, using the shared chart `charts/service` with two layered values files (*multi-source* app, the second source is only a `$values` reference).
- `applicationset-data.yaml` – ApplicationSet for data services with their own chart: one app per `deploy/data/<name>/<env>`, chart `charts/<name>` (e.g. `redis-dev`). Applied once by hand: `k apply -f deploy/argocd/applicationset-data.yaml`.

## Concepts

- **ApplicationSet + Git directory generator**: adding a folder creates a new app, no extra Argo YAML.
- **goTemplate** in the sets: `{{ .path.basename }}` (= env) builds app name and namespace `mycloud-<env>`.
- **Automated sync with `prune` and `selfHeal`**: deleting a file deletes the resource; manual `kubectl` edits get reverted.
- **Two deployment styles side by side**: Kustomize (`apps/`) and Helm (`services/`).
