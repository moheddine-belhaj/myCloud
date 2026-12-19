# Deployer (M7)

gRPC service in `mycloud-dev` (dev only for now). Design: `docs/roadmap.md`; contract: `proto/README.md`;
values: `deploy/services/deployer/`.

## 1. After the merge

CI builds `ghcr.io/moheddine-belhaj/mycloud-deployer`, writes its tag into `deploy/services/deployer/dev/values.yaml`
and the ApplicationSet creates `deployer-dev` (nothing to apply by hand). Until that commit lands, the pod shows
`ImagePullBackOff` on `sha-REPLACEME`: wait for the `deploy(dev)` commit.

```bash
k -n argocd get application deployer-dev                 # Synced, Healthy
k -n mycloud-dev get pods -l app.kubernetes.io/name=deployer   # 1/1 Running (gRPC probes passing)
k -n mycloud-dev logs deploy/deployer                    # {"msg":"listening","grpc_addr":":9000",...,"reflection":true}
k -n mycloud-dev get svc deployer                        # 9000/TCP (grpc), 9090/TCP (metrics)
k -n mycloud-dev get networkpolicy deployer -o yaml      # from: app.kubernetes.io/name=deploy-api → grpc
```

## 2. Test with grpcurl

grpcurl is curl for gRPC. A throwaway pod **labelled as deploy-api** is allowed through the NetworkPolicy;
without the label it must be blocked. (If the image tag doesn't pull, use `fullstorydev/grpcurl:latest`.)

```bash
G='k -n mycloud-dev run grpcurl --rm -i --restart=Never --image=fullstorydev/grpcurl:v1.9.3'
L='--labels=app.kubernetes.io/name=deploy-api'
```

| Test | Command | Expect |
|---|---|---|
| List the API (reflection, dev) | `$G $L -- -plaintext deployer:9000 list` | `grpc.health.v1.Health`, `grpc.reflection.v1.ServerReflection`, `mycloud.deployer.v1.DeployerService` |
| Describe it | `$G $L -- -plaintext deployer:9000 describe mycloud.deployer.v1.DeployerService` | the three RPCs |
| Health | `$G $L -- -plaintext deployer:9000 grpc.health.v1.Health/Check` | `"status": "SERVING"` |
| Bad request | `$G $L -- -plaintext -d '{"app":{"user":"dev","app":"demo"},"specJson":"e30=","revision":"1"}' deployer:9000 mycloud.deployer.v1.DeployerService/Apply` | `Code: InvalidArgument`, violations on `app.user`, `spec_json.version`, `spec_json.name`, `spec_json.services` (`e30=` is base64 of `{}`) |
| Valid request | same with `"user":"mohedine"` and `"specJson"` = `base64 -w0 backend/internal/deployspec/testdata/valid/demo.json` | `Code: Unimplemented`, `Apply: validated, deploying arrives in M7 PR 4` |
| **Blocked without the label** | `$G -- -plaintext -max-time 5 deployer:9000 list` | `context deadline exceeded` (the NetworkPolicy drops it) |
| Metrics | `k -n mycloud-dev port-forward deploy/deployer 9090` then `curl -s localhost:9090/metrics \| grep mycloud_grpc_server_handled_total` | one line per method and code you called |

Grafana → Explore → Prometheus: `sum by (method, code) (rate(mycloud_grpc_server_handled_total[5m]))`.

## 3. Problems

| Symptom | Cause | Fix |
|---|---|---|
| `ImagePullBackOff` on `sha-REPLACEME` | First deploy, CI hasn't written the tag yet | Wait for the `deploy(dev)` commit; check the `build` job (matrix `deployer`) |
| `ImagePullBackOff` with a real tag | `ghcr-pull` Secret missing in `mycloud-dev`, or the package isn't linked to the repo | `k -n mycloud-dev get externalsecret,secret ghcr-pull`; GitHub → Packages → `mycloud-deployer` → repo access |
| Pod not Ready, events `Readiness probe failed: … service unhealthy` or `connection refused` | Server not listening on 9000, or crashed | `k -n mycloud-dev logs deploy/deployer --previous` |
| grpcurl `Failed to list services: server does not support the reflection API` | `GRPC_REFLECTION` is false (any env but dev) | Use `-import-path proto -proto mycloud/deployer/v1/deployer.proto` from a machine with the repo, or test in dev |
| grpcurl `context deadline exceeded` **with** the label | Pod in another namespace, or wrong label | Same namespace `mycloud-dev`, label exactly `app.kubernetes.io/name=deploy-api` |
| CI job `proto`: "backend/gen is out of date" | The `.proto` changed without `buf generate`, or other plugin versions | `proto/README.md` → Changing a contract |
| CI job `test`: `missing go.sum entry` | `go mod tidy` not run after adding gRPC | `cd backend && go mod tidy`, commit `go.mod` and `go.sum` |
