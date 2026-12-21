# charts

Helm charts I write myself.

- `service/` – the generic chart used by every Go service (values in `deploy/services/`).
- `redis/` – Redis for the rate-limit counters (values in `deploy/data/redis/`).
- `tenant-base/` – the guardrails of one tenant app: namespace, quota, limits, network policies, rate limit (M6). One release per tenant app, in Argo CD project `tenant-system`.
- `tenant-app/` – the workload of one tenant app: a Node.js service built from a public Git repo, its Service and Ingress on `<app>-<user>.mohedine.dev` (M6). Argo CD project `tenants`.

## Tenant chart releases (M7 PR 4b)

Tenants run `tenant-base` and `tenant-app` from a Git tag, never from `main`, so a chart change can't reach running
tenants by accident. `TENANT_CHARTS_VERSION` holds the release version (`X.Y.Z`) for both charts together.

1. A PR that changes either tenant chart must bump `TENANT_CHARTS_VERSION` (and the chart's own `version`).
   CI (`.github/workflows/tenant-charts.yml`) fails otherwise, or when the tag already exists.
2. After the merge CI tags that commit `tenant-charts-v<version>` and writes the tag into
   `deploy/services/deployer/dev/values.yaml` (`TENANT_CHART_REVISION`), like it writes image tags.
3. Every Application the dev deployer writes or rewrites then uses the new tag. qa and prod follow with promote
   (M7 PR 7).

Change the charts and the deployer in the same PR when the deployer sends new values: the tag is made from that
merge commit, and the deployer is only pointed at it once the tag exists. The admission policy
`deployer-applications` only allows `main` or `tenant-charts-vX.Y.Z` as `targetRevision`.
