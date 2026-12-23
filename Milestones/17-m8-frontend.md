# 17 · M8: Frontend (Next.js)

Goal: a real web UI on `cloud.mohedine.dev`: an animated home page that explains the service, invite
registration, login with 2FA, account settings and a first view of your apps. It uses only the existing REST
APIs (`auth`, `deploy-api`); the backend doesn't change. The canvas comes in M9 and builds on this.

Work happens on the branch `dev_FE`; each PR goes from `dev_FE` to `main`.

```mermaid
sequenceDiagram
  participant B as Browser
  participant T as Traefik
  participant W as web (static Next.js)
  participant A as auth
  participant D as deploy-api
  B->>T: GET cloud.mohedine.dev/
  T->>W: static page (HTML, JS, CSS)
  B->>T: POST /api/auth/login (same host)
  T->>A: login
  A-->>B: __Host-session cookie (HttpOnly)
  B->>T: GET /api/deployments (cookie)
  T->>D: after ForwardAuth
  D-->>B: your apps
```

## Design

| Part | Choice | Why |
|---|---|---|
| Service | `web`, its own microservice: `frontend/`, image `mycloud-web`, `deploy/services/web/{dev,prod}`, workflow `frontend.yml` | Frontend and backend build, deploy and fail independently |
| Framework | Next.js (App Router) + TypeScript, **static export** | Plain files: no Node server in the cluster, nothing to patch at runtime, no secrets in the frontend |
| Look | Black background, a classic dev-tool layout (sticky nav, centred hero, framed product visual, alternating sections, feature grid, footer), one violet→blue accent, Geist Sans/Mono, Lucide icons; Tailwind tokens in `globals.css` | Clean dev-tool style; layout first, details adjusted after review |
| Animation | GSAP + ScrollTrigger + SVG; everything inside a `prefers-reduced-motion: no-preference` media query | Strong scroll animations, and a still version for everyone who asks for less motion |
| Same origin | `/` → web, `/api/auth/*` → auth, `/api/deployments/*` → deploy-api (Traefik picks the longest path) | The `__Host-session` cookie only works on one origin: no CORS, no token in JavaScript |
| Security | CSP with build-time hashes, `frame-ancestors 'none'`, nothing from other hosts, non-root nginx on a read-only filesystem, no egress | It hosts the login page |

## PRs

| PR | What |
|---|---|
| 1 | **Foundation and layout**: Next.js, Tailwind, GSAP, Lucide, the design system, the full home page layout with empty animation slots (`src/ui`, `/design`), nginx with security headers and CSP hashes, the `web` service in dev, `frontend.yml` |
| 2 | **Review round** on the layout and the cube hero: changes asked for after seeing it in the browser |
| 3 | **Section animations** in the `deploy-flow`, `isolation`, `secrets` and `live-status` slots (contents decided after the review); Lighthouse 95+ |
| 4 | **Login**: API client, login, the 2FA step, logout, session guard, safe `next` redirects |
| 5 | **Registration**: invite link, username checked with the same rule as auth, errors on the right field |
| 6 | **Account and your apps**: apps with live status (SSE), 2FA setup with a QR code drawn in the browser, recovery codes, admin invites |
| 7 | **Tests, monitoring, prod**: Playwright end to end, screenshot tests, accessibility, `web` in the golden signals and alerts, `web` in prod |

## PR 1: foundation

| What | Where |
|---|---|
| Next.js (static export), TypeScript, Tailwind, GSAP, Lucide, ESLint, Prettier, Vitest | `frontend/` |
| Design tokens and components: `Button`, `Input`, `Card`, `Badge`, `StatusPill`, `GridBackground`, `Logo`; all on `/design` | `frontend/src/app/globals.css`, `frontend/src/ui/` |
| Home page: the **cube hero** (WebGL with real materials via `three`, loaded after the page; pinned on scroll: the word mark parts, the cube opens to name its five layers, closes while turning, the headline rises in), then "runs on" strip, how it works, platform rows, features grid, spec, call to action, footer; the other animation frames left empty (`AnimationSlot`) | `frontend/src/app/_home/` |
| Placeholders for `/login` and `/register` (no link leads to a 404), and the 404 page | `frontend/src/app/` |
| CSP: hashes of every inline script and style, computed after the build | `frontend/scripts/csp.mjs` |
| nginx: routes, caching, `/healthz`, `/readyz`, security headers | `frontend/nginx/` |
| Image: Node builds, `nginx-unprivileged` serves | `frontend/Dockerfile` |
| Chart `service` 0.4.0: `tmpDir` (writable `/tmp`) and `networkPolicy.denyEgress` | `deploy/charts/service/` |
| Service `web` in dev at `cloud-dev.mohedine.dev/`, rate limited, only Traefik in, nothing out | `deploy/services/web/` |
| CI: checks, image smoke test, tag in dev; `backend.yml` now bumps only its own three services | `.github/workflows/frontend.yml`, `backend.yml` |

Done when `https://cloud-dev.mohedine.dev/` shows the cube hero and the home page layout, `/design` the design system,
`/api/auth/version` still answers, the browser console shows no CSP violation, and the `web` pod runs 1/1 with a
read-only filesystem. Checks: [Troubleshooting/web.md](../Troubleshooting/web.md).
