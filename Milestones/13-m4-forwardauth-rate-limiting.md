# 13 · M4: ForwardAuth and rate limiting

Goal: Traefik checks the session once at the edge and passes a trusted identity to every service; login and API traffic is rate limited in three layers (Cloudflare, Traefik, auth with Redis). Four PRs.

```mermaid
sequenceDiagram
  participant C as Client
  participant CF as Cloudflare
  participant T as Traefik
  participant A as auth :8081 /verify
  participant S as Service (api, ...)
  C->>CF: request + __Host-session cookie
  CF->>T: via cloudflared (rate rule on login paths)
  T->>T: strip client X-User-*, per-IP rate limit
  T->>A: ForwardAuth: original headers + X-Forwarded-Method/-Host
  A-->>T: 200 + X-User-Id / X-User-Role, or 401 / 403
  T->>S: request + trusted X-User-* headers
  Note over S: NetworkPolicy: only Traefik may connect
```

## Overview: the full request path

![ForwardAuth and rate limiting: request path from browser to pods](../docs/architecture/ForwardAuth%26rate_limiting_diagram.png)

How to read it (top to bottom):

1. **Cloudflare** terminates TLS, applies WAF/DDoS and the **rate-limit rule on login / register** (layer 1). Requests reach the cluster only through the outbound tunnel; the home network has no open ports.
2. **cloudflared** (one pod per node) hands the request to **Traefik** over plain HTTP inside the cluster.
3. **Traefik middlewares** (purple box) run in order:
   - ① `ratelimit`: 10 req/s, burst 20 per `CF-Connecting-IP` (layer 2)
   - ② `strip-identity`: drops any client-sent `X-User-*` header
   - ③ `forwardauth`: calls `auth :8081/verify`, which answers `200` + `X-User-Id` / `X-User-Role`, or `401` / `403`
   - `/api/auth` gets ① ② (login must work without a session); `/api` gets ① ② ③.
4. **auth** (`:8080` login + 2FA with the **failed-login lock** in Redis, layer 3; `:8081 /verify` for ForwardAuth only) and **api** (trusts only the headers Traefik set, via `identity.Require`).
5. **Data**: auth → Redis `:6379` (failed-login counters, ACL user `auth`, keys `rl:*`); auth and api → PostgreSQL `:5432`.
6. **Secrets** come from **Vault** on the VPS (over Tailscale) via **External Secrets**: `auth-db`, `auth-totp`, `redis`, plus the tunnel token for cloudflared.
7. **NetworkPolicies** (yellow box): default-deny ingress plus one allow-list per pod. Green arrows are allowed, red ones are dropped: a pod in *any other namespace* can neither send a forged `X-User-Role: admin` to api nor reach Postgres, Redis or `auth :8081` directly.

Three rate-limit layers at a glance:

| Layer | Where | What it limits | Answer |
|-------|-------|----------------|--------|
| 1 | Cloudflare rule | Requests to login / register paths per IP | Cloudflare block page |
| 2 | Traefik `ratelimit` | All `/api/*` traffic, 10 req/s burst 20 per IP | `429` from Traefik |
| 3 | auth `Limiter` + Redis | Failed logins / 2FA codes per account+IP, IP, account | `429 too_many_attempts` + `Retry-After` |

## PR 1: internal verify endpoint (auth) ✅
1. `GET /verify` on a second, cluster-only listener (`INTERNAL_ADDR`, port `8081`); the public router and the Ingress never serve it.
2. Valid `__Host-session` cookie: `200` with `X-User-Id` and `X-User-Role`, no body. No or expired session: `401 unauthenticated`. Database error: `500`, so access fails closed.
3. `X-User-Role` is the effective role: `admin` only with 2FA on, the same rule as `RequireAdmin`.
4. CSRF for every service: the cross-origin check runs on the forwarded request (`X-Forwarded-Method`/`-Host`), so a cross-site POST to any service gets `403 cross_origin`.
5. `httpserver.RunAll`: both listeners share one lifecycle; if one fails, the pod restarts.
6. Helm chart: optional `internalPort` (container port, `INTERNAL_ADDR`, Service port `internal`); auth sets `8081`.

Done when: in dev, `curl` to `auth:8081/verify` with a session cookie returns 200 and the identity headers, without one 401, and `https://cloud-dev.mohedine.dev/verify` is not routed to auth.

## PR 2: Traefik ForwardAuth and the trust boundary ✅
1. The auth release creates the Traefik Middlewares `forwardauth` (→ `http://auth.mycloud-<env>.svc.cluster.local:8081/verify`, `authResponseHeaders: [X-User-Id, X-User-Role]`) and `strip-identity` (deletes client-sent `X-User-*`).
2. api: second Ingress `api-protected` on `/api` with `strip-identity` then `forwardauth`; `/` stays public. auth's own Ingress uses only `strip-identity`, so login and register work without a session.
3. `backend/internal/identity`: `FromRequest`, `Require` (401 without headers, fails closed), `FromContext`; auth's `/verify` uses the same header names.
4. `GET /api/whoami` in api: echoes the trusted identity, to prove the chain end to end.
5. NetworkPolicies: auth and api accept ingress only from the Traefik pods; the CNPG pods only from auth, api, each other and the CNPG operator; new app `baseline` denies all other ingress.
6. Rollout: middlewares and `whoami` in every environment; NetworkPolicies and `baseline` one environment at a time (dev → qa → prod), now active everywhere.

### NetworkPolicies: who may talk to whom

![NetworkPolicies per namespace](../docs/architecture/m4-5-network-policies.png)

Namespaces don't isolate the network on their own; these policies do (enforced by kube-router in k3s on `cp1` and `worker1`). Every `mycloud-<env>` namespace starts with `default-deny-ingress` (`podSelector: {}`, no rules), and each pod gets an allow-list:

| Policy | Comes from | Protects | Allows |
|--------|-----------|----------|--------|
| `auth` | Helm chart | auth pods | Traefik → `8080`, `8081` |
| `api` | Kustomize component | api pods | Traefik → `8080` |
| `db` | Kustomize component | CNPG pods | auth, api → `5432`; db pods and CNPG operator → `5432`, `8000` (replication, status) |
| `redis` | redis chart (PR 3) | redis pod | auth → `6379` |
| `default-deny-ingress` | `baseline` app | all pods | nothing |

Any other pod (debug pod, buggy dev image, compromised dependency) is blocked on every port: the connection times out or is refused.
Still working: kubelet probes, `kubectl exec` and `port-forward` (they don't use the pod network), and all outgoing traffic, because only ingress is restricted.

Done when: in dev `/api/whoami` returns the logged-in user, no cookie gives `401`, a forged `X-User-Role` is ignored, a cross-site POST gives `403`, a pod in another namespace can't reach api, and all pods stay Ready. Then the same NetworkPolicies are switched on for qa and prod.

## PR 3: Redis per environment ✅
1. Own Helm chart `deploy/charts/redis` (official `redis:8.2-alpine`): Deployment (1 replica, `Recreate`), Service, ConfigMap `redis.conf`, ExternalSecret, NetworkPolicy.
2. No persistence (`save ""`, `appendonly no`): rate-limit counters may be lost on restart. `maxmemory 64mb`, `volatile-ttl`.
3. Access control: Vault `secret/mycloud/<env>/redis` (`password`) → ESO renders the ACL file. User `default` is off; user `auth` may only use keys `rl:*` and the commands the limiter needs. Redis only stores the SHA-256 of the password.
4. NetworkPolicy: only auth pods may reach port 6379 (on in every environment from the start).
5. Hardened like the services: non-root (uid 999), read-only root filesystem, no capabilities, no service account token, TCP probes.
6. New ApplicationSet `mycloud-data` (`deploy/data/<name>/<env>` → chart `deploy/charts/<name>`), apps `redis-dev`, `redis-qa`, `redis-prod`; CI lints and validates the data charts.

### Redis and Vault: one password, two forms

![Redis password flow from Vault to Redis and auth](../docs/architecture/m4-4-redis-vault.png)

Vault holds the password; Redis gets only its SHA-256, auth gets the plain value; Git holds neither (only the Vault path).

1. Once per environment: `openssl rand -hex 32 | tr -d '\n' | vault kv put secret/mycloud/<env>/redis password=-`. Every read is in Vault's audit log.
2. ESO (ClusterSecretStore `vault`, Kubernetes auth, over Tailscale `:8200`) syncs two ExternalSecrets in `mycloud-<env>`:
   - `redis-acl` → Secret `redis-acl`, templated with `password | sha256sum`: `user default off` and `user auth on #<sha256> ~rl:* -@all +incr +expire …`. Mounted into the redis pod (mode `0440`) as `aclfile /etc/redis/acl/users.acl`.
   - `auth-redis` → Secret `auth-redis` with the plain password, injected into the auth pod via `secretKeyRef` as `REDIS_PASSWORD` (with `REDIS_USER=auth`).
3. auth connects with `AUTH auth <password>` on port `6379`; Redis compares the SHA-256.

Why two forms: Redis only needs to **check** the password, so the ACL holds the hash; auth needs to **send** it, so it gets the plain value. The ACL user `auth` can only touch `rl:*` keys (no `KEYS`, `FLUSHALL`, `CONFIG`), and the NetworkPolicy lets only auth pods reach `6379`.

Rotation:
1. New password → `vault kv put … password=-`
2. Force-sync both ExternalSecrets
3. `kubectl rollout restart deploy/redis` (counters reset, which is fine)
4. `kubectl rollout restart deploy/auth`

Done when: `redis-<env>` is Healthy in Argo CD, `PING` as user `auth` returns `PONG`, the default user and forbidden commands are refused, and a pod outside the namespace can't connect.

## PR 4: rate limiting in three layers ✅
1. auth `Limiter` (`ratelimit.go`, `go-redis`): failed logins per account+IP (5 per 15 min), per IP (20 per 15 min) and per account (50 per hour). Checked before argon2id; `429 too_many_attempts` + `Retry-After`; `INCR` + `EXPIRE … NX` in one `MULTI/EXEC`; the account+IP counter is cleared after a complete login.
2. Wrong 2FA codes count on the same keys (`*CodeError` carries the email); the IP limit is checked before the code.
3. Emails only as SHA-256 in Redis; unknown emails are counted like real ones; client IP from `CF-Connecting-IP`, IPv6 grouped by /64.
4. Fail open: Redis unreachable → request allowed, warning logged; fast client (500 ms dial, 300 ms commands, no retries); Redis not in `/readyz`.
5. CLI `unlock --email … [--ip …]` for support cases.
6. Traefik Middleware `ratelimit` (10 req/s, burst 20, per `CF-Connecting-IP`) from the auth release, first in the chain: `/api/*` → `ratelimit, strip-identity, forwardauth`; `/api/auth` → `ratelimit, strip-identity`.
7. auth gets `REDIS_ADDR`, `REDIS_USER` and `REDIS_PASSWORD` (ExternalSecret `auth-redis`, same Vault entry as the Redis ACL).
8. Cloudflare rate-limiting rule on the login and register paths (dashboard, `Troubleshooting/rate_limiting.md`).
9. CI runs the tests with a Redis service container (`TEST_REDIS_ADDR`).

Done when: 5 wrong passwords give `429` with `Retry-After`, the right password stays blocked until the lock expires or `unlock`, a burst from one IP gets Traefik's `429`, login still works with Redis scaled to 0, and normal use is unaffected.

Result: one place decides who is logged in, services can't be reached around it, and brute force is slowed down at every layer.
