# deployer

The `DeployerService` implementation (contract: `proto/mycloud/deployer/v1/deployer.proto`), run by
`cmd/deployer`.

M7 PR 2 is the skeleton: each method validates its request completely, then answers `Unimplemented`.

| Method | Validates | Then |
|---|---|---|
| `Apply` | `app` (user and app names), `spec_json` (`deployspec.Parse`), spec name = `app.app`, `revision`, `secrets` (only names the spec lists, non-empty, ≤ 4 KiB) | `Unimplemented` until PR 4 |
| `Delete` | `app` | `Unimplemented` until PR 4 |
| `WatchStatus` | `app` | `Unimplemented` until PR 5 |

A bad request gets `InvalidArgument` with a `google.rpc.BadRequest` detail listing every field violation
(`app.user`, `spec_json.services[0].port`, `secrets.STRIPE_KEY`, …), so deploy-api can answer `422` with
the same list. Messages name a secret, never its value.

The deployer validates even though deploy-api already did: it is the only service with rights in the
cluster (from PR 4), so it trusts no caller. `CheckApply` returns the chart values (`deployspec.Release`)
that PR 4 puts into the Argo CD Applications.
