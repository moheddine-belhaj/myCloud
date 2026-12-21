# deploy-api (M7 PR 3b)

The public deployments API in `mycloud-dev` (dev only for now). Code and API reference:
`backend/internal/deployapi/README.md`; values: `deploy/services/deploy-api/`.

## 1. Before the merge: the database password in Vault

deploy-api has its own database `deploy` and role `deploy` in the dev cluster `db`. Their password lives only in
Vault, like `auth-db`. Create it once, on your PC, logged in to Vault. The password is generated and piped in,
so it never appears on screen or in the shell history (hex, because it goes into a URL). `tr -d '\n'` drops the
line break `openssl` prints, so it can't end up inside the password:

```bash
openssl rand -hex 24 | tr -d '\n' | vault kv put secret/mycloud/dev/deploy-db username=deploy password=-
vault kv get -field=username secret/mycloud/dev/deploy-db; echo     # deploy
vault kv get -field=password secret/mycloud/dev/deploy-db | wc -c   # 48: no line break inside
```

## 2. After the merge

Argo CD syncs `postgres-dev` (role, database, ExternalSecret) and creates `deploy-api-dev`. CI builds
`mycloud-deploy-api` and writes its tag into `deploy/services/deploy-api/dev/values.yaml`; until that commit lands
the pod shows `ImagePullBackOff` on `sha-REPLACEME` (and `MyCloudTargetDown` may fire once: expected).

```bash
k -n mycloud-dev get externalsecret deploy-db                     # SecretSynced True
k -n mycloud-dev get databaseroles.postgresql.cnpg.io,databases.postgresql.cnpg.io   # deploy: applied
k -n mycloud-dev exec db-1 -- psql -U postgres -c '\du deploy' -c '\l deploy'
k -n argocd get application deploy-api-dev                        # Synced, Healthy
k -n mycloud-dev get pods -l app.kubernetes.io/name=deploy-api    # 1/1 Running
k -n mycloud-dev logs deploy/deploy-api | head -3                 # "listening" … "deployer":"dns:///deployer:9000"
k -n mycloud-dev exec db-1 -- psql -U postgres -d deploy -c '\dt' # apps, revisions, audit_events, goose_db_version
```

## 3. Test through Traefik

Same setup as `Troubleshooting/auth_service.md` (M4 PR 2): a port-forward to Traefik and a session token of an
account **with a username** (M7 PR 3a).

```bash
k -n kube-system port-forward svc/traefik 8000:80
H='Host: cloud-dev.mohedine.dev'
TOK=<session token>
C="Cookie: __Host-session=$TOK"
J='Content-Type: application/json'
SPEC=$(cat backend/internal/deployspec/testdata/valid/demo.json)
```

| Test | Command | Expect |
|---|---|---|
| Version | `curl -s -H "$H" -H "$C" localhost:8000/api/deployments/_version` | `{"service":"deploy-api",…}` |
| Schema | `curl -s -H "$H" -H "$C" localhost:8000/api/deployments/_schema \| jq .title` | `"MyCloud deployment spec v1"` |
| No session | `curl -s -H "$H" localhost:8000/api/deployments` | `401` from auth |
| List | `curl -s -H "$H" -H "$C" localhost:8000/api/deployments` | `{"apps":[]}` |
| Bad spec | `curl -s -H "$H" -H "$C" -H "$J" -d '{"spec":{"version":1,"name":"demo","services":[]}}' localhost:8000/api/deployments` | `422 invalid_spec`, `fields` with `spec.services` |
| Deploy | `curl -s -H "$H" -H "$C" -H "$J" -d "{\"spec\":$SPEC}" localhost:8000/api/deployments` | before PR 4a: `501 not_implemented`; from PR 4a: `202` with `"status":"applied"` and the dev URL (see `Troubleshooting/deployer.md` §4; apps with secrets: §5) |
| Nothing kept / kept | List again | before PR 4a: `{"apps":[]}` (a first deploy that didn't apply holds no slot); from PR 4a: the app, `"status":"applied"`, its `url` |
| Forged name | add `-H 'X-User-Name: someoneelse'` to List | same answer as without: strip-identity drops it |

The deploy row is the important one: it proves the whole chain Traefik → ForwardAuth → deploy-api → gRPC →
deployer. From M7 PR 4a the same call gives `202` and a running app.

Database and metrics:

```bash
k -n mycloud-dev exec db-1 -- psql -U postgres -d deploy -c \
  "SELECT at, actor_name, action, app, revision, outcome, left(detail, 60) FROM audit_events ORDER BY at DESC LIMIT 5;"
k -n mycloud-dev port-forward deploy/deploy-api 9091:9090 &
curl -s localhost:9091/metrics | grep mycloud_deploy_api_deployer_calls_total
# mycloud_deploy_api_deployer_calls_total{code="Unimplemented",method="Apply"} 1
```

## 3b. Live status (M7 PR 5b)

Same variables as above. Deploy the demo, then follow it; `-N` makes curl print each event as it comes:

```bash
curl -s -H "$H" -H "$C" -H "$J" -d "{\"spec\":$SPEC}" localhost:8000/api/deployments | jq '{status, revision}'
curl -sN -H "$H" -H "$C" "localhost:8000/api/deployments/demo/events?until=final"
# event: phase
# data: {"phase":"pending","message":"preparing the namespace","revision":1,"time":"…"}
# … building … starting …
# data: {"phase":"running","message":"running","revision":1,"time":"…"}      (curl exits: ?until=final)
curl -s -H "$H" -H "$C" localhost:8000/api/deployments | jq '.apps[] | {app, status, phase, phaseMessage}'
# "phase": "running" even with nobody watching: the follower recorded it
```

Without `?until=final` the stream stays open; every 15 s a `: ping` line shows it is alive. Through the public
address (`https://cloud-dev.mohedine.dev/api/deployments/demo/events`, logged in, in the browser) the events must
arrive one by one, not all at the end: that proves Cloudflare and Traefik don't buffer.

History and follower:

```bash
k -n mycloud-dev exec db-1 -c postgres -- psql -U postgres -d deploy -c \
  "SELECT revision, phase, message, at FROM revision_events ORDER BY id DESC LIMIT 10;"
k -n mycloud-dev logs deploy/deploy-api | grep -E 'status follower|"msg":"phase"' | tail -5
curl -s localhost:9091/metrics | grep -E 'status_follower_leader|followed_apps|phase_changes_total\{phase="running"'
# mycloud_deploy_api_status_follower_leader 1
```

## 4. Problems

| Symptom | Cause | Fix |
|---|---|---|
| `CreateContainerConfigError: secret "deploy-db" not found` | Vault entry missing or ESO hasn't synced | Section 1; `k -n mycloud-dev describe externalsecret deploy-db` |
| `/readyz` says `postgres: fail`, log `password authentication failed for user "deploy"` | The role's password and the one the pod sends differ: the pod started before the Secret changed, or the Vault value has a line break | 1. `k -n mycloud-dev get databaserole deploy -o jsonpath='{.status}'`: `applied`, and `secretResourceVersion` equal to the Secret's `metadata.resourceVersion`. 2. Length: `k -n mycloud-dev get secret deploy-db -o jsonpath='{.data.password}' \| base64 -d \| wc -c` must be 48. 3. Fix: write a fresh password with section 1's command, `k -n mycloud-dev annotate externalsecret deploy-db force-sync=$(date +%s) --overwrite`, wait until the role's `secretResourceVersion` follows, then `k -n mycloud-dev rollout restart deploy/deploy-api`. Testing the password inside `db-1` with `PGPASSWORD=$(cat)` can pass while the pod fails: `$(cat)` drops a trailing line break |
| `connection refused` to `db-rw` once at start, then fine | A new pod's network rules are set up a second after it starts | Nothing: deploy-api retries. A one-shot test pod (`k run … psql`) fails on it, so retry it once |
| `/readyz` says `postgres: fail`, log `i/o timeout` | The db NetworkPolicy doesn't list deploy-api | `k -n mycloud-dev get networkpolicy db -o yaml` must have `app.kubernetes.io/name: deploy-api` |
| `409 username_required` | The account has no username | `k -n mycloud-dev exec deploy/auth -- /app set-username --email … --username …` |
| `503 deployer_unavailable` | Deployer down, or its NetworkPolicy doesn't let deploy-api in | `k -n mycloud-dev get pods -l app.kubernetes.io/name=deployer`; the deployer's NetworkPolicy must list `deploy-api` (`grpc.clients`) |
| `404` on every route | Ingress missing or another router wins | `k -n mycloud-dev get ingress deploy-api`; Traefik picks the longest path, `/api/deployments` beats api's `/api` |
| `409 app_limit` while testing | Two live apps already | `DELETE /api/deployments/<name>` (from PR 4a), or for test data in dev: `UPDATE apps SET deleted_at = now() WHERE …` |
| `/events`: everything arrives at once at the end | Something buffers the response | Check the headers (`curl -sI`): `Content-Type: text/event-stream`, `X-Accel-Buffering: no`; no compression middleware on the route |
| `/events` cut after about 100 s through Cloudflare | No data for too long | The `: ping` every 15 s prevents it: check that pings arrive (`curl -sN …/events`) |
| `/events` cut after 30 s | The server's write timeout | The handler lifts it for this route; a proxy or a wrapper `ResponseWriter` without `Unwrap` would stop that |
| List shows no `phase`, `revision_events` empty | No replica follows | Log `status follower`; metric `mycloud_deploy_api_status_follower_leader` 0 on every pod: database reachable? Alert `MyCloudStatusFollowerDown` |
| `phase` stuck while the app changed | The follower's stream to the deployer broke | Log `watch status: reconnecting` (it retries with backoff up to 30 s); deployer healthy? |

## 5. M7 PR 6: the old api is gone

After the merge (Argo CD needs a minute to notice the folders are gone):

```bash
k -n argocd get applications | grep -E '^api-' || echo "no api-* Applications"
for ns in mycloud-dev mycloud-qa mycloud-prod; do
  k -n $ns get deploy,svc,ingress,servicemonitor,networkpolicy -l app.kubernetes.io/name=api 2>/dev/null
done                                                              # nothing listed
k -n argocd get applications | grep -vE 'Synced +Healthy'         # only the header line
k -n monitoring get pods -l app.kubernetes.io/name=prometheus     # no MyCloudTargetDown for api afterwards
curl -s -H "$H" -H "$C" localhost:8000/api/deployments/_whoami    # {"userId":…,"role":…,"name":"mohedine"}
curl -s -H "$H" localhost:8000/api/deployments/_whoami            # 401 from auth
curl -s -o /dev/null -w '%{http_code}\n' -H "$H" localhost:8000/api/whoami   # 404: the old route is gone
```

If an `api` object stays behind (an Application deleted without its finalizer leaves its objects), remove it by
label: `k -n mycloud-<env> delete deploy,svc,ingress,servicemonitor,networkpolicy -l app.kubernetes.io/name=api`.
