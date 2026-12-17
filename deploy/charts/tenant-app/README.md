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
| Ingress `web` | `<app>-<user>.mohedine.dev`, Traefik, the tenant's rate-limit Middleware from `tenant-base`; only with `public: true` |

The build runs every time the pod starts, so a new commit on the branch goes live with a new pod:
`k -n t-<user>-<app> rollout restart deploy/web`, or by changing `revision` (what M7 will do).

## Values

| Value | Rule (values.schema.json) |
|---|---|
| `user`, `app` | Same as `tenant-base`: `[a-z][a-z0-9]{2,19}`, reserved names refused |
| `runtime` | `"22"` or `"24"`. The chart maps it to an exact release (`node:24.24.0-bookworm` to build, `-bookworm-slim` to run); values can't choose an image, and the admission policy would refuse any other anyway |
| `source.repo` | `https://` on github.com, gitlab.com or codeberg.org, public |
| `source.ref` | Branch or tag; no `..`, can't start with `-` (no git option injection) |
| `source.path` | Subfolder, relative, no `..` |
| `build.script`, `start.script` | npm script names only (`build`, `start:prod`), never a shell command |
| `port` | 1024–65535 (the app runs as non-root) |
| `env` | Up to 30 plain variables, names `UPPER_CASE`, not `PORT`, `NODE_ENV`, `HOME`, `PATH`, `NODE_OPTIONS`, `NPM_CONFIG_*`, `KUBERNETES_*`. No secrets: those come through Vault in M7 |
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
- **Sized to the quota.** Build: 256 Mi request, 512 Mi limit, finishes before the app starts. App: 128 Mi
  request, 256 Mi limit. That leaves room for the database in M6 PR 3.
- **The app must listen on `PORT`.** A TCP probe on it gives the first start up to 2.5 minutes (install + build).

Demo: `examples/demo-node-app`, deployed as `demo-mohedine.mohedine.dev`.
