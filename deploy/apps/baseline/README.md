# baseline

Namespace-wide rules for each `mycloud-<env>` namespace. Argo CD creates one app per overlay (`baseline-dev`, …) through the ApplicationSet.

- `base/default-deny-ingress.yaml` – a NetworkPolicy that selects every pod and allows no ingress. A pod then only accepts traffic that its own policy allows:

| Pod | Allowed in | Policy |
|---|---|---|
| auth | Traefik → `http` (8080) and `internal` (8081) | Helm chart `networkPolicy` |
| deploy-api, deployer | Traefik → deploy-api; deploy-api → deployer `grpc` (9000) | Helm chart `networkPolicy` |
| db (CNPG) | auth, deploy-api → 5432; other db instances and the CNPG operator → 5432, 8000 | `apps/postgres/components/network-policy` |
| redis | auth → 6379 | Helm chart `charts/redis` (`networkPolicy`) |

Not affected: kubelet probes (k3s lets node-to-pod traffic through), `k port-forward` and `k exec` (they enter the pod through the kubelet, not the pod network), and egress (only ingress is restricted).

A new service needs its own allow policy, otherwise nothing can reach it. For a Helm service set `networkPolicy.enabled: true`.

## Rollout

Active in dev and prod (qa existed until M7 PR 7a). Rolled out one environment at a time, each checked with `Troubleshooting/auth_service.md` (M4 PR 2) before the next. A new environment needs its own overlay here plus the allow policies: `networkPolicy.enabled` in the Helm services' values and the `network-policy` component in the postgres overlays.
