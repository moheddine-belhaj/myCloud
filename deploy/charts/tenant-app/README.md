# tenant-app

The workload of one tenant app (M6): a Node.js service built from a public Git repo. One release per app, in
the Argo CD project `tenants`, in the namespace `t-<user>-<app>` that chart `tenant-base` created. The
provisioner (M7) will fill these values from the canvas; for now they're written by hand
(`deploy/argocd/tenants.yaml`).

```bash
helm template app deploy/charts/tenant-app -f deploy/charts/tenant-app/ci/test-values.yaml
```

## What runs

```mermaid
flowchart LR
  subgraph pod[pod web, user 1000, read-only root]
    B[init: build<br/>node:24-bookworm<br/>git clone · npm ci · npm run build] -->|/work: source + node_modules| W[web<br/>node:24-bookworm-slim<br/>npm run start]
  end
  G[(public Git repo)] --> B
  NPM[(registry.npmjs.org)] --> B
  T[Traefik<br/>app-user.mohedine.dev<br/>rate limit] --> S[Service web :80] --> W
```

| Object | What |
|---|---|
| Deployment `web` | One pod, `Recreate` (the quota has room for one at a time). The init container `build` clones the repo (only `source.path` with a sparse checkout), runs `npm ci` (or `npm install` without a lockfile) and the optional `build.script`. The container `web` runs `npm run <start.script>` from the same folder, with `PORT` set. |
| Service `web` | ClusterIP, port 80 → the app's port |
| Ingress `web` | `<app>-<user>.mohedine.dev` (with `environment: dev`: `<app>-<user>-dev.mohedine.dev`, still one level deep for the `*.mohedine.dev` certificate), Traefik, the tenant's rate-limit Middleware from `tenant-base`; only with `public: true` |
| CNPG Cluster `db` | Only with `database.enabled`: one Postgres instance, 1 GiB `local-path`, 128 Mi request / 256 Mi limit, no superuser, database and owner `app`. CNPG creates the Services `db-rw` / `db-ro` and the Secret `db-app` |
| NetworkPolicies `wire-web-db-egress` / `-ingress` | Only with `database.wire`: web may connect to the database pods on 5432, the database accepts 5432 only from web |
| env `DATABASE_URL` in `web` | Only with `database.wire`: key `uri` of the Secret `db-app` (`postgresql://app:…@db-rw.<ns>:5432/app`) |
| ExternalSecret `secrets` → Secret `secrets` | Only with `secrets` (M7 PR 4b): store `vault-tenants`, one item per name from `tenants/<env\|prod>/<user>/<app>`; each name becomes an env var of `web`. Sync wave `-1`, so the Secret exists before the pod. The annotation `mycloud.dev/secrets-version` (on the ExternalSecret and the pod) changes with every new Vault version: ESO syncs at once and the pod restarts with the new values |

The build runs every time the pod starts, so a new commit on the branch goes live with a new pod:
`k -n t-<user>-<app> rollout restart deploy/web`, or by changing `revision` (what M7 will do).

## Values

| Value | Rule (values.schema.json) |
|---|---|
| `user`, `app` | Same as `tenant-base`: `[a-z][a-z0-9]{2,19}`, reserved names refused |
| `environment` | `""` (prod) or `dev`, the deployer's own (chart 0.3.0, M7 PR 4a; `qa` until 0.5.0): namespace `t-dev-<user>-<app>`, host `<app>-<user>-dev` |
| `runtime` | `"22"` or `"24"`. The chart maps it to an exact release (`node:24.24.0-bookworm` to build, `-bookworm-slim` to run); values can't choose an image, and the admission policy would refuse any other anyway |
| `source.repo` | `https://` on github.com, gitlab.com or codeberg.org, public |
| `source.ref` | Branch or tag; no `..`, can't start with `-` (no git option injection) |
| `source.path` | Subfolder, relative, no `..` |
| `build.script`, `start.script` | npm script names only (`build`, `start:prod`), never a shell command |
| `port` | 1024–65535 (the app runs as non-root) |
| `env` | Up to 30 plain variables, names `UPPER_CASE`, not `PORT`, `NODE_ENV`, `HOME`, `PATH`, `NODE_OPTIONS`, `NPM_CONFIG_*`, `KUBERNETES_*`. They are visible in the Application: secrets go in `secrets` |
| `secrets` | Up to 20 names, same rules as `env` names, unique. Names only: the values are in Vault (written by the deployer) |
| `secretsVersion` | The Vault entry's version, ≥ 0, set by the deployer. Chart 0.4.0 |
| `database.enabled` | Creates the Postgres block |
| `database.version` | `"17"` or `"18"`, mapped in the chart to `ghcr.io/cloudnative-pg/postgresql:17.11-minimal-trixie` / `18.6-minimal-trixie`. Size (1 Gi) and resources are fixed |
| `database.wire` | The wire web → db: both NetworkPolicies and `DATABASE_URL`. `DATABASE_URL` can't be set through `env` |
| `revision` | Any short label; changing it rolls out a new pod |

## Why it's built this way

- **No image builds in the cluster.** Building images (Kaniko, Buildpacks) needs far more memory than two 7 GB
  nodes can spare, and arbitrary images would break the image allow-list. The official Node.js image plus a
  clone at start is enough for Node.js apps.
- **Values never reach the shell.** The build script is fixed in the chart; repo, ref, path and script name are
  passed as environment variables and quoted. Combined with the schema, a value like `main; curl …` can't run.
- **Locked-down pod.** Non-root (user `node`, 1000), read-only root filesystem, no capabilities, no
  service-account token, no service links. The app writes only to two size-limited emptyDirs: `/work`
  (768 Mi: source and `node_modules`) and `/tmp` (256 Mi: `HOME`, npm cache).
- **Sized to the quota** (768 Mi of memory limits). Build: 256 Mi request, 512 Mi limit, finishes before the app
  starts. App: 128 / 256 Mi. Database: 128 / 256 Mi. Running: 512 Mi of limits. Only on the very first start, while
  CNPG's short init job runs, the app pod may wait a minute for quota.
- **The wire is the security model.** Without it, the database exists but nothing can reach it: tenant-base's
  default-deny blocks web as well. With it, exactly one path opens (web → db, 5432) and the connection string
  arrives from the Secret CNPG generated: no password in Git, values or Vault.
- **Database data is never pruned.** The Cluster has `Prune=false`: switching `database.enabled` off leaves the
  data; deleting the tenant (its namespace) removes it. M7's provisioner deletes it on purpose.
- **Minimal Postgres images.** CNPG's `minimal` flavour is the smallest; extensions like pgvector would need `standard`.
- **The app must listen on `PORT`.** A TCP probe on it gives the first start up to 2.5 minutes (install + build).

Demo: `examples/demo-node-app`, deployed through deploy-api as `demo-mohedine.mohedine.dev` (M7 PR 7c).
