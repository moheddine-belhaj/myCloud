# deploy-api

The public deployments API (M7). Code: `backend/cmd/deploy-api`, `backend/internal/deployapi`. Design:
`docs/roadmap.md`.

| | |
|---|---|
| Routes | `/api/deployments` on `cloud-<env>.mohedine.dev`, behind `ratelimit`, `strip-identity`, `forwardauth` |
| Database | `deploy` (role `deploy`, Secret `deploy-db` from Vault `secret/mycloud/<env>/deploy-db`) in the env's cluster `db` |
| Calls | the deployer over gRPC (`DEPLOYER_ADDR`), the only service it talks to besides Postgres |
| Limits | `MAX_APPS_PER_USER` live apps per user (2) |
| Environments | dev only until the end of M7, like the deployer |

Testing: `Troubleshooting/deploy-api.md`.
