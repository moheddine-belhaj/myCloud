# roles/vault_config

Configures Vault itself (not the server) through its API. Runs on **this machine** with the `vault` CLI
and your current login (`vault login`). Every step reads the current state first and writes only when it
differs, so re-running changes nothing.

What it sets up: file audit device, KV v2 engine, policies, `userpass` + `kubernetes` auth, your admin
login, and the roles the cluster logs in with: External Secrets Operator (`eso` for platform secrets,
`eso-tenants` for tenant secrets) and the deployers (`deployer-dev`, `deployer-prod`: write tenant secrets, M7 PR 4b/7b).

| Folder | What it holds |
|--------|---------------|
| `defaults/` | Variables: admin user name, KV path, policy list, k3s API address, ESO identity. |
| `files/` | Static files the role reads (the policy HCL files). |
| `tasks/` | The configuration steps, in order. |
