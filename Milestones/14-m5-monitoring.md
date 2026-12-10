# 14 · M5: Monitoring

Goal: see what every node, pod and service is doing, keep it for a week and get alerted when something breaks, while using as little of the two 7 GB nodes as possible. Four PRs.

```mermaid
flowchart LR
  subgraph monitoring-node
    NE[node-exporter × 2]
  end
  subgraph monitoring
    P[Prometheus<br/>60 s scrape, 7 d, worker1]
    AM[Alertmanager]
    G[Grafana]
    KSM[kube-state-metrics]
    OP[Prometheus Operator]
  end
  K[kubelet + cAdvisor] --> P
  API[k3s API server] --> P
  DNS[CoreDNS] --> P
  NE --> P
  KSM --> P
  APPS[auth, api, Traefik, CNPG<br/>PR 2] -.-> P
  P --> AM -.->|PR 4| TG[Telegram]
  P --> G
  CF[Cloudflare Access] --> T[Traefik] --> G
  V[(Vault<br/>secret/platform/grafana)] -->|ESO| G
```

| PR | What |
|---|---|
| 1 | Metrics stack: kube-prometheus-stack, trimmed; Grafana behind Cloudflare Access |
| 2 | App metrics: `/metrics` on auth and api, ServiceMonitors for them, Traefik and CNPG, NetworkPolicies for scraping, MyCloud dashboard |
| 3 | Logs: Loki (single binary, 7 days) and Alloy |
| 4 | Alerts: a small rule set, Alertmanager → Telegram |

## PR 1: metrics stack
1. Argo CD app `monitoring` (project `platform`), three sources: `deploy/platform/monitoring` (namespaces, ExternalSecret), chart `kube-prometheus-stack` `94.7.1`, and this repo as `$values`. `ServerSideApply=true`: the operator's CRDs are too large for client-side apply.
2. Two namespaces: `monitoring` enforces Pod Security `restricted`; node-exporter alone runs in `monitoring-node` (`privileged`), because it reads the host's network, processes and disks.
3. Grafana admin login from Vault (`secret/platform/grafana`) through External Secrets; the ClusterSecretStore now also serves `monitoring`. No persistent volume: dashboards and data sources come from ConfigMaps, so nothing is lost on restart.
4. Grafana at `grafana.mohedine.dev`: Ingress on Traefik, a tunnel hostname and a Cloudflare Access application in front, like dev and qa.
5. Prometheus: 7 days or 6 GB, whichever comes first, on an 8 GiB `local-path` volume on `worker1`.
6. CI renders the chart with our values at the pinned version and validates the output.

### How it stays small

| Change from the chart defaults | Why |
|---|---|
| Scrape and rule interval 60 s (default 30 s; cAdvisor 10 s) | Half the samples, so about half the memory and disk |
| `kubeControllerManager`, `kubeScheduler`, `kubeProxy`, `kubeEtcd` off, with their rules | k3s runs them inside one process and doesn't expose them: they would only be red targets |
| Drop every API server, etcd, workqueue and client latency histogram (`*_bucket`) | The largest series on k3s. Request counts stay; latency panels of the API server dashboard stay empty |
| Drop the noisy cAdvisor series (`container_tasks_state`, `container_spec_*`, file system I/O, veth / flannel interfaces) | Per-container series multiply by every pod |
| API server SLO, burn-rate and histogram rule groups off | They read the dropped histograms |
| node-exporter: 13 unused collectors off (NFS, ZFS, InfiniBand, …), pod volumes and veth interfaces ignored; hwmon and thermal stay (CPU temperature of the mini PCs) | Fewer series per node |
| Operator admission webhooks off | Saves a cert job that fights Argo CD; our rules are reviewed in Git anyway |
| Grafana without a volume, update checks and news feed off | No disk, no calls home |
| Every pod has requests and memory limits | Monitoring can't starve the apps; about 0.9 Gi requested in total |

Measure after a week and tune: Grafana → *Kubernetes / Compute Resources / Namespace (Pods)* → `monitoring`, and `prometheus_tsdb_head_series` for the number of series.

Done when: app `monitoring` is Synced and Healthy, all pods run, Prometheus targets are up (apart from the app namespaces, which come in PR 2), Grafana opens at `grafana.mohedine.dev` only after Cloudflare Access, and the dashboards *Node Exporter / Nodes* and *Kubernetes / Compute Resources / Cluster* show data.

Setup and checks: [Troubleshooting/monitoring.md](../Troubleshooting/monitoring.md).
