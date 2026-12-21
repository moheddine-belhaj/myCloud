# tenant-base

The guardrails of one tenant app, owned by the platform (M6). One release per tenant app, in the Argo CD
project `tenant-system`. The tenant's workload (chart `tenant-app`, M6 PR 2) runs in the project `tenants`,
which can't create or change any object of this chart.

```bash
helm template base deploy/charts/tenant-base -f deploy/charts/tenant-base/ci/test-values.yaml
```

## What one release creates

| Object | Name | What it enforces |
|---|---|---|
| Namespace | `t-<user>-<app>`, or `t-<env>-<user>-<app>` with `environment: dev`/`qa` | Pod Security `restricted` (enforce, warn, audit); label `mycloud.dev/tenant=true`, which turns on the admission policies in `deploy/platform/tenant-policies`; labels `mycloud.dev/tenant-user`, `-app`, `-env` (`prod`, `dev`, `qa`; chart 0.3.0), which `tenant-external-secrets` uses to pin the tenant's Vault path |
| ResourceQuota | `tenant` | Whole namespace: CPU and memory requests, memory limits, ephemeral storage, 1 volume of at most 2 GiB, pods, Services (no NodePort, no LoadBalancer), Ingresses, Secrets, ConfigMaps |
| LimitRange | `tenant` | Defaults for containers that set nothing, a maximum per container (1 CPU, 512 Mi, 2 GiB ephemeral storage), and a memory limit at most 4× the request |
| NetworkPolicy | `default-deny` | Every pod: nothing in, nothing out |
| NetworkPolicy | `allow-dns` | Out: CoreDNS in `kube-system`, port 53 |
| NetworkPolicy | `allow-internet` | Out: TCP 80 and 443 to any address **except** private ranges, the home LAN, Tailscale, link-local and loopback |
| NetworkPolicy | `allow-traefik` | In: Traefik → pods labelled `mycloud.dev/expose=true` |
| NetworkPolicy | `allow-db-apiserver` | Out, database pods only (`cnpg.io/cluster`): the Kubernetes API (`10.43.0.1:443`, cp1 `192.168.2.151:6443`), which CNPG's instance manager needs |
| NetworkPolicy | `allow-cnpg-operator` | In, database pods only: the CNPG operator (`cnpg-system`) on the status port 8000 |
| Middleware | `ratelimit` | Traefik token bucket per client IP (`CF-Connecting-IP`) for the tenant's Ingress |
| RoleBinding | `mycloud-deployer-read` | The environment's deployer (`mycloud-<env>/deployer`) may read pods here, nothing else: ClusterRole `mycloud-deployer-tenant-reader`. For `WatchStatus` (chart 0.4.0, M7 PR 5a). Project `tenant-system` allows RoleBindings for this |

Network policies only add permissions: a packet passes if any policy allows it. `default-deny` closes
everything; the others open exactly DNS, the internet, Traefik, and the two openings a database needs.
Wires (web → database, chart `tenant-app`) are the only other opening, and the chart writes them, never the user.

## Why these choices

- **Egress only to the public internet, only TCP 80/443.** `npm ci`, `git clone` and HTTPS APIs work.
  The LAN (`192.168.0.0/16`), the nodes and the Kubernetes API on them, Tailscale (`100.64.0.0/10`: the VPS
  with Vault), other pods and Services (`10.0.0.0/8`) and cloud metadata (`169.254.0.0/16`) are out of reach.
  No port 25, no SSH: a tenant can't send spam or scan from the home IP.
- **Database openings belong to the platform.** The API access of the database pods is the only path from a
  tenant namespace to the Kubernetes API, so it lives here (project `tenant-system`), limited to pods with the
  label `cnpg.io/cluster` and to the two API addresses (schema: `/32` only, ports 443 and 6443). A tenant
  value can't widen it.
- **Memory limit at most 4× the request.** The scheduler reserves the request; the limit is what a pod may
  really use. Bounding the ratio bounds how far the nodes can be overcommitted. The charts use 2×.
- **Ephemeral storage in the quota.** `node_modules` and logs live on the node's disk; without a cap one
  `npm ci` could fill it for every app.
- **Names checked twice.** `values.schema.json` repeats the provisioner's rules (M7): `[a-z][a-z0-9]{2,19}`,
  reserved users (`admin`, `dev`, `qa`, `prod`, …) and apps (`cloud`, `grafana`, `api`, …). The host is
  `<app>-<user>.mohedine.dev`, so a user `dev` with an app `cloud` would collide with `cloud-dev`; both lists
  block that. `environment` is `""` (prod), `dev` or `qa` (chart 0.2.0, M7 PR 4a): the dev and qa deployers
  prefix the namespace, so environments never share a tenant. Since names have no hyphens, `t-<user>-<app>` and
  `t-<env>-<user>-<app>` can't collide either. `podSecurity` can only be `restricted`, `allowedPorts` only 80 and 443, `blockedRanges` can't
  shrink below six entries.

CI renders the chart and also tries values that must fail (`user=admin`, `network.allowedPorts={25}`, …).
