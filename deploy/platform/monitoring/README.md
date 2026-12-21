# monitoring

Metrics and logs for the whole cluster: one stack for dev, qa and prod (told apart by the `namespace` label).
Three Argo CD apps in `deploy/argocd/platform.yaml`, all in namespace `monitoring`:

| App | Sources |
|---|---|
| `monitoring` | this folder (Kustomize) + chart `kube-prometheus-stack` + this repo as `$values` |
| `loki` | chart `loki` (grafana-community) + `values-loki.yaml` |
| `alloy` | chart `alloy` (grafana) + `values-alloy.yaml` (the Alloy pipeline is inside) |

| File | What |
|---|---|
| `namespaces.yaml` | `monitoring` (Pod Security `restricted`) and `monitoring-node` (`privileged`, node-exporter only: it needs host network, PIDs and root filesystem). |
| `grafana-admin.externalsecret.yaml` | Grafana admin login from Vault `secret/platform/grafana` (`admin-user`, `admin-password`) → Secret `grafana-admin`. |
| `values-kube-prometheus-stack.yaml` | Chart values, trimmed for 2 small nodes. Not part of the Kustomization; Argo CD reads it as `$values`. |
| `values-loki.yaml` | Loki in one pod (`Monolithic`), logs on a 4 GiB `local-path` volume on `worker1`, 7 days retention, no caches, gateway, canary or ruler. |
| `values-alloy.yaml` | Alloy as one Deployment: reads container logs through the Kubernetes API (`pods/log`), adds the labels `namespace`, `pod`, `container`, `app`, `node` (and `level` for auth and api), pushes to `loki:3100`. RBAC limited to pods and their logs. |
| `alertmanager-telegram.externalsecret.yaml` | Telegram bot token and chat ID from Vault `secret/platform/alertmanager` (`bot-token`, `chat-id`) → Secret `alertmanager-telegram`, mounted into Alertmanager as files. |
| `rules/` | MyCloud alert rules (`PrometheusRule`) and their promtool unit tests. See its README. |
| `podmonitors.yaml` | Scrape Traefik (`kube-system`, port `metrics` 9100) and cloudflared (`cloudflared`, port `metrics` 2000). |
| `dashboards/mycloud.json` | The MyCloud dashboard (environment picker, services, auth, edge, PostgreSQL, deployments (M7: results, phase changes, time to running, live streams, deployer gRPC), logs). Generated into the ConfigMap `grafana-dashboard-mycloud` (label `grafana_dashboard=1`), which Grafana's sidecar loads. Edit the JSON in Git: the dashboard is read-only in Grafana. |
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
| Loki, on `worker1`, 4 GiB volume | `monitoring` | 192 Mi / 512 Mi |
| Alloy (+ config reloader) | `monitoring` | 112 Mi / 304 Mi |
| **Total** | | **≈ 1.2 Gi / 2.9 Gi** |

Grafana: `https://grafana.mohedine.dev`, behind Cloudflare Access, then Grafana's own login.

Alerts: Prometheus evaluates the rules (kube-prometheus-stack defaults + `rules/`) every minute, Alertmanager
groups them by alert and namespace and sends them to Telegram (`alertmanager.config` in
`values-kube-prometheus-stack.yaml`): `info` alerts and `Watchdog` are dropped, a critical alert hides the
matching warning, a node that is down hides the alerts of its pods, a firing alert is repeated every 12 hours.
Why each value is set the way it is: `Milestones/14-m5-monitoring.md`. Setup and checks: `Troubleshooting/monitoring.md`.

Upgrade a chart: bump `targetRevision` of its app in `deploy/argocd/platform.yaml`
(CI renders all three with these values), read the chart's upgrade notes first (CRDs for kube-prometheus-stack, schema for Loki).
