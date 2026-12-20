# cmd

One subfolder per runnable program, each with `main.go` and a test. By Go convention `main.go` only wires things together; logic lives in `internal/`.

- `api/` – the hello-world API (`/healthz`, `/readyz`, `/version`).
- `deploy-api/` – the public deployments API (M7): REST under `/api/deployments` behind ForwardAuth, its own database (`DATABASE_URL`, migrations at startup), the deployer as a gRPC client (`DEPLOYER_ADDR`, default `dns:///deployer:9000`), `MAX_APPS_PER_USER` (2), metrics on `METRICS_ADDR`. See `internal/deployapi/README.md`.
- `deployer/` – the gRPC DeployerService (M7): serves gRPC on `GRPC_ADDR` (`:9000`) with the standard health service and, with `GRPC_REFLECTION=true` (dev), reflection for grpcurl; metrics on `METRICS_ADDR`. No HTTP API. Writes tenants' Argo CD Applications with the pod's ServiceAccount (M7 PR 4a): `TENANT_ENV` (`""`, `dev`, `qa`), `ARGOCD_NAMESPACE` (`argocd`), `TENANT_REPO_URL`, `TENANT_CHART_REVISION` (`main`). In a pod a missing token stops startup; outside one it runs without Kubernetes access and only validates. See `internal/deployer/README.md` and `proto/README.md`.
- `auth/` – the auth service. `serve` (default) loads config, opens the Postgres pool, runs migrations, serves health probes, `GET /api/auth/version` and the auth routes (register, login, 2FA login step, logout, `/me`, admin invites, 2FA setup/enable/disable, recovery codes), runs an hourly cleanup of expired sessions and 2FA challenges, and shuts down gracefully on SIGTERM. `cli.go` adds admin commands run inside the pod: `create-admin --email EMAIL --username NAME` (password on stdin, so it never shows in the process list), `set-username --email EMAIL --username NAME` (M7: gives an account from before M7 its username; refuses to change one), `create-invite --ttl 72h` and `reset-2fa --email EMAIL` (removes 2FA and ends all sessions for a user who lost both phone and recovery codes; verify identity out of band first).

Both services also listen on `METRICS_ADDR` (`:9090`, only `GET /metrics`, see `internal/metrics/README.md`); auth adds two counters in `auth/metrics.go` (lockouts and limiter Redis errors).

Worth knowing: `signal.NotifyContext` cancels a `context` on SIGINT/SIGTERM (Kubernetes sends SIGTERM); `version` is a package variable overwritten at link time by the Dockerfile.
