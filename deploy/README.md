# deploy

Everything Kubernetes, applied by Argo CD (nothing is applied by hand).

- `apps/` – Kustomize apps (base + per-env overlays): `postgres` (CNPG cluster + roles), `baseline` (default-deny), `ghcr-pull`. The first hello-world `api` was removed in M7 PR 6.
- `charts/` – our Helm charts: `service` (generic, for Go services) and `redis`.
- `services/` – values files per service/env that feed the chart (e.g. `auth`).
- `data/` – values files per data service/env for their own chart (e.g. `redis`).
- `argocd/` – Argo CD install, projects and the ApplicationSets that create the apps.
- `platform/` – shared cluster components (Cloudflare tunnel, External Secrets store).

No secret values in Git. Secrets live in Vault (on the VPS); each one is described here by an `ExternalSecret`
(Vault path + keys), and External Secrets Operator creates the Kubernetes Secret. CI fails on any `kind: Secret`.
