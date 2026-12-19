# 16 · M7: Provisioner (microservices + gRPC)

Goal: one API call deploys a tenant app, with no hand-edited YAML. The two Argo CD Applications written by hand in
M6 (`base-<user>-<app>`, `app-<user>-<app>`) are created by a `deployer` service, behind a public `deploy-api`,
with live status. Design and reasons: [docs/roadmap.md](../docs/roadmap.md).

```mermaid
sequenceDiagram
  participant U as curl (canvas in M9)
  participant D as deploy-api
  participant P as deployer
  participant A as Argo CD
  U->>D: POST /api/deployments (spec v1)
  D->>D: deployspec.Parse, limits, store
  D->>P: gRPC Apply
  P->>P: deployspec.Parse + Render again
  P->>A: base-<user>-<app>, app-<user>-<app>
  U->>D: GET /api/deployments/{id}/events (SSE)
  D->>P: gRPC WatchStatus (stream)
  A-->>P: building → starting → running
  P-->>D: events
  D-->>U: SSE
```

| PR | What |
|---|---|
| 1 | Deployment spec v1: Go types, strict parsing, defaults, validation, mapping onto the tenant charts, JSON Schema, `specctl` |
| 2 | `proto/` with buf, `deployer` gRPC skeleton (health, metrics, `Unimplemented`), NetworkPolicy, no rights yet |
| 3 | `deploy-api`: REST, own database, per-user limits, audit log, gRPC client; `api` folded in |
| 4 | Apply and Delete for real: Applications, env prefixes, pinned chart tags, secrets to Vault, minimal RBAC |
| 5 | Live status: `WatchStatus` → SSE, metrics, alerts, Grafana row |

## PR 1: deployment spec v1

```mermaid
flowchart LR
  J[spec JSON] --> P[Parse] --> R[Render] --> V[tenant-base + tenant-app values]
  P -. same rules .- CS[charts' values.schema.json]
  P -. same rules .- SS[spec.schema.json]
```

1. **Package `backend/internal/deployspec`**: a spec is one app (one Node.js block, optionally one Postgres block
   and the wire). `Parse` decodes strictly (unknown fields, trailing data and > 64 KiB are refused), fills
   defaults and validates; `Render(spec, user, revision)` validates again and returns the values of both charts.
   The user comes from the session, never from the spec. Errors list every problem with its path.
2. **The rules are the charts' rules**: same name patterns, reserved users and apps, repo hosts, npm script names,
   ports, env names. A test reads both charts' `values.schema.json` and fails when Go and the charts drift apart,
   so deploy-api will never accept a spec Argo CD would refuse. Rules between fields (wire direction, unique ids,
   a name in both `env` and `secrets`) are checked in Go only.
3. **`spec.schema.json`**, embedded: the same contract for editors, the canvas and LLM structured output (M11).
4. **Secrets are names only**: the spec lists `STRIPE_KEY`, never its value; values go to Vault in PR 4.
5. **`backend/tools/specctl`**: `validate`, `render`, `schema`, for trying specs by hand and for CI.
6. **CI**: every valid example renders through both charts (Helm runs their schemas) and passes kubeconform;
   `demo.json` must give **exactly** the manifests of the hand-written `app-mohedine-demo`; the valid examples
   pass `spec.schema.json`.

Done when: `go test ./internal/deployspec/ ./tools/...` passes, and the CI step "Render the deployment spec
examples through the tenant charts" prints `demo.json renders the same manifests as app-mohedine-demo`.

Details, field table and mapping: [backend/internal/deployspec/README.md](../backend/internal/deployspec/README.md).
