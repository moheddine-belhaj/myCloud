# demo-node-app

The demo tenant app of MyCloud (M6). Node.js standard library plus the `pg` driver for a visitor counter.
Deployed through deploy-api with the spec `backend/internal/deployspec/testdata/valid/demo.json` as
`demo-mohedine.mohedine.dev` (since M7 PR 7c; in M6 the Applications were written by hand). The deployer makes
`base-mohedine-demo` and `app-mohedine-demo`, and chart `tenant-app` clones only this folder of the repo
(`source.path`). Steps: `Troubleshooting/deployer.md` §8.

- `GET /` – a page with the greeting (`GREETING`), the visit number, Node.js version, pod name and uptime.
  With `DATABASE_URL` (the wire) each visit is a row in `visits` (created at start); without it the page says
  "No database wired"; if Postgres is down it says "Database not reachable" and keeps serving.
- `GET /healthz` – `{"status":"ok"}`.
- Listens on `PORT` (set by the chart), logs one JSON line per event, stops cleanly on `SIGTERM`.

```bash
npm ci
npm test                                               # node --test; the Postgres test is skipped
TEST_DATABASE_URL=postgres://user@localhost/db npm test  # with a real Postgres
PORT=3000 npm start           # http://localhost:3000
```
