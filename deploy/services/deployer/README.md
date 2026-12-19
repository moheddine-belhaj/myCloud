# deployer

gRPC service that will create tenant apps (M7). Code: `backend/cmd/deployer`, `backend/internal/deployer`.
Contract: `proto/mycloud/deployer/v1/deployer.proto`. Design: `docs/roadmap.md`.

| | |
|---|---|
| Port | `grpc` 9000 (`DeployerService`, `grpc.health.v1.Health`, reflection in dev), `metrics` 9090 |
| Callers | only pods `app.kubernetes.io/name=deploy-api` in the same namespace (NetworkPolicy); Prometheus on 9090 |
| Ingress | none: not reachable from Traefik or the internet |
| ServiceAccount | `deployer`, no token, no Role (rights come in M7 PR 4) |
| Environments | dev only until deploy-api exists; then qa/prod folders are added and `promote.yml` takes it along |

Testing from inside the cluster: `Troubleshooting/deployer.md`.
