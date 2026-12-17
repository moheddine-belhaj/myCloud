# tenant-policies

Admission rules for tenant namespaces (M6), Argo CD app `tenant-policies` (project `platform`).
They are `ValidatingAdmissionPolicy` objects: the API server itself checks every request with a
CEL expression, so no extra controller (Kyverno, Gatekeeper) runs and nothing can be bypassed by
a bug in a tenant chart or in the provisioner.

Every policy is bound to namespaces with the label `mycloud.dev/tenant=true`, which only the
`tenant-base` chart sets.

| Policy | Refuses | Why |
|---|---|---|
| `tenant-allowed-images` | a Pod with any container, init container or ephemeral container whose image doesn't start with `docker.io/library/node:` or `ghcr.io/cloudnative-pg/` | Only official Node.js and CloudNativePG images run. The full name is required: `node:24` is refused, so a look-alike or another registry can't slip through |
| `tenant-cluster-ip-only` | a Service of type `NodePort`, `LoadBalancer` or `ExternalName`, or with `externalIPs` | k3s' ServiceLB opens a port on every node for a `LoadBalancer`; `externalIPs` can capture traffic for other addresses (CVE-2020-8554) |

Pod Security `restricted` (set on the namespace) already refuses privileged pods, host paths, host
network and ports, root users and added capabilities. The quota already counts NodePort and
LoadBalancer Services as 0; the policy gives a clear message and also covers `externalIPs`.

Test (needs a tenant namespace, for example `t-mohedine-demo`): `Troubleshooting/tenants.md`.
