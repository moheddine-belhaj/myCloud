# Tenants (M6)

Tenant apps run in namespaces `t-<user>-<app>`. Design: `Milestones/15-m6-tenant-runtime.md`.
Files: `deploy/charts/tenant-base/`, `deploy/platform/tenant-policies/`, `deploy/argocd/tenants.yaml`.

## 1. PID limit per pod (once per node, before the merge)

Without it, a fork bomb in one pod can use every process ID of the node. k3s passes the limit to the kubelet.

On **cp1** and on **worker1**, add the argument to `/etc/rancher/k3s/config.yaml` (create the file if it
doesn't exist; if `kubelet-arg` is already there, add the line to its list):

```yaml
kubelet-arg:
  - "pod-max-pids=4096"
```

Restart k3s, one node at a time (running pods keep running):

```bash
sudo systemctl restart k3s          # on cp1 (server)
sudo systemctl restart k3s-agent    # on worker1 (agent)
```

Check from your machine:

```bash
k get nodes                                                                     # both Ready
k get --raw /api/v1/nodes/cp1/proxy/configz | jq .kubeletconfig.podPidsLimit      # 4096
k get --raw /api/v1/nodes/worker1/proxy/configz | jq .kubeletconfig.podPidsLimit  # 4096
```

## 2. Apply (after the merge)

The policies are a platform app; the projects and the test tenant are in a new file, applied by hand:

```bash
k apply -f deploy/argocd/platform.yaml          # adds the app tenant-policies
k apply -f deploy/argocd/tenants.yaml           # projects tenant-system, tenants + test tenant
k -n argocd get application tenant-policies base-mohedine-demo   # Synced, Healthy
k get validatingadmissionpolicy,validatingadmissionpolicybinding | grep tenant
k get ns t-mohedine-demo --show-labels          # mycloud.dev/tenant=true, pod-security ...=restricted
k -n t-mohedine-demo get resourcequota,limitrange,networkpolicy,middleware
```

## 3. Tests

All commands run against the test tenant `t-mohedine-demo`. Each refusal names the layer that refused.

### Must be refused

```bash
# Pod Security restricted
k -n t-mohedine-demo run priv --image=docker.io/library/node:24-slim --privileged -- sleep 60
# → forbidden: violates PodSecurity "restricted:latest"

# Admission policy: image not on the list
k -n t-mohedine-demo run other --image=docker.io/library/nginx:latest
# → denied request: ValidatingAdmissionPolicy 'tenant-allowed-images' ... image not allowed in a tenant namespace

# Admission policy + quota: a Service that opens a port on every node
k -n t-mohedine-demo create service loadbalancer lb --tcp=80:80
# → denied request: ValidatingAdmissionPolicy 'tenant-cluster-ip-only' ... only ClusterIP Services

# Admission policy: externalIPs
k -n t-mohedine-demo apply -f - <<'EOF'
apiVersion: v1
kind: Service
metadata: { name: ext }
spec:
  ports: [{ port: 80 }]
  externalIPs: ["1.2.3.4"]
EOF
# → denied request: ... externalIPs are not allowed in a tenant namespace
```

The memory test needs a pod that passes Pod Security, so it comes with the network test pod below.

### Network: a test pod

A pod that passes every rule (official Node.js image, non-root, read-only, no service-account token):

```bash
k -n t-mohedine-demo apply -f - <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: np-test
spec:
  automountServiceAccountToken: false
  securityContext:
    runAsNonRoot: true
    runAsUser: 1000
    seccompProfile: { type: RuntimeDefault }
  containers:
    - name: test
      image: docker.io/library/node:24-slim
      command: ["sleep", "3600"]
      securityContext:
        allowPrivilegeEscalation: false
        readOnlyRootFilesystem: true
        capabilities: { drop: [ALL] }
EOF
k -n t-mohedine-demo wait --for=condition=Ready pod/np-test --timeout=120s
k -n t-mohedine-demo get pod np-test -o jsonpath='{.spec.containers[0].resources}'; echo   # LimitRange defaults
```

TCP connections from inside the pod (5 s timeout each); `open` must match the expected column:

```bash
k -n t-mohedine-demo exec -i np-test -- node - <<'EOF'
const net = require("net");
const tests = [
  ["internet, HTTPS",            "registry.npmjs.org",                   443,  true],
  ["internet, HTTP",             "example.com",                          80,   true],
  ["internet, SMTP",             "smtp.gmail.com",                       25,   false],
  ["home router",                "192.168.2.1",                          80,   false],
  ["Kubernetes API on cp1",      "192.168.2.151",                        6443, false],
  ["Kubernetes API Service",     "10.43.0.1",                            443,  false],
  ["auth in mycloud-prod",       "auth.mycloud-prod.svc.cluster.local",  8080, false],
  ["Postgres in mycloud-prod",   "db-rw.mycloud-prod.svc.cluster.local", 5432, false],
  ["Tailscale range",            "100.100.100.100",                      53,   false],
  ["cloud metadata",             "169.254.169.254",                      80,   false],
];
const probe = ([name, host, port, want]) => new Promise((done) => {
  const s = net.connect({ host, port, timeout: 5000 });
  const end = (open) => { s.destroy(); done(`${open === want ? "✅" : "❌"} ${name.padEnd(26)} ${host}:${port}  open=${open}  expected=${want}`); };
  s.on("connect", () => end(true)).on("timeout", () => end(false)).on("error", () => end(false));
});
Promise.all(tests.map(probe)).then((lines) => console.log(lines.join("\n")));
EOF
```

Every line must start with ✅. DNS works (names resolve), but the connections themselves are blocked.

Memory above the per-container maximum (512 Mi):

```bash
k -n t-mohedine-demo run big --image=docker.io/library/node:24-slim \
  --overrides='{"spec":{"securityContext":{"runAsNonRoot":true,"runAsUser":1000,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"big","image":"docker.io/library/node:24-slim","command":["sleep","60"],"resources":{"limits":{"memory":"1Gi"}},"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}'
# → forbidden: maximum memory usage per Container is 512Mi, but limit is 1Gi
```

Clean up: `k -n t-mohedine-demo delete pod np-test`.

## 4. Common problems

| Symptom | Cause | Fix |
|---|---|---|
| Application `base-mohedine-demo`: `resource :Namespace is not permitted in project tenant-system` | Projects not applied, or an old version | `k apply -f deploy/argocd/tenants.yaml` |
| Application in project `tenants` refused with `... is not permitted in project tenants` | The chart created a kind not on the project's list | Intended: add the kind to `tenants` only if a tenant app really needs it |
| `failed calling ... ValidatingAdmissionPolicy` or a policy not applied | The Kubernetes version lacks `admissionregistration.k8s.io/v1` VAP | k3s ≥ 1.30 has it; `k api-resources \| grep validatingadmissionpolicies` |
| Allowed pod still refused with `must specify ephemeral-storage` / `memory` | The quota counts it and the pod sets nothing | The LimitRange sets defaults; check `k -n <ns> get limitrange tenant -o yaml` |
| A test expected closed shows `open=true` | NetworkPolicies not enforced, or a range missing | k3s enforces them inside the k3s process (no pod): `sudo journalctl -u k3s \| grep -i netpol`, and k3s must not run with `--disable-network-policy`; then `k -n <ns> get networkpolicy allow-internet -o yaml` |
| `registry.npmjs.org` blocked | DNS or egress rule | `k -n <ns> exec np-test -- node -e "require('dns').lookup('registry.npmjs.org',console.log)"`; check `allow-dns` |
| Node lost after the k3s restart | Typo in `config.yaml` | `sudo journalctl -u k3s -n 50` (or `k3s-agent`), fix the YAML, restart |

## 5. Tenant app and wildcard hostname (PR 2)

### Once, in Cloudflare: one route for every tenant app

Cloudflare One → **Networks** → **Connectors** → **Cloudflare Tunnels** → your tunnel → **Edit** →
**Published application routes** → **Add a published application route**:

| Field | Value |
|---|---|
| Subdomain | `*` |
| Domain | `mohedine.dev` |
| Service | `HTTP`, `traefik.kube-system.svc.cluster.local` (same as the other routes) |

Cloudflare creates the DNS record `*.mohedine.dev` (proxied CNAME to the tunnel). Names that have their own record
(`cloud`, `grafana`, …) keep it, and their Access applications still apply. All routes go to the same Traefik, so
the order of the routes doesn't matter. While testing, tenant apps stay behind Cloudflare Access: section 7.

```bash
nslookup demo-mohedine.mohedine.dev        # Cloudflare addresses
```

### After the merge

```bash
k apply -f deploy/argocd/tenants.yaml                       # adds app-mohedine-demo
k -n argocd get application base-mohedine-demo app-mohedine-demo
k -n t-mohedine-demo get pods -w                            # Init:0/1 → PodInitializing → Running
k -n t-mohedine-demo logs deploy/web -c build               # "commit <sha> of https://github.com/..." + npm output
k -n t-mohedine-demo logs deploy/web -c web                 # {"level":"INFO","msg":"listening","port":3000,...}
```

| Check | Command | Expect |
|---|---|---|
| Page | `curl -s https://demo-mohedine.mohedine.dev \| grep -o '<h1>.*</h1>'` | `<h1>Hello from MyCloud</h1>` |
| Health | `curl -s https://demo-mohedine.mohedine.dev/healthz` | `{"status":"ok"}` |
| Rate limit | `for i in $(seq 100); do curl -s -o /dev/null -w '%{http_code}\n' https://demo-mohedine.mohedine.dev/healthz & done; wait` piped to `sort \| uniq -c` | mostly `200`, some `429` |
| Unknown app | `curl -s -o /dev/null -w '%{http_code}\n' https://nothing-mohedine.mohedine.dev` | `404` (Traefik: no Ingress for it) |
| Other hosts | `curl -sI https://grafana.mohedine.dev \| grep -i location` | still `*.cloudflareaccess.com` |
| Redeploy | `k -n t-mohedine-demo rollout restart deploy/web`, then the build log again | the latest commit of `main` |
| Hardened | `k -n t-mohedine-demo get pod -l mycloud.dev/component=web -o jsonpath='{.items[0].spec.automountServiceAccountToken}'` | `false` |

| Symptom | Cause | Fix |
|---|---|---|
| Application `app-mohedine-demo` retries: `namespaces "t-mohedine-demo" not found` | `base-mohedine-demo` not synced yet | Wait; it retries for about 5 minutes |
| Pod `Init:Error`, build log `Could not resolve host` or a timeout | DNS or egress blocked | `k -n t-mohedine-demo get networkpolicy`; run the network test of section 3 |
| Build log `Remote branch ... not found` | `source.ref` doesn't exist | Fix the branch or tag in the Application |
| Build log `npm ERR! ... ENOSPC` or the pod is evicted | `node_modules` bigger than the 768 Mi emptyDir | A smaller app, or raise `sizeLimit` and the quota together |
| Init container `OOMKilled` | `npm ci` or the build needs more than 512 Mi | Same: the build limit and the quota go together |
| `web` CrashLoopBackOff, startup probe failed | The app doesn't listen on `PORT`, or crashes | `k -n t-mohedine-demo logs deploy/web -c web --previous` |
| Pod refused: `image not allowed in a tenant namespace` | An image outside the allow-list | Only the chart's `node:*-bookworm(-slim)` images; check the chart version Argo CD uses |
| Cloudflare error 1033 on a tenant host | Wildcard route missing | The route above |
| Traefik 404 for the demo host | Ingress missing or wrong host | `k -n t-mohedine-demo get ingress web` |

## 6. Postgres block and the wire (PR 3)

After the merge, apply the Applications again: their values (database, wire, revision 2) live in
`deploy/argocd/tenants.yaml`, which Argo CD doesn't watch. The charts themselves come from `main`.

```bash
k apply -f deploy/argocd/tenants.yaml
```

```bash
k -n t-mohedine-demo get cluster db                    # STATUS "Cluster in healthy state", READY 1
k -n t-mohedine-demo get pods                          # db-1 Running, web-… Running (web may wait for quota once)
k -n t-mohedine-demo get networkpolicy                 # + allow-db-apiserver, allow-cnpg-operator, wire-web-db-*
k -n t-mohedine-demo get secret db-app                 # created by CNPG
k -n t-mohedine-demo exec deploy/web -c web -- node -e "console.log(new URL(process.env.DATABASE_URL).host)"   # db-rw.t-mohedine-demo:5432
```

`DATABASE_URL` holds the password: print only its host, as above.

| Test | How | Expect |
|---|---|---|
| Counter | open `https://demo-mohedine.mohedine.dev` twice | `Visit #1`, then `Visit #2` |
| Data survives | `k -n t-mohedine-demo delete pod db-1`, wait for Ready, open the page | the count continues |
| Not wired = no path | the `np-test` pod of section 3, then `k -n t-mohedine-demo exec -i np-test -- node -e "require('net').connect(5432,'db-rw').on('connect',()=>console.log('open')).on('error',e=>console.log(e.code)).setTimeout(5000,()=>{console.log('blocked');process.exit()})"` | `blocked` |
| Other namespaces | the same from a pod in `mycloud-dev` to `db-rw.t-mohedine-demo` | `blocked` |
| Unwire | set `wire: false` in `app-mohedine-demo`, sync | page: `No database wired`; `wire-web-db-*` gone |
| Ratio | `k -n t-mohedine-demo describe limitrange tenant` | `Max Limit/Request Ratio` memory `4` |

| Symptom | Cause | Fix |
|---|---|---|
| `db-1` stuck, instance manager logs `dial tcp 10.43.0.1:443: i/o timeout` | Database pods can't reach the API | `k -n t-mohedine-demo get networkpolicy allow-db-apiserver -o yaml`; cp1's IP in `tenant-base` values |
| Cluster `db` "Setting up primary", operator logs `connection refused :8000` | Operator can't reach the pod | `allow-cnpg-operator`; operator namespace `cnpg-system` |
| `db-1` refused: `maximum memory usage per Container` or `memory max limit to request ratio` | Resources outside the LimitRange | The chart's 128/256 Mi fit; check a changed chart |
| web `CreateContainerConfigError: secret "db-app" not found` | CNPG hasn't created the Secret yet | Wait for the Cluster; it resolves itself |
| web Pending: `exceeded quota` | First start: build + db + CNPG init job together | Wait for the init job to finish |
| Page: `Database not reachable (ETIMEDOUT)` | The wire is missing | `database.wire: true`; `k -n t-mohedine-demo get networkpolicy \| grep wire` |
| Image refused for the db pod | A CNPG image outside the allow-list | Only `ghcr.io/cloudnative-pg/*` passes `tenant-allowed-images` |
| `db-1-initdb-…` `ImagePullBackOff`, event `not found` | The pinned Postgres tag isn't published (yet) | Check on a node: `sudo k3s crictl pull ghcr.io/cloudnative-pg/postgresql:<tag>`; fix the tag in `tenant-app/templates/_helpers.tpl`, then `k -n <ns> delete cluster db` (no data yet) so CNPG starts over with the new image |

## 7. Testing phase: tenant apps behind Cloudflare Access

Until tenant apps go public (M9), every `*.mohedine.dev` host asks for a login. The most specific Access
application wins, so explicit hosts keep their own rules:

| Hostname | Access application | Result |
|---|---|---|
| `cloud-dev`, `cloud-qa`, `grafana` | their own (email policy) | unchanged |
| `cloud.mohedine.dev` | `MyCloud prod (public)`: **Bypass**, Everyone | public |
| `*.mohedine.dev` | `Tenant apps (testing)`: email policy + Service Auth | login |
| `mohedine.dev` | none (a wildcard doesn't cover the apex) | public |

Order when setting it up: the Bypass application for `cloud` first, then `*`, then the wildcard tunnel route.

`curl` can't log in by email: use a **service token** (Zero Trust → Access controls → Service credentials →
Service Tokens; add a policy *Service Auth* with that token to `Tenant apps (testing)`):

```bash
read -rs CF_ID; read -rs CF_SECRET
curl -s -H "CF-Access-Client-Id: $CF_ID" -H "CF-Access-Client-Secret: $CF_SECRET" https://demo-mohedine.mohedine.dev/healthz
```

Going public: delete `Tenant apps (testing)`; the Bypass application for `cloud` can stay.
