# workflows

GitHub Actions pipelines.

- `backend.yml` – on push/PR:
  - **test**: `gofmt` check, `go vet`, `go test -race` with a Postgres service container.
  - **validate-manifests**: renders Kustomize apps and Helm charts (`helm lint` + `helm template`), validates them with `kubeconform`, and fails if any rendered manifest is a `kind: Secret` (secrets come from Vault through `ExternalSecret`s).
  - **build**: *matrix* over `auth`, `deployer` and `deploy-api` (Go only; `web` has its own workflow), builds and pushes `ghcr.io/<owner>/mycloud-<service>:sha-<commit>` with Buildx and a GHA layer cache.
  - **deploy-dev**: bumps the image tag of those three services in the dev overlay/values with `yq`/`kustomize edit`, commits `[skip ci]` via a deploy key; Argo CD then syncs.
- `frontend.yml` – the frontend `web` (M8), `frontend/`:
  - **check**: format, lint, types, unit tests, the static build with its CSP hashes, `npm audit`. On a PR that doesn't touch `frontend/`, the steps are skipped.
  - **image**: builds `mycloud-web` and smoke-tests it the way Kubernetes runs it (read-only, `/tmp` as tmpfs, user 65532): health, the page, a 404, the security headers, no inline scripts allowed by keyword. On push to main it's pushed as `ghcr.io/<owner>/mycloud-web:sha-<commit>`.
  - **deploy-dev** (push to main): writes the tag into `deploy/services/web/dev/values.yaml`, committed `[skip ci]` (lock `gitops-write`).
- `tenant-charts.yml` – releases of the tenant charts (M7 PR 4b):
  - **version** (PR): a change in `deploy/charts/tenant-base` or `tenant-app` must bump `deploy/charts/TENANT_CHARTS_VERSION`, and its tag must still be free.
  - **release** (push to main): tags the commit `tenant-charts-v<version>` and writes the tag into the dev deployer's `TENANT_CHART_REVISION`, committed `[skip ci]` via the deploy key (same lock `gitops-write` as deploy-dev). See `deploy/charts/README.md`.
- `promote.yml` – manual (`workflow_dispatch`) action: copies every service's image tag and the deployer's tenant chart release from dev to prod (qa was removed in M7 PR 7a). The GitHub *environment* `prod` requires approval. Build once, promote the same image.

## kubeconform in validate-manifests

kubeconform is pinned (`KUBECONFORM_VERSION` in `backend.yml`) and its downloaded schemas are cached between
runs. Custom resources (Argo CD, External Secrets, Traefik, Prometheus Operator, CloudNativePG) are listed in
`KUBECONFORM_SKIP` and skipped without a download: a 404 counts as a missing schema, but a rate limit or timeout
from raw.githubusercontent.com failed the job (`failed downloading schema … giving up after 3 attempt(s)`).
A new custom resource kind in `deploy/` goes into that list.
