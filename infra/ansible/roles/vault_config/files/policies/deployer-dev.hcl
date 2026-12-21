# deployer-dev: the dev deployer writes tenant secrets and can never read a value back.
# data: create and merge (patch) values. metadata: see versions and stored names, set them,
# and delete an app's entry with all versions. Only under tenants/dev/.
path "secret/data/tenants/dev/*"     { capabilities = ["create", "update", "patch"] }
path "secret/metadata/tenants/dev/*" { capabilities = ["read", "create", "update", "delete"] }
