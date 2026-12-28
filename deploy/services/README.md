# services

Configuration of each service, deployed with the shared chart [`charts/service`](../charts/service): the Go services and,
since M8, the frontend `web`.
No YAML manifests here, only **values files**.

```
services/<service>/
├── values.yaml        shared by all environments (image repository, ingress path, database name)
├── dev/values.yaml    environment name, image tag, public host
└── prod/values.yaml
```

- The `image.tag` line in each env file is written by CI (dev) and the `promote` workflow (prod). Don't edit it by hand.
- **Adding a service** = create a new folder with these files. The Argo CD ApplicationSet (`argocd/applicationset-services.yaml`)
  discovers `deploy/services/*/*` and creates the apps `<service>-dev|prod` automatically (Git *directory generator*).
- `deployer/` (M7): gRPC only (`grpc.enabled`), dev only until deploy-api exists; `promote.yml` skips a service without a folder for the target environment.
- `web/` (M8): the Next.js frontend as static files behind nginx, at `/` of `cloud-dev.mohedine.dev` (`/api/*` still goes to
  the APIs). Its tag is written by `frontend.yml`, not by `backend.yml`. dev only until M8 PR 7. See `frontend/README.md`.
- Currently: `auth/` (skeleton: `/api/auth/version`, health probes, Postgres connection).
