# deployer

gRPC service that creates tenant apps as Argo CD Applications (M7). Code: `backend/cmd/deployer`, `backend/internal/deployer`.
Contract: `proto/mycloud/deployer/v1/deployer.proto`. Design: `docs/roadmap.md`.

| | |
|---|---|
| Port | `grpc` 9000 (`DeployerService`, `grpc.health.v1.Health`, reflection in dev), `metrics` 9090 |
| Callers | only pods `app.kubernetes.io/name=deploy-api` in the same namespace (NetworkPolicy); Prometheus on 9090 |
| Ingress | none: not reachable from Traefik or the internet |
| ServiceAccount | `deployer` **with** a token (the only MyCloud service with one): Role `mycloud-deployer` on Applications in `argocd`, narrowed by the admission policy `deployer-applications`, and `system:auth-delegator` so Vault can check its token. All in `deploy/platform/deployer-access` |
| Vault | logs in with its ServiceAccount as role `deployer-<env>`: writes `secret/tenants/<env>/*`, reads no value (M7 PR 4b, `infra/ansible/roles/vault_config`) |
| Environment variables | `TENANT_ENV` (`""` prod, or `dev`: names tenants `t-[<env>-]<user>-<app>`), `ARGOCD_NAMESPACE`, `TENANT_REPO_URL`, `TENANT_CHART_REVISION` (`main` in `values.yaml`; per environment a `tenant-charts-vX.Y.Z` tag written by CI, `.github/workflows/tenant-charts.yml`), `VAULT_ADDR`, `VAULT_ROLE` |
| Environments | dev (`TENANT_ENV: dev`, Vault role `deployer-dev`) and prod (`TENANT_ENV: ""`, role `deployer-prod`, M7 PR 7b). `promote.yml` copies dev's image tag and `TENANT_CHART_REVISION` to prod, so prod tenants run the chart release tested in dev |

Testing from inside the cluster: `Troubleshooting/deployer.md`.
