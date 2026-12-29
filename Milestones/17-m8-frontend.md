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
| Look | Black background, a classic dev-tool layout (sticky nav, centred hero, framed product visual, alternating sections, feature grid, footer), charcoal with Egyptian blue `#1034A6` (buttons, surfaces), stone blue `#487BFF` (links, focus) and mint green `#2EE6A6` (the one active thing), mono labels and grey second lines in headings, isometric line drawings, Geist Sans/Mono, Lucide icons; Tailwind tokens in `globals.css` | Clean dev-tool style; layout first, details adjusted after review |
| Animation | GSAP + ScrollTrigger + SVG; everything inside a `prefers-reduced-motion: no-preference` media query | Strong scroll animations, and a still version for everyone who asks for less motion |
| Same origin | `/` → web, `/api/auth/*` → auth, `/api/deployments/*` → deploy-api (Traefik picks the longest path) | The `__Host-session` cookie only works on one origin: no CORS, no token in JavaScript |
| Security | CSP with build-time hashes, `frame-ancestors 'none'`, nothing from other hosts, non-root nginx on a read-only filesystem, no egress | It hosts the login page |

## PRs

| PR | What |
|---|---|
| 1 | **Foundation and layout**: Next.js, Tailwind, GSAP, Lucide, the design system, the full home page layout with empty animation slots (`src/ui`, `/design`), nginx with security headers and CSP hashes, the `web` service in dev, `frontend.yml` |
| 2 | **Palette and sections** (encore.dev as reference): the new palette, headings with mono labels, the isometric stack diagram, the Describe/Deploy/Run demo window, the features grid with line drawings; the v7 hero stays |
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

## PR 2: palette and sections

| What | Where |
|---|---|
| Palette: charcoal background, Egyptian blue buttons and cube lid, stone blue links and focus, mint green for the active thing; logo and icon in blue | `frontend/src/app/globals.css`, `frontend/src/ui/`, `frontend/src/app/icon.svg`, `_home/cube-3d.ts`, `_home/cube.css` |
| Headings: mono label in capitals, white title, grey second line | `frontend/src/ui/section-heading.tsx` |
| "The stack": isometric drawing of You / MyCloud / Cluster; the layer you're reading lights up in mint green | `frontend/src/app/_home/stack-diagram.tsx` |
| "How it works": tabs Describe, Deploy, Run over a simulated terminal and live status, marked as a demo | `frontend/src/app/_home/deploy-demo.tsx` |
| Custom cursor: a small stone-blue circle that grows and turns mint over links and buttons; system cursor on touch screens and with "reduce motion" | `frontend/src/ui/cursor.tsx`, `layout.tsx`, `globals.css` |
| "What you get": a grid with small isometric line drawings | `frontend/src/app/_home/line-icons.tsx`, `sections.tsx` |

The cube hero is unchanged except its colours. Done when the home page on `cloud-dev.mohedine.dev` shows the new
colours, the stack diagram lights one layer at a time while scrolling, the demo plays and stops on a click, and
the console shows no CSP violation.

### PR 2: auth pages (UI only)

| What | Where |
|---|---|
| `/register`: "Request an invite" (name, email, username, project name with its URL, description, setup with a suggestion, optional repo) and "I have a code" (the fields of `POST /api/auth/register`) | `frontend/src/app/register/`, `frontend/src/app/_auth/` |
| `/login`: email and password, then the 2FA step with the recovery-code option | `frontend/src/app/login/`, `frontend/src/app/_auth/login-form.tsx` |
| Field rules copied from the backend, with tests | `frontend/src/app/_auth/rules.ts` |
| "Get an invite" is now "Request an invite" everywhere | `frontend/src/app/_home/` |

Nothing is sent yet; each form says so. Connecting them to auth (and an inbox for requests) is a later PR.

### PR 2: legal pages

| What | Where |
|---|---|
| Imprint, Terms, Privacy Policy, Data Processing Agreement for a German, non-commercial learning project | `frontend/src/app/legal/`, `frontend/src/app/_legal/` |
| "Legal" column in the footer; nav and footer anchors work from every page (`/#how`) | `frontend/src/app/_home/content.ts`, `footer.tsx` |
| Account creation needs the Terms and DPA accepted; the invite request links the Privacy Policy | `frontend/src/app/_auth/` |
| CSP written in parts, so nginx accepts it however many pages there are | `frontend/scripts/csp.mjs` |

### PR 2: captcha (Cloudflare Turnstile)

| What | Where |
|---|---|
| `internal/captcha`: checks Turnstile tokens with Cloudflare's siteverify API (standard library only) | `backend/internal/captcha/` |
| auth: `GET /api/auth/captcha` (site key for the browser), `X-Captcha-Token` required on login and register; 400 `captcha_required` / `captcha_failed`, 503 `captcha_unavailable` | `backend/internal/auth/http.go`, `backend/cmd/auth/main.go` |
| Keys from Vault `secret/mycloud/<env>/turnstile` (`secret`, `site-key`); both empty = off | `deploy/services/auth/values.yaml` |
| Widget on sign-in, create account and invite request; CSP allows `challenges.cloudflare.com` | `frontend/src/app/_auth/turnstile.tsx`, `frontend/scripts/csp.mjs` |
| Privacy Policy section "Human check on forms"; "Runs on self-hosted Kubernetes" | `frontend/src/app/legal/privacy/`, `frontend/src/app/_home/content.ts` |
| Postman login requests send `X-Captcha-Token: {{captchaToken}}` (dummy token for dev's test keys) | `Troubleshooting/postman/` |

### Step 3: sign-in connected to auth

| What | Where |
|---|---|
| API client: same-origin fetch with the session cookie, `X-Captcha-Token`, errors as `ApiError` (auth's JSON, Traefik's 429, 502–504, network) | `frontend/src/lib/api.ts` |
| One function per auth endpoint, `safeNext` against open redirects, `useSession` shared by the page | `frontend/src/lib/auth.ts`, `session.ts` |
| `/login`: password, then 2FA code or recovery code; lockout and expiry messages; new captcha after each failure; on to `?next=` or `/apps` | `frontend/src/app/_auth/login-form.tsx` |
| `/register` "I have a code": creates the account, then `/login?created=1` | `frontend/src/app/_auth/code-form.tsx` |
| `/apps`: first page behind sign-in (`RequireSession`), account details | `frontend/src/app/apps/`, `frontend/src/app/_app/` |
| Nav: "Sign out / Your apps" when signed in | `frontend/src/app/_home/nav.tsx` |

Tested in the browser against a stand-in auth (wrong password, lockout, 2FA, expired step, `next`, open
redirect, register errors, sign out). The invite request stays a form only until step 4.

### Step 4: invite requests

| What | Where |
|---|---|
| Table `invite_requests`, one open request per email, checks copied from the Go rules | `backend/internal/auth/migrations/00005_invite_requests.sql` |
| Queries: create, list open, accept (with a new invite, one transaction), decline, delete old | `backend/internal/auth/queries/invite_requests.sql`, `store/` (sqlc) |
| Public `POST /api/auth/invite-requests` (captcha), admin list / accept / decline | `backend/internal/auth/invite_requests.go`, `http_invite_requests.go` |
| Retention: deleted when the invite is used, or 180 days after the decision | `service.go` (hourly cleanup) |
| Telegram "📩 NEW" for each request, no personal data in the message | metric `mycloud_auth_invite_requests_total`, alert `MyCloudInviteRequested`, receiver `telegram-notice` |
| Form sends the request; admin queue on `/apps` with accept (link once, prepared email) and decline | `frontend/src/app/_auth/request-form.tsx`, `frontend/src/app/_app/invite-requests.tsx` |
| Privacy Policy section 4 says what is stored and for how long | `frontend/src/app/legal/privacy/page.tsx` |

Tested: Go tests against Postgres and Redis (validation, HTTP flow, duplicate, decline, retention), promtool
rule test, amtool config check, and in the browser against a stand-in auth (send, duplicate, taken username,
admin accept, copy, mail link).
