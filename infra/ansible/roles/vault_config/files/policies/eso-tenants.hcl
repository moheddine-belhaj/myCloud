# eso-tenants: External Secrets Operator for tenant apps (ClusterSecretStore vault-tenants).
# Read only, and only tenant secrets: the platform's secret/mycloud/* stays out of reach.
path "secret/data/tenants/*" { capabilities = ["read"] }
