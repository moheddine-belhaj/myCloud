# vault

A minimal Vault client for the deployer (M7 PR 4b): it logs in with the pod's ServiceAccount and writes tenant
secrets into the KV v2 engine. About 200 lines instead of Vault's Go SDK, for the same reason as `internal/kube`:
four calls don't need the SDK's dependencies.

| | |
|---|---|
| Login | `POST /v1/auth/kubernetes/login` with role `VAULT_ROLE` and the ServiceAccount token (read fresh each time). The Vault token is kept until a minute before it expires; a `403` makes the client log in once more and retry |
| `Metadata(path)` | `GET secret/metadata/<path>`: current version and the stored names (custom metadata `secrets`). **No values**: the policy doesn't allow reading data |
| `Write(path, values, exists)` | new entry: `POST secret/data/<path>`; existing one: `PATCH` (JSON merge), so names not sent keep their stored value. Returns the new version |
| `SetNames(path, names, maxVersions)` | `POST secret/metadata/<path>`: records the stored names and keeps 5 versions |
| `Destroy(path)` | `DELETE secret/metadata/<path>`: every version and the metadata; a missing entry is fine |
| `Error` | a non-2xx answer: HTTP code and Vault's error list. Never contains the request body, so never a value |

## Why the deployer can't read values

The policy `deployer-<env>` (`infra/ansible/roles/vault_config/files/policies/`) allows `create`, `update` and
`patch` on `secret/data/tenants/<env>/*` and only metadata operations otherwise. So a bug or a leaked deployer
token can overwrite a tenant's secrets but never show them. To know whether a secret was stored before, the
deployer reads the names it recorded in the metadata, not the values.

Only External Secrets Operator reads values, through the store `vault-tenants` (role `eso-tenants`, read-only on
`secret/data/tenants/*`), into each tenant's namespace.
