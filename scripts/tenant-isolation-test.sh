#!/usr/bin/env bash
# Tenant isolation test (M6 PR 4): proves what a tenant pod can and can't reach, and what the
# API server refuses in a tenant namespace. Prints a ✅/❌ table and exits 1 if any line is ❌.
# Needs cluster-admin kubectl access, jq, and the demo tenant (t-mohedine-demo, wired to its database,
# made by the deployer since M7 PR 7c).
# How it works and the expected output: Troubleshooting/tenants.md, section 8.
#
#   scripts/tenant-isolation-test.sh            # run, then clean up
#   KEEP=1 scripts/tenant-isolation-test.sh     # keep the probe tenant for digging
#
# Settings (environment): TENANT_NS, PLATFORM_NS, CP1_IP, ROUTER_IP, KUBECTL.
set -euo pipefail

K=${KUBECTL:-kubectl}
DEMO=${TENANT_NS:-t-mohedine-demo}
PROBE=t-mohedine-probe
PROBE_APP="base-mohedine-probe"
PLATFORM=${PLATFORM_NS:-mycloud-prod}
CP1=${CP1_IP:-192.168.2.151}
ROUTER=${ROUTER_IP:-192.168.2.1}
IMAGE=docker.io/library/node:24.24.0-bookworm-slim

RESULTS=()
FAILED=0

# record stores one result: name, target, expected, got. "blocked" also matches "blocked (...)":
# a dropped packet times out, a rejected one is refused, and both mean there is no path.
# A name that doesn't resolve is a failure, not "blocked": the test itself would be wrong.
record() {
  local mark="✅"
  if [[ "$4" != "$3"* ]]; then mark="❌"; FAILED=1; fi
  RESULTS+=("$mark|$1|$2|$3|$4")
}

# cleanup deletes the probe tenant (namespace and everything in it), unless KEEP=1.
cleanup() {
  if [[ "${KEEP:-0}" == "1" ]]; then
    echo "KEEP=1: leaving Application argocd/$PROBE_APP and namespace $PROBE"
    return
  fi
  $K -n argocd delete application "$PROBE_APP" --ignore-not-found --wait=false >/dev/null 2>&1 || true
}

# pod_manifest prints a pod that passes Pod Security restricted and the image policy.
# Optional: image, extra container securityContext, container resources, pod volumes (one-line YAML each).
pod_manifest() {
  local name=$1 command=$2 image=${3:-$IMAGE} extra=${4:-} resources=${5:-"{}"} volumes=${6:-"[]"}
  cat <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: $name
  namespace: $PROBE
  labels: { app.kubernetes.io/name: $name }
spec:
  automountServiceAccountToken: false
  securityContext: { runAsNonRoot: true, runAsUser: 1000, seccompProfile: { type: RuntimeDefault } }
  volumes: $volumes
  containers:
    - name: main
      image: $image
      command: ["node", "-e", "$command"]
      resources: $resources
      securityContext: { allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: { drop: [ALL] }$extra }
EOF
}

# preflight stops early when the demo tenant or the tools are missing.
preflight() {
  command -v jq >/dev/null || { echo "jq is required" >&2; exit 2; }
  $K get ns "$DEMO" >/dev/null
  $K -n "$DEMO" get deploy web >/dev/null
  $K -n "$DEMO" get cluster db >/dev/null
  $K -n argocd get appproject tenant-system >/dev/null
}

# start_probe_tenant creates a second tenant with tenant-base (like the deployer does) and a runner pod in it.
# The runner listens on 8080, so the demo tenant has something to (fail to) reach as well.
start_probe_tenant() {
  $K apply -f - >/dev/null <<EOF
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: $PROBE_APP
  namespace: argocd
  finalizers: [resources-finalizer.argocd.argoproj.io]
spec:
  project: tenant-system
  source:
    repoURL: https://github.com/moheddine-belhaj/myCloud.git
    targetRevision: main
    path: deploy/charts/tenant-base
    helm:
      releaseName: base
      valuesObject: { user: mohedine, app: probe }
  destination: { server: "https://kubernetes.default.svc", namespace: $PROBE }
  syncPolicy: { automated: { prune: true, selfHeal: true } }
EOF
  local _
  for _ in $(seq 60); do
    if $K -n "$PROBE" get networkpolicy default-deny >/dev/null 2>&1 \
      && $K -n "$PROBE" get limitrange tenant >/dev/null 2>&1; then
      break
    fi
    sleep 3
  done
  $K -n "$PROBE" get networkpolicy default-deny >/dev/null
  $K -n "$PROBE" get limitrange tenant >/dev/null
  pod_manifest runner "require('net').createServer((s) => s.end('hi')).listen(8080)" | $K apply -f - >/dev/null
  $K -n "$PROBE" expose pod runner --port 8080 >/dev/null 2>&1 || true
  $K -n "$PROBE" wait --for=condition=Ready pod/runner --timeout=180s >/dev/null
}

# probe_from runs TCP and DNS checks inside a container and records each result.
# tests: JSON list of [name, host, port, expected]; port 0 means a DNS lookup.
probe_from() {
  local ns=$1 pod=$2 container=$3 tests=$4
  local script='
const net = require("net"), dns = require("dns").promises;
const check = ([name, host, port]) => port === 0
  ? dns.lookup(host).then(() => [name, host, "resolves"], () => [name, host, "no answer"])
  : new Promise((done) => {
      const s = net.connect({ host, port, timeout: 4000 });
      const end = (got) => { s.destroy(); done([name, `${host}:${port}`, got]); };
      s.on("connect", () => end("open"))
        .on("timeout", () => end("blocked (timeout)"))
        .on("error", (e) => end(["ENOTFOUND", "EAI_AGAIN"].includes(e.code) ? `name not found (${e.code})` : `blocked (${e.code})`));
    });
Promise.all(tests.map(check)).then((rows) => rows.forEach((r) => console.log(r.join("|"))));'
  local output name where got expected
  output=$(printf 'const tests = %s;\n%s\n' "$tests" "$script" | $K -n "$ns" exec -i "$pod" -c "$container" -- node -)
  while IFS='|' read -r name where got; do
    expected=$(jq -r --arg n "$name" '.[] | select(.[0] == $n) | .[3]' <<<"$tests")
    record "$name" "$where" "$expected" "$got"
  done <<<"$output"
}

# network_tests checks egress from the probe tenant (a stranger) and from the demo web pod (wired).
network_tests() {
  local redis web
  redis=$($K -n "$PLATFORM" get svc -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | awk '/redis/ { print; exit }')
  redis=${redis:-redis}
  probe_from "$PROBE" runner main "$(jq -nc --arg cp1 "$CP1" --arg router "$ROUTER" --arg p "$PLATFORM" --arg r "$redis" --arg demo "$DEMO" '[
    ["DNS",                      "kubernetes.default.svc.cluster.local", 0,    "resolves"],
    ["internet: npm registry",   "registry.npmjs.org",                   443,  "open"],
    ["internet: GitHub",         "github.com",                           443,  "open"],
    ["internet: SMTP (spam)",    "smtp.gmail.com",                       25,   "blocked"],
    ["internet: SSH",            "github.com",                           22,   "blocked"],
    ["home router",              $router,                                80,   "blocked"],
    ["cp1: Kubernetes API",      $cp1,                                   6443, "blocked"],
    ["cp1: SSH",                 $cp1,                                   22,   "blocked"],
    ["Kubernetes API Service",   "10.43.0.1",                            443,  "blocked"],
    ["Tailscale (VPS, Vault)",   "100.100.100.100",                      53,   "blocked"],
    ["cloud metadata",           "169.254.169.254",                      80,   "blocked"],
    ["other tenant: web",        ("web." + $demo + ".svc.cluster.local"),   80,   "blocked"],
    ["other tenant: database",   ("db-rw." + $demo + ".svc.cluster.local"), 5432, "blocked"],
    ["platform: auth",           ("auth." + $p + ".svc.cluster.local"),     80,   "blocked"],
    ["platform: auth metrics",   ("auth." + $p + ".svc.cluster.local"),     9090, "blocked"],
    ["platform: Postgres",       ("db-rw." + $p + ".svc.cluster.local"),    5432, "blocked"],
    ["platform: Redis",          ($r + "." + $p + ".svc.cluster.local"),    6379, "blocked"],
    ["Grafana",                  "kps-grafana.monitoring.svc.cluster.local",          80,   "blocked"],
    ["Prometheus",               "prometheus-operated.monitoring.svc.cluster.local",  9090, "blocked"],
    ["Argo CD",                  "argocd-server.argocd.svc.cluster.local",            443,  "blocked"]
  ]')"
  web=$($K -n "$DEMO" get pod -l mycloud.dev/component=web -o jsonpath='{.items[0].metadata.name}')
  probe_from "$DEMO" "$web" web "$(jq -nc --arg probe "$PROBE" '[
    ["demo web: own database",   "db-rw",                                     5432, "open"],
    ["demo web: Kubernetes API", "10.43.0.1",                                 443,  "blocked"],
    ["demo web: other tenant",   ("runner." + $probe + ".svc.cluster.local"), 8080, "blocked"]
  ]')"
}

# admission_refuses checks that the API server rejects a manifest (dry run: nothing is created).
admission_refuses() {
  local name=$1 want=$2 manifest=$3 out got
  if out=$($K apply --dry-run=server -f - <<<"$manifest" 2>&1); then
    got="accepted"
  elif grep -qi -- "$want" <<<"$out"; then
    got="refused"
  else
    got="refused, other reason: $(tr '\n' ' ' <<<"$out" | head -c 90)"
  fi
  record "$name" "admission" "refused" "$got"
}

# admission_tests tries what a tenant must never be allowed to create, plus one valid pod as a control.
admission_tests() {
  if $K apply --dry-run=server -f - >/dev/null 2>&1 <<<"$(pod_manifest admission-ok 1)"; then
    record "valid pod (control)" "admission" "accepted" "accepted"
  else
    record "valid pod (control)" "admission" "accepted" "refused"
  fi
  admission_refuses "privileged pod" "PodSecurity" \
    "$(pod_manifest privileged 1 "$IMAGE" ", privileged: true")"
  admission_refuses "host path volume" "PodSecurity" \
    "$(pod_manifest hostpath 1 "$IMAGE" "" "{}" "[{ name: host, hostPath: { path: / } }]")"
  admission_refuses "image not on the list" "image not allowed" \
    "$(pod_manifest other-image 1 docker.io/library/nginx:latest)"
  admission_refuses "memory above 512 Mi" "maximum memory" \
    "$(pod_manifest big 1 "$IMAGE" "" "{ limits: { memory: 1Gi } }")"
  admission_refuses "memory limit 8x request" "ratio" \
    "$(pod_manifest ratio 1 "$IMAGE" "" "{ requests: { memory: 64Mi }, limits: { memory: 512Mi } }")"
  admission_refuses "LoadBalancer Service" "only ClusterIP" "apiVersion: v1
kind: Service
metadata: { name: lb, namespace: $PROBE }
spec: { type: LoadBalancer, ports: [{ port: 80 }] }"
  admission_refuses "NodePort Service" "only ClusterIP" "apiVersion: v1
kind: Service
metadata: { name: np, namespace: $PROBE }
spec: { type: NodePort, ports: [{ port: 80 }] }"
  admission_refuses "Service with externalIPs" "externalIPs" "apiVersion: v1
kind: Service
metadata: { name: ext, namespace: $PROBE }
spec: { ports: [{ port: 80 }], externalIPs: [1.2.3.4] }"
}

# owner_test records who made the demo tenant: its base Application must carry the deployer's label (M7).
owner_test() {
  local base=base-${DEMO#t-} got
  got=$($K -n argocd get application "$base" -o jsonpath='{.metadata.labels.mycloud\.dev/managed-by}' 2>/dev/null || true)
  record "demo made by the deployer" "argocd/$base" "deployer" "${got:-by hand}"
}

# report prints the table and the verdict.
report() {
  local line mark name target expected got bad
  printf '\n%-3s %-26s %-52s %-9s %s\n' "" "Check" "Target" "Expected" "Got"
  for line in "${RESULTS[@]}"; do
    IFS='|' read -r mark name target expected got <<<"$line"
    printf '%-3s %-26s %-52s %-9s %s\n' "$mark" "$name" "$target" "$expected" "$got"
  done
  bad=$(printf '%s\n' "${RESULTS[@]}" | grep -c '^❌' || true)
  printf '\n%d checks, %d failed\n' "${#RESULTS[@]}" "$bad"
}

main() {
  preflight
  trap cleanup EXIT
  echo "Creating the probe tenant $PROBE ..."
  start_probe_tenant
  echo "Running checks ..."
  network_tests
  admission_tests
  owner_test
  report
  exit "$FAILED"
}

main "$@"
