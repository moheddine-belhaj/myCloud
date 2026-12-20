# platform

Shared cluster components:

- `cloudflared/` – the Cloudflare Tunnel that exposes the app publicly (token from Vault).
- `secret-store/` – the `ClusterSecretStore` that lets External Secrets Operator read Vault.
- `monitoring/` – namespaces, the Grafana admin secret and the values of kube-prometheus-stack (Prometheus,
  Alertmanager, Grafana, node-exporter, kube-state-metrics). See its README.
- `tenant-policies/` – ValidatingAdmissionPolicies for tenant namespaces: allowed images, ClusterIP-only Services (M6). See its README.
- `deployer-access/` – what the deployer may do (M7 PR 4a): a Role on Argo CD Applications in `argocd` and the admission policy `deployer-applications` that keeps it to tenant Applications. See its README.
