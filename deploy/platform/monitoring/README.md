# monitoring

Metrics for the whole cluster: one stack for dev, qa and prod (told apart by the `namespace` label).
Argo CD app `monitoring` (in `deploy/argocd/platform.yaml`) has three sources: this folder (Kustomize),
the `kube-prometheus-stack` chart (pinned version) and this repo again as `$values`.

| File | What |
|---|---|
| `namespaces.yaml` | `monitoring` (Pod Security `restricted`) and `monitoring-node` (`privileged`, node-exporter only: it needs host network, PIDs and root filesystem). |
| `grafana-admin.externalsecret.yaml` | Grafana admin login from Vault `secret/platform/grafana` (`admin-user`, `admin-password`) → Secret `grafana-admin`. |
| `values-kube-prometheus-stack.yaml` | Chart values, trimmed for 2 small nodes. Not part of the Kustomization; Argo CD reads it as `$values`. |
| `podmonitors.yaml` | Scrape Traefik (`kube-system`, port `metrics` 9100) and cloudflared (`cloudflared`, port `metrics` 2000). |
| `dashboards/mycloud.json` | The MyCloud dashboard (environment picker, services, auth, edge, PostgreSQL). Generated into the ConfigMap `grafana-dashboard-mycloud` (label `grafana_dashboard=1`), which Grafana's sidecar loads. Edit the JSON in Git: the dashboard is read-only in Grafana. |
| `kustomization.yaml` | Lists the manifests above and generates the dashboard ConfigMap. |

What runs:

| Pod | Namespace | Memory request / limit |
|---|---|---|
| Prometheus (+ config reloader), on `worker1`, 8 GiB volume | `monitoring` | 424 Mi / 964 Mi |
| Alertmanager (+ config reloader) | `monitoring` | 56 Mi / 160 Mi |
| Prometheus Operator | `monitoring` | 48 Mi / 128 Mi |
| kube-state-metrics | `monitoring` | 48 Mi / 128 Mi |
| Grafana (+ 2 sidecars for dashboards and data sources) | `monitoring` | 256 Mi / 704 Mi |
| node-exporter, one per node | `monitoring-node` | 2 × 24 Mi / 2 × 64 Mi |
| **Total** | | **≈ 0.9 Gi / 2.1 Gi** |

Grafana: `https://grafana.mohedine.dev`, behind Cloudflare Access, then Grafana's own login.
Why each value is set the way it is: `Milestones/14-m5-monitoring.md`. Setup and checks: `Troubleshooting/monitoring.md`.

Upgrade the chart: bump `targetRevision` of the `monitoring` app in `deploy/argocd/platform.yaml`
(CI renders the new version with these values), read the chart's upgrade notes for CRD changes.
