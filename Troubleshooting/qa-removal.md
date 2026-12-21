# Removing the qa environment (M7 PR 7a)

qa was a copy of dev that cost a third of the platform's CPU and memory on two small nodes, and nobody but me
tested there. From PR 7a there are two environments: **dev** (every push to `main`) and **prod** (promote, with
approval). The repo side is in the PR; this page is what has to be done by hand, in order.

## 0. Before the merge

Nothing is needed. If anything in qa matters (data in its database, a test account), take it now: Argo CD deletes
the qa database with its volume.

```bash
k -n mycloud-qa get pods                     # what is still running there
k -n argocd get applications | grep -- '-qa' # auth-qa, redis-qa, postgres-qa, baseline-qa, ghcr-pull-qa
```

## 1. After the merge: Argo CD removes qa

The ApplicationSets only generate apps for folders that exist, so with the `qa` folders gone they delete
`auth-qa`, `redis-qa`, `postgres-qa`, `baseline-qa` and `ghcr-pull-qa`, and Argo CD deletes their objects.

```bash
k -n argocd get applications | grep -- '-qa' || echo "no qa apps"    # after a minute or two
k -n mycloud-qa get all,pvc,externalsecret,cluster 2>/dev/null       # empty, or only leftovers
k -n argocd get applications | grep -vE 'Synced +Healthy'            # only the header: dev and prod untouched
```

If an app stays (its finalizer waits for an object), look at it: `k -n argocd get application <name>-qa -o yaml`
→ `status.conditions`.

## 2. Delete the namespace

Argo CD created `mycloud-qa` (`CreateNamespace=true`) but doesn't delete it:

```bash
k delete namespace mycloud-qa
k get namespace mycloud-qa                   # NotFound after a moment
```

If it hangs in `Terminating`, something in it still has a finalizer:
`k api-resources --verbs=list --namespaced -o name | xargs -n1 k -n mycloud-qa get --ignore-not-found --show-kind`.

## 3. Vault: remove qa's secrets

On your PC, logged in to Vault as admin. List first, then delete each entry with all its versions:

```bash
vault kv list secret/mycloud/qa                         # e.g. auth-db, auth-totp, redis
for s in $(vault kv list -format=json secret/mycloud/qa | jq -r '.[]'); do
  vault kv metadata delete "secret/mycloud/qa/$s"
done
vault kv list secret/mycloud/qa                         # No value found at secret/metadata/mycloud/qa
```

Nothing else in Vault names qa: the policies read `secret/mycloud/*`, and tenant secrets only exist for dev.

## 4. Cloudflare

| Where | What |
|---|---|
| Zero Trust → Networks → Tunnels → your tunnel → Public hostnames | delete `cloud-qa.mohedine.dev` |
| DNS → Records | delete the CNAME `cloud-qa` if it is still there |
| Zero Trust → Access → Applications | delete the application for `cloud-qa.mohedine.dev` (or remove that hostname from it) |
| Security → WAF → Rate limiting rules | edit the login rule's expression: remove `"cloud-qa.mohedine.dev"` from the host list (`Troubleshooting/rate_limiting.md` §7) |

Then `curl -sI https://cloud-qa.mohedine.dev` should fail to resolve.

## 5. GitHub

Settings → Environments → **qa** → Delete environment. Check that **prod** still has its required reviewer and
the secret `DEPLOY_KEY` (promote needs both).

## 6. Promote dev → prod once

Actions → **promote** → Run workflow → approve. The commit `promote: dev → prod (…)` copies every image tag (and,
from PR 7b, the deployer's tenant chart release). Then:

```bash
k -n argocd get applications | grep -- '-prod'   # all Synced, Healthy
curl -s https://cloud.mohedine.dev/api/auth/version; echo
```

## Problems

| Symptom | Cause | Fix |
|---|---|---|
| `mycloud-qa` stuck `Terminating` | An object with a finalizer (CNPG cluster, ExternalSecret) whose controller already let go | Find it (step 2), then `k -n mycloud-qa patch <kind>/<name> --type=merge -p '{"metadata":{"finalizers":null}}'` |
| promote: `has no valid tag in dev` | A dev service still has `sha-REPLACEME` | Push once to main so CI writes the tags |
| promote waits forever | The `prod` environment asks for approval | Approve it in the run |
| Grafana's environment picker still lists `mycloud-qa` | Old series stay until Prometheus' retention drops them | Nothing; it disappears on its own |
