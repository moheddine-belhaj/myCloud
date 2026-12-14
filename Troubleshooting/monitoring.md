# Monitoring (M5)

kube-prometheus-stack in namespaces `monitoring` and `monitoring-node`, Argo CD app `monitoring`.
Design: `Milestones/14-m5-monitoring.md`. Files: `deploy/platform/monitoring/`.

## 1. Grafana admin login in Vault (once, before the merge)

The password is generated and piped into Vault, never printed:

```bash
export VAULT_ADDR=https://vault.mohedine.dev:8200
vault login
openssl rand -base64 24 | tr -d '\n' | vault kv put secret/platform/grafana admin-user=<your-name> admin-password=-
vault kv get -format=json secret/platform/grafana | jq '.data.data | keys'   # ["admin-password","admin-user"]
```

No Vault policy change: the `eso` policy already reads `secret/data/platform/*`.

## 2. Cloudflare (once, before the merge)

Access first, so the hostname is never public without it:

1. Zero Trust → Access → Applications → Add → Self-hosted: `grafana.mohedine.dev`, the same policy as `cloud-dev` (your email).
2. Networks → Tunnels → your tunnel → Public hostnames → Add: `grafana.mohedine.dev`, type HTTP, the same Traefik service URL as the `cloud-dev` entry.

## 3. Apply the platform apps (once, after the merge)

`platform.yaml` is not watched by Argo CD; it is applied by hand:

```bash
k get nodes                                          # the Prometheus node selector expects "worker1"
k apply -f deploy/argocd/platform.yaml
k -n argocd get application monitoring secret-store  # Synced, Healthy (first sync takes 2–3 min)
```

## 4. Check the deployment

```bash
k -n monitoring get externalsecret grafana-admin     # SecretSynced, True
k -n monitoring get pods -o wide                     # prometheus-kps-0 on worker1
k -n monitoring-node get pods -o wide                # one node-exporter per node
k -n monitoring get pvc                              # 8Gi, Bound
k -n monitoring top pods                             # memory per pod, compare with the README table
k -n monitoring-node top pods
```

Prometheus and Alertmanager UIs (no public route, port-forward only):

```bash
k -n monitoring port-forward svc/prometheus-operated 9090   # http://localhost:9090/targets
k -n monitoring port-forward svc/alertmanager-operated 9093 # http://localhost:9093
```

In Prometheus:

| Query | Expect |
|---|---|
| `up == 0` | empty (all targets up) |
| `prometheus_tsdb_head_series` | the number of series; write it down, it is the baseline for tuning |
| `sum by (pod) (container_memory_working_set_bytes{namespace=~"monitoring.*", container!=""})` | close to the requests in the README |
| `prometheus_tsdb_storage_blocks_bytes + prometheus_tsdb_wal_storage_size_bytes` | disk used by Prometheus (the image has no `df`); stays under the 6 GB cap |

Grafana: open `https://grafana.mohedine.dev` → Cloudflare Access → Grafana login
(`vault kv get -field=admin-user secret/platform/grafana`, then `-field=admin-password`, copied, not shown on screen).
Dashboards to check: *Node Exporter / Nodes*, *Kubernetes / Compute Resources / Cluster*, *CoreDNS*.

## 5. Common problems

| Symptom | Cause | Fix |
|---|---|---|
| App `monitoring` fails with `metadata.annotations: Too long` | CRDs applied client-side | `ServerSideApply=true` must be in the app's `syncOptions`; re-apply `platform.yaml` |
| Grafana pod `CreateContainerConfigError` | Secret `grafana-admin` not there yet | `k -n monitoring describe externalsecret grafana-admin`: wrong Vault path or keys, or `monitoring` missing in the ClusterSecretStore `conditions` (app `secret-store` not synced) |
| Pods not created, events say `violates PodSecurity "restricted"` | A chart pod without a restricted security context | `k -n monitoring get events \| grep -i podsecurity`; node-exporter belongs in `monitoring-node` (`prometheus-node-exporter.namespaceOverride`) |
| node-exporter `CrashLoopBackOff`, log `flag 'collector.filesystem…' cannot be repeated` | A flag set in `extraArgs` that the chart already sets in `defaultArgs` | Override such flags in `prometheus-node-exporter.defaultArgs`, never repeat them in `extraArgs` |
| `prometheus-kps-0` Pending | Node name isn't `worker1`, or the volume can't be created | `k -n monitoring describe pod prometheus-kps-0`; fix `nodeSelector` in the values |
| Prometheus `OOMKilled` | More series than expected | Check `prometheus_tsdb_head_series` and the top metrics (`topk(10, count by (__name__)({__name__=~".+"}))`), drop what is unused or raise the 900 Mi limit |
| Cloudflare error 1033 or 404 on `grafana.mohedine.dev` | Public hostname missing, or the Ingress isn't there | Step 2; `k -n monitoring get ingress` |
| API server dashboard: latency panels empty | Histograms dropped on purpose | Expected (see the milestone) |
| No metrics from auth, api, Redis or Postgres | Not scraped yet, and the app namespaces deny all ingress | PR 2 adds ServiceMonitors and NetworkPolicies for scraping |

## 6. Application metrics (PR 2)

Once, before the PR: add the Prometheus client to the module (it updates `go.mod` and `go.sum`):

```bash
cd backend
go get github.com/prometheus/client_golang@v1.25.0
go mod tidy
go test ./...
```

After the merge, CI builds new images and Argo CD deploys them to dev. Check in dev first:

```bash
k -n mycloud-dev get servicemonitor,podmonitor          # auth, api, db
k -n kube-system get podmonitor traefik
k -n cloudflared get podmonitor cloudflared
k -n mycloud-dev get networkpolicy auth api db -o yaml | grep -B2 -A8 prometheus
```

`/metrics` from inside the pod network is blocked on purpose; read it through a port-forward (not the pod network):

```bash
k -n mycloud-dev port-forward deploy/auth 9090:9090
curl -s localhost:9090/metrics | grep '^mycloud_'
```

Prometheus (`k -n monitoring port-forward svc/prometheus-operated 9090`, use another local port if 9090 is busy):

| Query | Expect |
|---|---|
| `up{namespace="mycloud-dev"}` | `auth`, `api`, `db` = 1 |
| `up{job=~".*traefik.*\|.*cloudflared.*"}` | 1 per pod |
| `sum by (route, code) (mycloud_http_requests_total{namespace="mycloud-dev"})` | routes as patterns, never raw IDs |
| `mycloud_auth_login_locked_total` | 0 for each rule until a lockout |

Lockout test (dev): 6 wrong passwords for one account, then the *MyCloud* dashboard → *Login attempts by status* shows five 401 and one 429, *Locked logins by rule* shows `account_ip` once (`auth unlock` clears it, see `rate_limiting.md`).

Still blocked for everyone else:

```bash
k -n default run np-test --rm -it --restart=Never --image=curlimages/curl -- \
  curl -s -m 5 http://auth.mycloud-dev.svc.cluster.local:9090/metrics   # times out: exit 28
```

Then promote dev → qa → prod as usual; qa and prod auth/api targets are down until their images have the metrics listener.

| Symptom | Cause | Fix |
|---|---|---|
| Target `auth` or `api` down with `connection refused` | The pod runs an image older than PR 2 | Expected in qa/prod until promoted; in dev check `k -n mycloud-dev get deploy auth -o jsonpath='{..image}'` |
| Target down with `context deadline exceeded` | NetworkPolicy has no rule for Prometheus | `k -n mycloud-dev describe networkpolicy auth`: the rule must select namespace `monitoring` and pods `app.kubernetes.io/name=prometheus` |
| No `traefik` target | Traefik's container port isn't named `metrics` | `k -n kube-system get pod -l app.kubernetes.io/name=traefik -o jsonpath='{..ports}'` and fix the PodMonitor port |
| Dashboard *MyCloud* missing | ConfigMap not labelled or not synced | `k -n monitoring get cm grafana-dashboard-mycloud --show-labels`; Grafana sidecar logs: `k -n monitoring logs deploy/kps-grafana -c grafana-sc-dashboard` |
| Environment picker empty | No `mycloud_build_info` scraped yet | Check the targets above |
