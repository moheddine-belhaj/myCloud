# secret-store

How the cluster reads secrets from Vault (on the VPS, Tailscale only).

- `cluster-secret-store.yaml` – ClusterSecretStore `vault`: KV v2 at `secret/`, Kubernetes auth
  (role `eso`). Usable only from `mycloud-dev|qa|prod`, `cloudflared` and `monitoring`.
- `cluster-secret-store-tenants.yaml` – ClusterSecretStore `vault-tenants` (M7 PR 4b): same Vault, role
  `eso-tenants`, read-only on `secret/tenants/*`. Usable only from namespaces labelled `mycloud.dev/tenant=true`.
- `auth-delegator.yaml` – lets ESO's ServiceAccount call TokenReview, which Vault uses to verify
  ESO's token (no reviewer token stored in Vault).

| Store | Vault role / policy | Reads | Used from |
|---|---|---|---|
| `vault` | `eso` | `secret/mycloud/*`, `secret/platform/*` | `mycloud-dev|qa|prod`, `cloudflared`, `monitoring` |
| `vault-tenants` | `eso-tenants` | `secret/tenants/*` | tenant namespaces only |

Two stores, so neither side can reach the other's secrets even through a bug: the platform store can't read
tenants, and a tenant can't use the platform store (its `conditions` don't list `t-*`) nor read
`secret/mycloud/*` through its own. Within `secret/tenants/*`, the admission policy `tenant-external-secrets`
(`deploy/platform/tenant-policies`) keeps each tenant on its own path.

Vault side (policies, roles): `infra/ansible/roles/vault_config`. Both stores log in with ESO's ServiceAccount
and the audience `https://kubernetes.default.svc.cluster.local`.