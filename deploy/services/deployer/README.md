# deployer

gRPC service that creates tenant apps as Argo CD Applications (M7). Code: `backend/cmd/deployer`, `backend/internal/deployer`.
Contract: `proto/mycloud/deployer/v1/deployer.proto`. Design: `docs/roadmap.md`.

| | |
|---|---|
| Port | `grpc` 9000 (`DeployerService`, `grpc.health.v1.Health`, reflection in dev), `metrics` 9090 |
| Callers | only pods `app.kubernetes.io/name=deploy-api` in the same namespace (NetworkPolicy); Prometheus on 9090 |
| Ingress | none: not reachable from Traefik or the internet |
| ServiceAccount | `deployer` **with** a token (the only MyCloud service with one): Role `mycloud-deployer` on Applications in `argocd`, narrowed by the admission policy `deployer-applications`. Both in `deploy/platform/deployer-access` |
| Environment variables | `TENANT_ENV` (`""` prod, `dev`, `qa`: names tenants `t-[<env>-]<user>-<app>`), `ARGOCD_NAMESPACE`, `TENANT_REPO_URL`, `TENANT_CHART_REVISION` (`main` until PR 4b pins tags) |
| Environments | dev only for now (`TENANT_ENV: dev`); qa/prod folders come at the end of M7 and `promote.yml` takes it along |

Testing from inside the cluster: `Troubleshooting/deployer.md`.
