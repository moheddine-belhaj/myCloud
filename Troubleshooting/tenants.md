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
