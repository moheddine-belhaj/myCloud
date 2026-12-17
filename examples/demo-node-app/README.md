# demo-node-app

The demo tenant app of MyCloud (M6). Node.js standard library only, no dependencies, so `npm ci` is instant.
Deployed by chart `tenant-app` as `demo-mohedine.mohedine.dev` (Application `app-mohedine-demo` in
`deploy/argocd/tenants.yaml`); the chart clones only this folder of the repo (`source.path`).

- `GET /` – a page with the greeting (`GREETING`), Node.js version, pod name and uptime.
- `GET /healthz` – `{"status":"ok"}`.
- Listens on `PORT` (set by the chart), logs one JSON line per event, stops cleanly on `SIGTERM`.

```bash
npm test                      # node --test
PORT=3000 npm start           # http://localhost:3000
```
