# policies

Vault ACL policies. The task writes each file listed in `vault_config_policies` as a policy with the same name,
and rewrites it when the file changes.

| File | Who uses it | What it allows |
|------|-------------|----------------|
| `admin.hcl` | You (userpass login), replaces the root token | Manage audit devices, auth methods, secrets engines, policies, leases; full access to `secret/*`; take and restore Raft snapshots. |
| `eso.hcl` | External Secrets Operator in the cluster, store `vault` | **Read only** on `secret/data/mycloud/*` and `secret/data/platform/*`. |
| `eso-tenants.hcl` | External Secrets Operator, store `vault-tenants` (M7 PR 4b) | **Read only** on `secret/data/tenants/*`, nothing of the platform. |
| `deployer-dev.hcl` | The dev deployer (M7 PR 4b) | Write (`create`, `update`, `patch`) on `secret/data/tenants/dev/*`, metadata (`read`, `create`, `update`, `delete`) on `secret/metadata/tenants/dev/*`. **No read of data**: it can store and delete a tenant's secrets but never see them. prod has its own, `deployer-prod.hcl` (M7 PR 7b). |
| `deployer-prod.hcl` | The prod deployer (M7 PR 7b) | The same as `deployer-dev.hcl`, under `secret/data/tenants/prod/*` and `secret/metadata/tenants/prod/*`. |
| `snapshot.hcl` | The daily backup job on the VPS | Only `read` on `sys/storage/raft/snapshot` (save a snapshot, nothing else). |
