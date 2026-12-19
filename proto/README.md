# proto

MyCloud's gRPC contracts (M7). One `.proto` file per service API; Go code is generated from them into
`backend/gen/` and committed. Why gRPC and where it is (and isn't) used: [docs/roadmap.md](../docs/roadmap.md).

```
proto/
├── buf.yaml                          buf module: lint rules (STANDARD), breaking-change rules (FILE)
├── buf.gen.yaml                      code generation → backend/gen (protoc-gen-go + protoc-gen-go-grpc)
└── mycloud/deployer/v1/deployer.proto   DeployerService: Apply, Delete, WatchStatus (stream)
```

## How gRPC works here

```mermaid
sequenceDiagram
  participant D as deploy-api (client, M7 PR 3)
  participant S as deployer (server)
  Note over D,S: both import backend/gen/mycloud/deployer/v1, generated from deployer.proto
  D->>S: HTTP/2 POST /mycloud.deployer.v1.DeployerService/Apply<br/>body: ApplyRequest as protobuf bytes, deadline 10s
  S->>S: interceptors (recover, metrics, log) → Server.Apply
  S-->>D: ApplyResponse, or a status code + details (InvalidArgument + field violations)
  D->>S: WatchStatus(app)
  S-->>D: WatchStatusResponse … WatchStatusResponse … (one HTTP/2 stream, until cancel)
```

| Idea | In this repo |
|---|---|
| **Contract first**: the API is a `.proto` file, not code | `deployer.proto`: messages (`ApplyRequest`, …) and a service with 3 methods |
| **Generated code** on both sides, so client and server can't disagree on a field | `backend/gen/mycloud/deployer/v1/deployer.pb.go` (messages), `deployer_grpc.pb.go` (client + server interfaces) |
| **Protobuf**: binary, typed, small; fields are identified by number, not name | `bytes spec_json = 2;` — the `2` is what travels; renaming the field is safe, renumbering is not |
| **HTTP/2**: one connection carries many calls; a call can stream | `WatchStatus` returns `stream WatchStatusResponse` |
| **Status codes** instead of HTTP codes | `InvalidArgument` (bad request, with `BadRequest` field violations), `Unimplemented`, `Internal`, … |
| **Deadlines** travel with the call | deploy-api sets one; the server's `ctx` is cancelled when it passes or the client leaves |
| **Interceptors** = middleware | `backend/internal/grpcserver`: panic recovery, Prometheus metrics, one log line per call |
| **Health** is a standard gRPC service | `grpc.health.v1.Health`; Kubernetes probes call it directly (`grpc:` probe) |

## Changing a contract

1. Edit the `.proto` file. Add fields with **new numbers**; never reuse or change a number, never change a
   field's type. Removing a field: `reserved 5;` and `reserved "old_name";`.
2. Generate and commit:
   ```bash
   go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
   cd proto && buf lint && buf generate
   ```
   ([install buf](https://buf.build/docs/cli/installation/); the plugins must be on `PATH`, e.g. `~/go/bin`.)
3. CI (job `proto` in `.github/workflows/backend.yml`) fails when:
   - `buf lint` finds a style problem (names, `PHASE_UNSPECIFIED = 0`, `…Request`/`…Response` per RPC, package `mycloud.<api>.v1` in a matching folder);
   - `buf breaking` finds a change that breaks existing clients against `main` (removed field or RPC, renumbered field, changed type);
   - `buf generate` gives a different `backend/gen` than the committed one.

Removing a whole `.proto` file: also delete its folder under `backend/gen/` (buf only writes files, it
doesn't remove old ones, so the `README.md` there survives a regeneration).

A change that has to break clients gets a new package (`mycloud.deployer.v2`) next to v1, never an edit of v1.

## Versions

| Tool | Version | Where |
|---|---|---|
| buf | 1.76.0 | CI (`bufbuild/buf-action`) |
| protoc-gen-go | 1.36.12 | CI + header of `deployer.pb.go`; same as the `google.golang.org/protobuf` runtime in `go.mod` |
| protoc-gen-go-grpc | 1.6.2 | CI + header of `deployer_grpc.pb.go` |
| grpc-go | 1.86.0 | `backend/go.mod` |

Bump a plugin in CI and in this table together, then `buf generate` and commit.
