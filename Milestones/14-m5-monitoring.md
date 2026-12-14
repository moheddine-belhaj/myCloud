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

## PR 1: metrics stack ✅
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

## PR 2: application metrics ✅

```mermaid
flowchart LR
  subgraph envs[mycloud-dev, qa, prod]
    A[auth<br/>:8080 public · :8081 verify · :9090 metrics]
    API[api<br/>:8080 public · :9090 metrics]
    DB[(CNPG db<br/>:9187 exporter)]
  end
  T[Traefik :9100] --> P
  CF[cloudflared :2000] --> P
  P[Prometheus<br/>monitoring] -->|ServiceMonitor| A
  P -->|ServiceMonitor| API
  P -->|PodMonitor| DB
  P --> G[Grafana: MyCloud dashboard]
```

1. `backend/internal/metrics` (official `client_golang`, own registry): `mycloud_http_requests_total{method,route,code}`, `mycloud_http_request_duration_seconds{method,route}`, pgx pool gauges, `mycloud_build_info{version}`, Go runtime and process metrics.
2. `route` is the ServeMux pattern (`POST /api/auth/login`), read from `Request.Pattern` after the handler ran, so raw paths and IDs never become labels; unknown methods become `other`.
3. A separate listener `METRICS_ADDR` (`:9090`) serves only `GET /metrics`, in auth and api. The public listeners are unchanged.
4. auth: two counters only it can know, through the `auth.Recorder` interface (the auth package doesn't import Prometheus): `mycloud_auth_login_locked_total{rule}` (429 from the failed-login limiter) and `mycloud_auth_ratelimit_errors_total{op}` (Redis down, limiter failing open).
5. Chart `service` 0.2.0: `metrics.enabled` adds the port `metrics`, a ServiceMonitor and a NetworkPolicy rule (only Prometheus pods from `monitoring`, only port `metrics`). auth turns it on.
6. api (Kustomize): port, ServiceMonitor, NetworkPolicy rule. CNPG: a PodMonitor (the Cluster's `enablePodMonitor` is deprecated) and a rule for port 9187.
7. Traefik and cloudflared: PodMonitors in `deploy/platform/monitoring`.
8. Dashboard *MyCloud* as code (`dashboards/mycloud.json` → ConfigMap with `grafana_dashboard=1`): environment picker; requests, status codes, p95 per route; login attempts, lockouts, `/verify`, limiter Redis errors, DB connections; Traefik responses (429 = layer 2), tunnel connections; CNPG size and backends.

| What it costs | |
|---|---|
| New series | about 1,000 per environment (a dozen routes × 10 latency buckets + counters), plus Traefik and CNPG |
| App memory | a few MB per pod for the client library |
| Exposure | none: port 9090 has no Ingress and only Prometheus may connect |

Rollout: the chart and Kustomize changes reach dev, qa and prod on merge, the new images only dev. Until `promote.yml` brings the images to qa and prod, their auth and api targets are down (no listener on 9090 yet); that is expected.

Done when: in dev the targets `auth`, `api`, `db`, `traefik` and `cloudflared` are up, the *MyCloud* dashboard shows traffic, 6 wrong logins show a 429 and one lockout, and a pod in another namespace still can't reach port 9090. Then promote to qa and prod.

## PR 3: logs ✅

```mermaid
flowchart LR
  subgraph nodes[cp1, worker1]
    PODS[every container's stdout]
  end
  API[k3s API server<br/>pods/log] --> AL[Alloy<br/>1 pod, monitoring]
  PODS --> API
  AL -->|labels: namespace, pod, container, app, node, level| L[(Loki<br/>1 pod, worker1<br/>4 GiB, 7 days)]
  L --> G[Grafana<br/>Explore + MyCloud dashboard]
```

1. Loki from the **grafana-community** chart (`22.0.1`, Loki 3.7): the OSS chart moved there in March 2026; `grafana/loki` keeps the enterprise one.
2. `Monolithic` mode: one pod does everything, logs on a 4 GiB `local-path` volume on `worker1`, TSDB index, schema v13.
3. Retention 7 days: `limits_config.retention_period: 168h`, deleted by the compactor (`retention_enabled`).
4. Off: memcached caches (they reserve GBs of memory by default), the nginx gateway, the canary, the ruler and its sidecar, the Helm test, usage reporting.
5. Alloy as **one Deployment reading logs through the Kubernetes API** (`loki.source.kubernetes`), not a DaemonSet reading `/var/log/pods`: no host paths, so it runs under Pod Security `restricted`, and one pod instead of two. Fine for two nodes; a big cluster would read files instead.
6. Labels kept small and bounded: `namespace`, `pod`, `container`, `app`, `node`, plus `level` (`INFO`, `WARN`, `ERROR`) parsed from the JSON logs of auth and api. Everything else stays in the log line and is searched with LogQL.
7. Alloy RBAC: list and watch pods, read `pods/log`. The chart's default role also reads every Secret and ConfigMap in the cluster; log collection doesn't need that.
8. Grafana: data source `Loki` (uid `loki`); the MyCloud dashboard gets a Logs row: log lines by level, and the warnings and errors of auth and api.
9. CI renders all three charts (kube-prometheus-stack, Loki, Alloy) with our values.

| What it costs | |
|---|---|
| Memory | Loki 192 Mi requested (limit 512 Mi), Alloy 112 Mi (limit 304 Mi) |
| Disk | at most 4 GiB on `worker1`; a few hundred MB a week at current traffic |
| API server | one log stream per container, opened by Alloy |

Done when: apps `loki` and `alloy` are Synced and Healthy; Grafana → Explore → Loki → `{namespace="mycloud-dev", app="auth"}` shows auth's logs; `{level="ERROR"}` returns only errors; the MyCloud dashboard's Logs row has data.

## PR 4: alerts

```mermaid
flowchart LR
  R[PrometheusRule mycloud<br/>+ chart default rules] --> P[Prometheus<br/>evaluates every 60 s]
  P -->|firing alerts| AM[Alertmanager<br/>group · inhibit · repeat 12 h]
  V[(Vault<br/>secret/platform/alertmanager)] -->|ESO| S[Secret alertmanager-telegram<br/>mounted as files]
  S --> AM
  AM -->|Bot API, HTML| TG[Telegram chat]
  AM -.->|info, Watchdog| N[null]
```

1. Nine MyCloud rules in `deploy/platform/monitoring/rules/mycloud.rules.yaml` (table in its README): targets down, 5xx rate, p95 latency, lockout spike, limiter failing open, DB pool, tunnel down, node disk and memory. Everything else (crash loops, node not ready, Kubernetes objects) comes from the chart's default rules.
2. Every rule has a `for` duration and a message that says where to look next (a Loki query or a `k` command).
3. Unit tests with `promtool test rules` (`mycloud.rules.test.yaml`): each test feeds fake series and expects an exact alert, including a "doesn't fire" case for the noisy ones. CI runs them with the same Prometheus version as the cluster.
4. Alertmanager → Telegram. The bot token and chat ID live in Vault, reach the cluster through an ExternalSecret and are mounted as files (`bot_token_file`, `chat_id_file`, Alertmanager 0.31+). The config in Git holds no secret, and the public repo shows no chat ID.
5. Routing: grouped by alert and namespace (one message for 3 pods of the same problem), `info` and `Watchdog` dropped, a critical alert hides the warning of the same alert, `KubeNodeNotReady` hides the other alerts of that node, repeat every 12 h, resolved alerts are sent too.
6. Message template `mycloud.telegram` (in `alertmanager.templateFiles`): state, alert, namespace, one line per alert with its description; text is HTML-escaped, so a `<` in a message can't break Telegram's parser.

| What it costs | |
|---|---|
| Memory | none new (Alertmanager and Prometheus already run) |
| Outside | Telegram Bot API, outbound HTTPS from Alertmanager |

Done when: a test alert sent to Alertmanager arrives in Telegram and its resolve message follows; the rule tests pass in CI; Prometheus → Alerts lists the `mycloud.apps` and `mycloud.platform` groups; a single lockout doesn't send anything, more than 10 lockouts in 15 minutes do.

M5 is done after this PR: metrics, logs and alerts for the whole cluster in about 1.2 Gi of memory.

Setup and checks: [Troubleshooting/monitoring.md](../Troubleshooting/monitoring.md).
