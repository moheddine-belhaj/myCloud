# kube

A minimal Kubernetes API client for the deployer (M7 PR 4a): **server-side apply** and **delete** of one object,
over plain HTTPS with the pod's ServiceAccount. About 150 lines instead of client-go.

| | |
|---|---|
| `InCluster()` | API server from `KUBERNETES_SERVICE_HOST`/`PORT`, CA from `/var/run/secrets/kubernetes.io/serviceaccount/ca.crt`, TLS ≥ 1.2, 15 s timeout |
| `Apply(ctx, path, obj, fieldManager)` | `PATCH <path>?fieldManager=…&force=true`, `Content-Type: application/apply-patch+yaml` (JSON is valid YAML). Creates the object or updates the fields this manager owns |
| `Delete(ctx, path)` | `DELETE` with `propagationPolicy: Background`; a missing object (`404`) is success, so deleting twice is fine |
| `List(ctx, path, labelSelector)` | `GET` a collection: its items and `resourceVersion` (M7 PR 5a) |
| `Watch(ctx, path, labelSelector, resourceVersion, fn)` | `GET ?watch=1` from that version: every `ADDED`/`MODIFIED`/`DELETED`/`BOOKMARK` event to `fn`, until the API server closes the watch (`timeoutSeconds=300`, then `nil`: list and watch again). `410 Gone` (version too old) is `ErrGone`. Watches use a second HTTP client without the 15 s timeout |
| `StatusError` | any non-2xx answer: HTTP code plus the API server's `reason` and `message` |

## Why no client-go

The deployer makes a few kinds of calls on two resources. client-go would add dozens of modules, a code generator or
`unstructured` types, and a much bigger image, for nothing the deployer uses. If MyCloud later needs watches with
reconnects and caches (an operator, M8+), client-go or controller-runtime is the right tool then.

## Why server-side apply

- **Idempotent**: the same request creates or updates, so `Apply` needs no "get, then create or update" and a
  retry after a timeout is safe.
- **Ownership**: the API server records which fields `mycloud-deployer` set. `force=true` takes them back if
  someone edited them by hand; fields others own (Argo CD's `status`, `operation`) are left alone.
- **No read rights needed**: the Role only has `create`, `patch`, `delete`.

## Token rotation

The kubelet mounts a projected token that it renews about every hour. `Client` reads the token file on **every**
request, so a renewed token is used at once and the pod never needs a restart.
