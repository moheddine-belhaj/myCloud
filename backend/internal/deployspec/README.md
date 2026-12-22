# deployspec

Deployment spec v1 (M7 PR 1): the one contract between the canvas, the LLM and the deployment services.
A spec describes **one app**: a Node.js service, optionally a Postgres database, and the wire between them.
This package parses it, fills defaults, validates it, and maps it onto the values of the two tenant charts
(`deploy/charts/tenant-base`, `deploy/charts/tenant-app`). No Kubernetes, no network: pure Go, standard library only.

```mermaid
flowchart LR
  C[canvas / LLM / curl] -->|JSON| P[Parse<br/>strict decode · defaults · Validate]
  P --> S[Spec]
  S --> R["Render(spec, user, env, revision)<br/>validates again"]
  R --> B[tenant-base values]
  R --> A[tenant-app values]
  R --> X[secret names → Vault, PR 4b]
```

## Example

```json
{
  "version": 1,
  "name": "shop",
  "services": [
    {
      "id": "api",
      "type": "node",
      "runtime": "22",
      "repo": "https://gitlab.com/someone/shop-api",
      "ref": "v1.4.0",
      "path": "services/api",
      "build": "build",
      "start": "serve:prod",
      "port": 8080,
      "env": { "LOG_LEVEL": "info" },
      "secrets": ["STRIPE_KEY"],
      "public": true
    },
    { "id": "db", "type": "postgres", "version": "17" }
  ],
  "wires": [{ "from": "api", "to": "db" }]
}
```

More in `testdata/valid/` (`demo.json` is the demo tenant: the values of M6's hand-written demo, pinned by
`TestRenderDemo`; since M7 PR 7c the prod demo is deployed from it) and refused ones in
`testdata/invalid/`.

## Fields

| Field | Type | Default | Rule |
|---|---|---|---|
| `version` | number | required | `1` |
| `name` | string | required | app name: 3–20 of `a-z0-9`, starting with a letter; not reserved (`www`, `cloud`, `api`, `grafana`, …) |
| `services` | array | required | 1–2 blocks: exactly one `node`, at most one `postgres` |
| `services[].id` | string | required | 1–20 of `a-z0-9-`, unique in the spec |
| `services[].type` | string | required | `node` or `postgres` |
| `wires` | array | none | at most one, from the `node` block to the `postgres` block |

`node` block:

| Field | Default | Rule |
|---|---|---|
| `runtime` | `"24"` | `"22"` or `"24"` (the exact image is fixed in the chart) |
| `repo` | required | `https://github.com\|gitlab.com\|codeberg.org/<owner>/<repo>` |
| `ref` | `main` | branch or tag; no `..`, can't start with `-` (no git options) |
| `path` | `""` | folder with `package.json`; relative, no `..` |
| `build` | `""` | npm script name run after install; empty = none |
| `start` | `start` | npm script name that starts the server |
| `port` | `3000` | 1024–65535; the app listens on `process.env.PORT` |
| `env` | none | ≤ 30 variables, names `A-Z0-9_`; values ≤ 1024 bytes; not `PORT`, `NODE_ENV`, `HOME`, `PATH`, `NODE_OPTIONS`, `DATABASE_URL`, `NPM_CONFIG_*`, `KUBERNETES_*` |
| `secrets` | none | ≤ 20 **names** (same rules as env), unique, not also in `env`. Values never enter the spec: they go to Vault (M7 PR 4b) |
| `public` | `true` | Ingress on `<name>-<user>.mohedine.dev` |

`postgres` block: `version` `"17"` or `"18"` (default `"18"`); any `node` field on it is an error.

Unknown fields are errors (a spec can't sneak in `"image"`), so is data after the JSON and a spec over 64 KiB.

## Errors

`Parse` and `Render` return `deployspec.Errors`: every problem at once, each with a path into the spec, so
deploy-api can answer `422` with the full list and the canvas can mark the block.

```
services[0].port: must be between 1024 and 65535; wires[0]: a wire goes from a "node" service to a "postgres" service
```

## Mapping to the charts

`Render(spec, user, env, revision)` takes the owner from the session (ForwardAuth), never from the spec, the
environment from the deployer (`""` in prod, or `dev`) and the revision from deploy-api (bumped on every
redeploy).

The environment decides the names, the same in Go (`Namespace`, `Host`) and in both charts' helpers:

| env | namespace | host |
|---|---|---|
| `""` (prod) | `t-<user>-<app>` | `<app>-<user>.mohedine.dev` |
| `dev` | `t-dev-<user>-<app>` | `<app>-<user>-dev.mohedine.dev` |

Labels and Vault spell prod out (`EnvLabel`): the label `mycloud.dev/tenant-env` is `prod` or `dev`, and the
tenant's secrets live at `SecretPath` = `tenants/<prod|dev>/<user>/<app>`.

So the dev and prod deployers can never write the same tenant, and the host stays one level under
`mohedine.dev` (the Cloudflare certificate covers `*.mohedine.dev` only).

| Spec | tenant-base | tenant-app |
|---|---|---|
| user (session) | `user` | `user` |
| env (deployer) | `environment` | `environment` |
| `name` | `app` | `app` |
| node `runtime`, `repo`/`ref`/`path`, `build`, `start`, `port`, `env`, `public` | | `runtime`, `source.*`, `build.script`, `start.script`, `port`, `env`, `public` |
| a `postgres` block | | `database.enabled: true`, `database.version` |
| a wire | | `database.wire: true` |
| revision (deploy-api) | | `revision` |
| | | `domain: mohedine.dev` (fixed) |
| node `secrets` | | `secrets` (names only); the deployer stores the values in Vault at `SecretPath` and sets `secretsVersion` (M7 PR 4b) |

## Three copies of the rules, one authority

| Copy | Used by | Kept in line by |
|---|---|---|
| Go (`validate.go`) | deploy-api and the deployer (both validate) | the authority |
| `spec.schema.json` (embedded, `Schema()`) | editors, the canvas, LLM structured output (M11) | `TestSpecSchemaMatchesRules`; CI checks the valid examples against it |
| the charts' `values.schema.json` | Helm and Argo CD, the last line | `TestRulesMatchTenantCharts`, `TestRenderedValuesFitTenantApp`; CI renders every valid example through both charts |

The JSON Schema can't express rules between fields: unique ids, wire direction, unknown wire ends, a name in
both `env` and `secrets`. Only `Validate` checks those, which is why the deployer validates again (PR 4).

## specctl

A developer and CI tool in `backend/tools/specctl` (never built into an image):

```bash
cd backend
go run ./tools/specctl validate internal/deployspec/testdata/valid/*.json
go run ./tools/specctl render -user mohedine -revision 2 -chart app internal/deployspec/testdata/valid/demo.json
go run ./tools/specctl schema
```

`render` prints JSON that Helm takes as a values file:
`go run ./tools/specctl render -user mohedine -chart app spec.json | helm template t ../deploy/charts/tenant-app -f -`.
