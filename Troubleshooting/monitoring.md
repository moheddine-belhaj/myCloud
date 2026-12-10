# Monitoring (M5 PR 1)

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

Grafana: open `https://grafana.mohedine.dev` → Cloudflare Access → Grafana login
(`vault kv get -field=admin-user secret/platform/grafana`, then `-field=admin-password`, copied, not shown on screen).
Dashboards to check: *Node Exporter / Nodes*, *Kubernetes / Compute Resources / Cluster*, *CoreDNS*.

## 5. Common problems

| Symptom | Cause | Fix |
|---|---|---|
| App `monitoring` fails with `metadata.annotations: Too long` | CRDs applied client-side | `ServerSideApply=true` must be in the app's `syncOptions`; re-apply `platform.yaml` |
| Grafana pod `CreateContainerConfigError` | Secret `grafana-admin` not there yet | `k -n monitoring describe externalsecret grafana-admin`: wrong Vault path or keys, or `monitoring` missing in the ClusterSecretStore `conditions` (app `secret-store` not synced) |
| Pods not created, events say `violates PodSecurity "restricted"` | A chart pod without a restricted security context | `k -n monitoring get events \| grep -i podsecurity`; node-exporter belongs in `monitoring-node` (`prometheus-node-exporter.namespaceOverride`) |
| `prometheus-kps-0` Pending | Node name isn't `worker1`, or the volume can't be created | `k -n monitoring describe pod prometheus-kps-0`; fix `nodeSelector` in the values |
| Prometheus `OOMKilled` | More series than expected | Check `prometheus_tsdb_head_series` and the top metrics (`topk(10, count by (__name__)({__name__=~".+"}))`), drop what is unused or raise the 900 Mi limit |
| Cloudflare error 1033 or 404 on `grafana.mohedine.dev` | Public hostname missing, or the Ingress isn't there | Step 2; `k -n monitoring get ingress` |
| API server dashboard: latency panels empty | Histograms dropped on purpose | Expected (see the milestone) |
| No metrics from auth, api, Redis or Postgres | Not scraped yet, and the app namespaces deny all ingress | PR 2 adds ServiceMonitors and NetworkPolicies for scraping |
