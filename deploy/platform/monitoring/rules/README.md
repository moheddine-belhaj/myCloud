# rules

MyCloud alert rules for Prometheus (M5 PR 4). They add to the kube-prometheus-stack defaults
(`KubePodCrashLooping`, `KubeNodeNotReady`, `TargetDown`, …) and go to Telegram through Alertmanager.

- `mycloud.rules.yaml` – a `PrometheusRule`; Prometheus loads every one in the cluster. Listed in `../kustomization.yaml`.
- `mycloud.rules.test.yaml` – unit tests: fake series in, expected alerts (labels and the exact message) out. Not deployed.

## The alerts

| Alert | Fires when | For | Severity |
|---|---|---|---|
| `MyCloudTargetDown` | a target in `mycloud-*` (auth, deploy-api, deployer, db) can't be scraped | 5 m | critical |
| `MyCloudHighErrorRate` | more than 5 % of a service's requests are 5xx, with at least 3 requests per minute | 10 m | warning |
| `MyCloudSlowRequests` | p95 latency of a service above 2 s (probes and `/events` streams excluded) | 15 m | warning |
| `MyCloudLoginLockoutSpike` | more than 10 lockouts in 15 minutes in one environment (password guessing) | – | warning |
| `MyCloudRateLimiterDegraded` | the failed-login limiter can't reach Redis (fails open) | 5 m | warning |
| `MyCloudInviteRequested` | someone sent an invite request (M8 step 4); ends by itself after 30 minutes | – | notice |
| `MyCloudDBPoolSaturated` | a service uses more than 90 % of its DB connections | 10 m | warning |
| `MyCloudDeployFailures` | 3 or more deployments reach `failed` within 30 minutes in one environment (M7 PR 5b) | – | warning |
| `MyCloudDeployerUnreachable` | 3 or more deploy-api calls to the deployer end `Unavailable`/`DeadlineExceeded` within 10 minutes | – | critical |
| `MyCloudStatusFollowerDown` | no deploy-api replica holds the status follower's lock (phases stop updating) | 10 m | warning |
| `MyCloudTunnelDown` | no cloudflared connection to Cloudflare (sites unreachable) | 5 m | critical |
| `MyCloudNodeDiskFilling` | `/` on a node more than 80 % full | 15 m | warning |
| `MyCloudNodeMemoryHigh` | a node more than 90 % memory used (no swap: OOM kills come next) | 10 m | warning |

`for` = how long the condition must hold before Telegram hears about it; short spikes stay quiet.
`critical` means users see it now, `warning` means look at it today, `notice` is news, not a problem: it goes to
the `telegram-notice` receiver as "📩 NEW" and sends no "resolved" message. Each message says where to look next
(a Loki query or a `k` command).

## Test locally

CI runs exactly this on every PR (`.github/workflows/backend.yml`):

```bash
work=$(mktemp -d)
yq '.spec' mycloud.rules.yaml > "$work/mycloud.yaml"
cp mycloud.rules.test.yaml "$work/"
docker run --rm --user "$(id -u):$(id -g)" -v "$work:/rules" -w /rules --entrypoint promtool quay.io/prometheus/prometheus:v3.16.0 test rules mycloud.rules.test.yaml
```

`--user` runs promtool as you: the image's default user (`nobody`) can't read a private `mktemp -d` folder.

## Add a rule

1. Add it to `mycloud.rules.yaml` with `for`, `severity` and a `summary` that names the namespace or node.
2. Add a test that fires it and, if it can be noisy, one that doesn't.
3. Check the query in Prometheus first (`k -n monitoring port-forward svc/prometheus-operated 9090`).
