# deploy-api

The public deployments API (M7). Code: `backend/cmd/deploy-api`, `backend/internal/deployapi`. Design:
`docs/roadmap.md`.

| | |
|---|---|
| Routes | `/api/deployments` on `cloud-dev.mohedine.dev` and `cloud.mohedine.dev` (prod), behind `ratelimit`, `strip-identity`, `forwardauth` |
| Database | `deploy` (role `deploy`, Secret `deploy-db` from Vault `secret/mycloud/<env>/deploy-db`) in the env's cluster `db` |
| Calls | the deployer over gRPC (`DEPLOYER_ADDR`), the only service it talks to besides Postgres |
| Limits | `MAX_APPS_PER_USER` live apps per user (2) |
| Environments | dev (`dev/values.yaml`, tag from CI) and prod (`prod/values.yaml`, tag from `promote.yml`), since M7 PR 7b |

Testing: `Troubleshooting/deploy-api.md`.
