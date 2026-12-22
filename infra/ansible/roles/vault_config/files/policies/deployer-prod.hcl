# deployer-prod: the prod deployer writes tenant secrets and can never read a value back (M7 PR 7b).
# Same rights as deployer-dev, only under tenants/prod/.
path "secret/data/tenants/prod/*"     { capabilities = ["create", "update", "patch"] }
path "secret/metadata/tenants/prod/*" { capabilities = ["read", "create", "update", "delete"] }
