# 15 · M6: Tenant runtime

Goal: one tenant app runs **by hand** (no provisioner, no UI yet): a Node.js app built from a public Git repo,
with its own Postgres, on its own subdomain, and provably locked inside its namespace. The riskiest part of a
deployment platform on a home network is running other people's code; it is built and tested before anything else.

```mermaid
flowchart LR
  U[Internet] --> CF[Cloudflare<br/>*.mohedine.dev] --> T[Traefik<br/>rate limit]
  subgraph ns[namespace t-user-app · restricted · quota]
    APP[Node.js app<br/>code from Git] -->|wire: NetworkPolicy + DATABASE_URL| DB[(Postgres<br/>CNPG)]
  end
  T --> APP
  APP -->|TCP 80/443 only| NET[public internet]
  APP -. blocked .-> LAN[home LAN, Tailscale, nodes,<br/>other tenants, platform]
```

| PR | What |
|---|---|
| 1 | Guardrails: chart `tenant-base`, Argo CD projects `tenant-system` and `tenants`, admission policies, pod PID limit |
| 2 | Chart `tenant-app` (Node.js from Git), wildcard tunnel route, demo app |
| 3 | Postgres block (CNPG) and the wire |
| 4 | Isolation test suite, docs, M6 closed |

## PR 1: guardrails ✅

1. **Chart `tenant-base`** (`deploy/charts/tenant-base`), one release per tenant app, in Argo CD project `tenant-system`:
   namespace `t-<user>-<app>` with Pod Security `restricted`, ResourceQuota (CPU, memory, ephemeral storage,
   1 volume ≤ 2 GiB, no NodePort or LoadBalancer Services), LimitRange, default-deny NetworkPolicies opening only
   DNS, the public internet on TCP 80/443 and Traefik → web pods, and a Traefik rate-limit Middleware.
2. **Two Argo CD projects** (`deploy/argocd/tenants.yaml`): `tenant-system` may create the namespace and its
   guardrails; `tenants` may only create Deployments, Services, ConfigMaps, Ingresses, NetworkPolicies (wires),
   CNPG Clusters and ExternalSecrets, all in `t-*`. The tenant's workload can never change its own quota or
   firewall, and nothing cluster-wide.
3. **ValidatingAdmissionPolicies** (`deploy/platform/tenant-policies`), CEL checked by the API server, no extra
   controller: only images `docker.io/library/node:*` and `ghcr.io/cloudnative-pg/*`; only ClusterIP Services,
   no `externalIPs` (CVE-2020-8554).
4. **PID limit per pod** on both nodes (`pod-max-pids=4096`, k3s kubelet argument): a fork bomb stays inside its pod.
5. **Names checked in the chart**: `values.schema.json` rejects bad and reserved users and apps, any other Pod
   Security level, other egress ports, a shorter list of blocked ranges. CI tries those values and fails if one passes.
6. **Test tenant** `t-mohedine-demo` (Application `base-mohedine-demo`): guardrails only, used for the tests below
   and by PR 2.

| Layer | Stops |
|---|---|
| Argo CD project `tenants` | the workload creating cluster objects, quotas, policies, roles |
| Pod Security `restricted` | privileged pods, root, host paths, host network, added capabilities |
| ValidatingAdmissionPolicy | other images, NodePort / LoadBalancer / ExternalName Services, `externalIPs` |
| ResourceQuota + LimitRange | one tenant using up CPU, memory, disk, volumes, Services |
| NetworkPolicies | reaching the LAN, nodes, Kubernetes API, Tailscale, other tenants, the platform; SMTP and SSH out |
| `pod-max-pids` | a fork bomb freezing a node |

Done when: Application `base-mohedine-demo` and `tenant-policies` are Synced and Healthy, and every test in
`Troubleshooting/tenants.md` section 3 gives the expected result (privileged pod, other image, LoadBalancer,
`externalIPs`, too much memory refused; internet on 443 allowed; LAN, cp1:6443, `10.43.0.1`, `auth.mycloud-prod`,
Tailscale and SMTP blocked).

## PR 2: tenant app from Git, on its own subdomain ✅

```mermaid
sequenceDiagram
  participant A as Argo CD
  participant K as Kubernetes
  participant B as init container build
  participant W as container web
  participant U as Visitor
  A->>K: Deployment, Service, Ingress (chart tenant-app, project tenants)
  K->>B: start (node:24-bookworm, user 1000, read-only root)
  B->>B: git clone --sparse (only source.path), npm ci, npm run build
  B-->>K: done
  K->>W: start npm run start (node:24-bookworm-slim), PORT=3000
  U->>W: https://demo-mohedine.mohedine.dev → Cloudflare *.mohedine.dev → Traefik (rate limit)
```

1. **Chart `tenant-app`** (`deploy/charts/tenant-app`): a Node.js service built from a public Git repo when the pod
   starts. An init container clones the repo (only `source.path`, sparse checkout) and runs `npm ci` plus an
   optional build script; the app runs from the same emptyDir with the slim image. No image is built in the cluster.
2. **Images fixed in the chart**: `runtime: "22"` or `"24"` maps to `node:22.24.0` / `node:24.24.0`
   (`-bookworm` to build, `-bookworm-slim` to run). Node.js 20 left support in April 2026.
3. **Pod locked down**: non-root, read-only root filesystem, no capabilities, no service-account token, no service
   links, two size-limited emptyDirs; sized so the database of PR 3 still fits in the quota.
4. **Values checked**: repo only `https://` on github.com, gitlab.com or codeberg.org; ref, path and script names
   can't inject a shell command or a git option; env names can't override `PORT`, `PATH`, npm settings. CI tries 13
   bad values and fails if one passes.
5. **Ingress** `<app>-<user>.mohedine.dev` with the tenant's rate limit (20 requests/s per client IP, burst 40).
6. **Cloudflare**: one wildcard tunnel route `*.mohedine.dev` → Traefik; every tenant app works without a new route.
   Existing hosts keep their own DNS record and Access application.
7. **Demo app** `examples/demo-node-app` (standard library only, tested with `node --test` in CI), deployed as
   Application `app-mohedine-demo`.

Done when: `https://demo-mohedine.mohedine.dev` shows the demo page; the build log names the commit; a rollout
restart deploys the latest commit; a burst of requests gets `429`; an unknown `*.mohedine.dev` name gets Traefik's
404; `grafana.mohedine.dev` still asks for Cloudflare Access.

## PR 3: Postgres block and the wire ✅

```mermaid
flowchart LR
  subgraph ns[t-mohedine-demo]
    W[web<br/>DATABASE_URL from Secret db-app] -->|wire: 5432 only| DB[(db<br/>CNPG, 1 instance, 1 GiB)]
  end
  OP[CNPG operator<br/>cnpg-system] -->|8000 status| DB
  DB -->|443 / 6443 only| API[Kubernetes API]
  X[other pods, other tenants, platform] -. blocked .-> DB
```

1. **Postgres block** in `tenant-app` (`database.enabled`): a CNPG Cluster `db` with one instance, 1 GiB, 128/256 Mi,
   no superuser; `database.version` `"17"` or `"18"` maps to an exact CNPG `minimal` image in the chart.
2. **The wire** (`database.wire`): two NetworkPolicies (web may connect to db on 5432; db accepts 5432 only from web)
   and `DATABASE_URL` from the Secret `db-app` that CNPG generates. No password in Git, values or Vault.
3. **Platform openings in `tenant-base`**, only for pods with `cnpg.io/cluster`: out to the Kubernetes API (the instance
   manager needs it) and in from the operator on port 8000. They live in the platform chart, so a tenant value can't
   widen the only path to the API.
4. **Memory ratio** in the LimitRange: a memory limit may be at most 4× the request (the charts use 2×), so the nodes
   can't be overcommitted by a spec that asks for little and uses a lot.
5. **Database data is never pruned** (`Prune=false`); it goes with the tenant's namespace.
6. **Demo app**: the `pg` driver and a visitor counter (`visits` table); it reports a missing or unreachable database
   instead of crashing, and survives Postgres restarts (an idle-connection error used to stop the process).
7. **Testing phase**: tenant apps sit behind Cloudflare Access (`*.mohedine.dev`) until M9; `cloud.mohedine.dev`
   keeps a Bypass application (`Troubleshooting/tenants.md`, section 7).

Done when: the demo page counts visits; the count survives deleting the database pod; `np-test` (not wired) and a pod
in `mycloud-dev` can't reach `db-rw:5432`; `wire: false` removes `DATABASE_URL` and the path; the Cluster `db` is healthy.

Fix after the merge: the pinned Postgres tags `18.6` / `17.11` (the newer ones weren't published), and the
node-wide GHCR login removed from k3s (it broke every public ghcr.io pull with `403`; section 6 of the
troubleshooting doc).

## PR 4: isolation test suite ✅

```mermaid
flowchart LR
  subgraph probe[t-mohedine-probe · created by the script]
    R[runner]
  end
  subgraph demo[t-mohedine-demo]
    W[web] -->|wire| D[(db)]
  end
  R -->|443| NET[npm, GitHub]
  R -. blocked .-> W & D
  R -. blocked .-> P[platform, monitoring, Argo CD,<br/>LAN, nodes, API, Tailscale]
  W -. blocked .-> R
  W -. blocked .-> API[Kubernetes API]
```

1. **`scripts/tenant-isolation-test.sh`**: creates a throwaway second tenant with the real `tenant-base` chart,
   runs 23 network checks (from that tenant and from the demo's wired `web` container) and 9 admission checks
   (server-side dry run), prints a ✅/❌ table, cleans up and exits non-zero on any failure. One command replaces
   the manual tests of PRs 1–3.
2. **CI**: `shellcheck` on `scripts/*.sh`.
3. **Docs**: how to run and read the suite, tenants and environments (no copies on promotion; the M7 naming rule
   and chart release tags), the node-wide registry login problem.
4. **Roadmap with microservices and gRPC**: [docs/roadmap.md](../docs/roadmap.md) for M7–M12.

Done when: `scripts/tenant-isolation-test.sh` ends with `32 checks, 0 failed`, and the probe namespace is gone
afterwards.

## Outcome

One tenant app runs end to end without any platform code: built from Git, with its own Postgres, on its own
subdomain, locked in by six independent layers, and the lock is checked by one script. M7 automates what is
done here by hand: the deployer creates exactly these two Applications per app.

Setup and checks: [Troubleshooting/tenants.md](../Troubleshooting/tenants.md).
