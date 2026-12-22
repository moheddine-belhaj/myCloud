# defaults

| File | What it does |
|------|--------------|
| `main.yml` | Default values: `vault_config_admin_user` (your login), `vault_config_kv_path` (`secret`), `vault_config_policies` (`admin`, `eso`, `eso-tenants`, `deployer-dev`, `deployer-prod`, `snapshot`), k3s API address and kubectl context, `vault_config_k8s_audience` (the k3s API's default audience, for every role), and `vault_config_k8s_roles`: one entry per Kubernetes auth role (`eso`, `eso-tenants`, `deployer-dev`, `deployer-prod`) with its ServiceAccount, policy and token TTL. |
