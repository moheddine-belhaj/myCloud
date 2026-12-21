# internal

Private code, split by responsibility. Go forbids importing `internal/` from outside this module.

- `health/` – `/healthz` (liveness) and `/readyz` (readiness, runs registered `Checker`s).
- `database/` – pgx pool, health check and the goose `Migrator`.
- `httpserver/` – runs an `http.Server` with graceful shutdown.
- `metrics/` – Prometheus metrics: HTTP requests per route, pool numbers, build info, the `/metrics` listener (M5).
- `auth/` – auth service: HTTP handlers, business logic (register, login, sessions, invites, TOTP 2FA with recovery codes and a two-step login), plus migrations, SQL queries, sqlc-generated `store/`, `password/` (argon2id), `token/`, `keyring/` (encrypts TOTP seeds) and `totp/` (RFC 6238 codes).
- `grpcserver/` – the gRPC server every gRPC service uses: panic recovery, metrics, logging, limits, graceful stop (M7).
- `deployapi/` – deploy-api (M7): REST handlers, apps/revisions/audit in its own database (`migrations/`, `queries/`, sqlc `store/`), the deployer gRPC client.
- `deployer/` – the gRPC DeployerService: validates every request, then writes or deletes the tenant's two Argo CD Applications (M7 PR 4a).
- `kube/` – minimal Kubernetes API client for the deployer: server-side apply and delete with the pod's ServiceAccount, no client-go.
- `vault/` – minimal Vault client for the deployer: Kubernetes auth, write-only access to tenant secrets (M7 PR 4b).
- `deployspec/` – deployment spec v1 (M7): strict parsing, defaults, validation and the mapping onto the tenant chart values.
- `testdb/` – helper giving each test its own throwaway Postgres database.
- `user/`, `space/`, `file/`, `storage/` – placeholders for upcoming phases (`.gitkeep`).
