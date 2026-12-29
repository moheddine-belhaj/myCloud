# frontend (web)

The MyCloud web UI (M8): Next.js (App Router, TypeScript) built as a **static export** and served by unprivileged
nginx. Its own service `web`, image `mycloud-web`, workflow `.github/workflows/frontend.yml`, deploy folder
`deploy/services/web/`. It never talks to the backend directly: the browser calls `/api/auth/*` and
`/api/deployments/*` on the same host, like any user. Plan: `Milestones/17-m8-frontend.md`.

## Run it

```bash
cd frontend
npm ci
npm run dev                  # http://localhost:3000 (no API behind it yet)
npm test                     # unit tests (Vitest)
npm run lint && npm run typecheck && npm run format:check
npm run build                # static files in out/, CSP in nginx/csp.conf
```

Node 24. `npm run format` fixes formatting.

## Structure

| Path                  | What                                                                                                                                                                                                                                                                                                                                                                                                     |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `src/app/`            | Pages (App Router). `layout.tsx` (fonts, black theme), `page.tsx` (home, built from `_home/`), `login/`, `register/`, `apps/` (the auth pages and the first page behind sign-in, built from `_auth/` and `_app/`, with the Turnstile captcha), `legal/` (imprint, terms, privacy, DPA), `design/` (every token and component on one page: `/design`), `not-found.tsx` (served as `404.html`), `icon.svg` |
| `src/app/_home/`      | The home page: `cube-hero` (the pinned 3D cube, `cube.css`, `cube-geometry.ts`), `stack-strip`, `stack-diagram` (the isometric layers), `deploy-demo` (the Describe/Deploy/Run window), `line-icons`, `sections` (how it works, platform, features, spec, call to action), `nav`, `footer`; texts and links in `content.ts`                                                                              |
| `src/ui/`             | The design system: `Button`, `Input`, `Card`, `Badge`, `StatusPill`, `Container`, `Cursor`, `SectionHeading`, `Textarea`, `AnimationSlot`, `ComingSoon`, `GridBackground`, `Logo`, `cn`; tests in `ui.test.tsx`                                                                                                                                                                                          |
| `src/lib/`            | Talking to the API: `api.ts` (fetch wrapper, `ApiError`), `auth.ts` (one function per auth endpoint, `safeNext`), `session.ts` (`useSession`); tests in `api.test.ts`. See [API client](#api-client)                                                                                                                                                                                                     |
| `src/app/globals.css` | Tailwind and the design tokens (`@theme`)                                                                                                                                                                                                                                                                                                                                                                |
| `scripts/csp.mjs`     | Builds the Content-Security-Policy after `next build` (see below); tests in `csp.test.mjs`                                                                                                                                                                                                                                                                                                               |
| `nginx/`              | `default.conf` (the server) and `security-headers.conf`                                                                                                                                                                                                                                                                                                                                                  |
| `Dockerfile`          | Two stages: Node builds, nginx serves                                                                                                                                                                                                                                                                                                                                                                    |

## Design system

Charcoal background, lots of space, three brand colours, laid out like a dev-tool site (encore.dev was the
reference). Tokens live in `src/app/globals.css` and become Tailwind utilities (`bg-surface`, `text-muted`,
`border-line`, …):

| Token                                                  | Value                              | Use                                                       |
| ------------------------------------------------------ | ---------------------------------- | --------------------------------------------------------- |
| `bg`, `surface`, `surface-2`                           | `#0b0c0f`, `#111317`, `#181b21`    | page (charcoal, not pure black), cards, inputs and pills  |
| `fg`, `muted`, `faint`                                 | `#f4f5f7`, `#9a9fab`, `#80858f`    | text: main, secondary (and the grey second line), labels  |
| `line`, `line-strong`                                  | white at 8 % and 16 %              | hairline borders                                          |
| `brand`, `brand-hover`                                 | `#1034a6` Egyptian blue, `#1a45cc` | primary buttons, the cube's lid, glows; **never text**    |
| `accent`, `accent-fg`                                  | `#487bff` stone blue, `#9db8ff`    | focus ring, links, numbers in code; `accent-fg` for text  |
| `signal`                                               | `#2ee6a6` mint green               | the one active thing: the lit layer, the open tab, a glow |
| `pending`, `building`, `starting`, `running`, `failed` |                                    | deployment phases, the same names the deployer sends (M7) |

Egyptian blue is too dark to read on charcoal (about 2:1), so it only fills surfaces. Mint green marks what is
active or alive: the lit layer, the open tab, and the `running` phase (same colour). Red is kept for `failed`
only, so nothing on the page looks like an error.

Headings (`SectionHeading`): a small mono label in capitals (`label`), a white title whose second line is grey
(`sub`), then one intro line. Hierarchy comes from type size and hairlines, not boxes. Line drawings are
isometric wireframes (`_home/stack-diagram.tsx`, `_home/line-icons.tsx`).

Fonts: Geist Sans and Geist Mono (package `geist`), bundled into the build, so no request leaves the site.
Utilities: `bg-dots` (the canvas grid). `/design` shows all of it. Icons: `lucide-react` (bundled, tree-shaken).

## Animations

- **GSAP** (`gsap`, `@gsap/react`, `ScrollTrigger`) drives the cube hero. The sections below it don't fade in on
  scroll: one strong animation, and the rest of the page is still (a design review found every section fading up
  to be a template habit). Every animation runs inside
  `gsap.matchMedia("(prefers-reduced-motion: no-preference)")`, so visitors who ask for less motion get the page
  still and fully visible; `globals.css` stops CSS animations for them too.
- **Animation slots**: the explaining animations in the platform rows aren't built yet. `AnimationSlot name="…"`
  reserves each one's frame at its final size (`isolation`, `secrets`, `live-status`), so the layout doesn't move
  when an animation replaces it. The `deploy-flow` slot is now the deploy demo (below).

## The stack diagram

`_home/stack-diagram.tsx`, section "The stack" under the hero. An isometric SVG of three slabs: **You** (repo and
spec), **MyCloud** (provisioning, networking, policies, secrets), **Cluster** (k3s, Argo CD, Vault,
Prometheus). The drawing is computed from a unit slab (`xy` projects x, y, z to the page), so changing `scale`,
`thick` or `gap` redraws it.

On desktop the drawing stays in place (`sticky`) while the three texts scroll past. An `IntersectionObserver`
watches the middle of the screen: the text there is the active one, its slab turns mint green with a soft glow, its
label goes white, and the other texts fade. No GSAP, no pin; with "reduce motion" the colours switch without a
fade. On a phone the drawing sits above the texts. Texts: `stackLayers` in `content.ts`.

## The deploy demo

`_home/deploy-demo.tsx`, section "How it works". Three tabs, **Describe**, **Deploy**, **Run** (`steps` in
`content.ts`), over a window with a simulated terminal on the left and the deployment status on the right; a
mint-green glow sits under the window. The window says "Demo · simulated": nothing in it calls the API.

It plays by itself: every 1.4 s the status moves one phase (pending → building → starting), and after four
steps the next tab opens. Clicking a tab stops the autoplay. With "reduce motion" it doesn't play; a clicked tab
shows its end state. The terminal lines are in `terminal` at the top of the file.

## Auth pages

`/register`, `/login` and `/apps`, built from `src/app/_auth/` and `src/app/_app/`. Sign-in, the 2FA step,
creating an account with a code, and signing out talk to auth (M8 step 3). The invite request is sent to auth
and reviewed by the admin on `/apps` (M8 step 4, see [Invite requests](#invite-requests)).

| Page                                             | What it has                                                                                                                                                                                                                                                                                                                                                                                         |
| ------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `/register`, tab **Request an invite** (default) | Full name, email, username, project name (with the URL it would get, `<project>-<username>.mohedine.dev`), what it does, what it runs on, an optional GitHub repo. The setups match what the platform runs today (Node.js 24, Next.js, PostgreSQL 18) plus "something else"; the description suggests one (`suggestStack` in `stacks.ts`, by keywords). Sent with `POST /api/auth/invite-requests`. |
| `/register`, tab **I have a code**               | `POST /api/auth/register` with invite code, email, username, password. A link with `?code=…` fills the code and opens this tab; `#code` opens it empty. On success: `/login?created=1` ("Your account is ready").                                                                                                                                                                                   |
| `/login`                                         | `POST /api/auth/login`, then, for accounts with 2FA, `POST /api/auth/login/totp` (6-digit code or recovery code). Afterwards to `?next=` or `/apps`.                                                                                                                                                                                                                                                |
| `/apps`                                          | Only when signed in: greeting and account (email, username, role, 2FA). Admins also see the invite requests. The app list comes with the dashboard.                                                                                                                                                                                                                                                 |

The field rules in `rules.ts` copy the backend's, so a form never sends what the API refuses: usernames and
project names are 3–20 lowercase letters or digits starting with a letter, not reserved (`deployspec`);
passwords 12–128 characters; recovery codes 16 characters `a–z`, `2–7`. Tests: `rules.test.ts`.

A field's error clears as soon as you edit it. Passwords have a show/hide button instead of a "repeat"
field.

### API client

`src/lib/api.ts`: `api(path, {method, body, captcha})` calls the API on the same origin, so the
`__Host-session` cookie goes along by itself and nothing about the session is kept in JavaScript or browser
storage. It sends JSON, the captcha token in `X-Captcha-Token`, and `cache: "no-store"`.

Errors become `ApiError {status, code, message, retryAfter}`:

| Answer                                  | `code`                                                                                        | Shown                                                                                             |
| --------------------------------------- | --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| auth's JSON `{error, message}`          | auth's code (`invalid_credentials`, `invalid_code`, `too_many_attempts`, `captcha_failed`, …) | auth's message; for `too_many_attempts` "Too many tries. Wait about N minutes" from `Retry-After` |
| 429 without JSON (Traefik's rate limit) | `too_many_requests`                                                                           | "Too many requests. Wait a moment and try again."                                                 |
| 502, 503, 504 without JSON              | `unavailable`                                                                                 | "MyCloud can't be reached right now."                                                             |
| no answer at all                        | `network`                                                                                     | "No connection."                                                                                  |

`src/lib/auth.ts` has one function per endpoint (`login`, `loginCode`, `register`, `logout`, `me`) and
`safeNext`. `src/lib/session.ts` keeps who is signed in for the whole page: `useSession()` asks
`GET /api/auth/me` once (`loading` → `in` with the user, `out`, or `error`), and every component that uses it
gets the same answer. Tests: `api.test.ts`.

### Sign in

```mermaid
sequenceDiagram
    participant P as /login
    participant A as auth
    P->>A: POST /api/auth/login (email, password, X-Captcha-Token)
    alt no 2FA
        A-->>P: 204 + __Host-session
    else 2FA on
        A-->>P: 200 {mfaRequired:true} + __Host-mfa (5 min)
        P->>A: POST /api/auth/login/totp {code}
        A-->>P: 204 + __Host-session
    end
    P->>A: GET /api/auth/me
    A-->>P: user
    P->>P: go to ?next= or /apps
```

- **After a failed try** the widget is rendered again (`key` changes), because a Turnstile token works once.
- **`mfa_expired`** (the 5 minutes for the code ran out): back to the password step with a short message.
- **`?next=`** is kept only if it is a path on this site: `//host`, `https://…`, `/\host` and the auth pages
  themselves fall back to `/apps` (`safeNext`, no open redirect).
- **Already signed in:** `/login` goes straight on.
- **Pages behind sign-in** use `RequireSession` (`_app/require-session.tsx`): checking → the page, or
  `/login?next=<this page>`; if auth can't be reached, a "Try again" instead of a redirect loop. This only
  decides what the page shows: the API checks the session on every call.
- **Nav:** "Sign in / Request an invite", or "Sign out / Your apps" once signed in. Sign out calls
  `POST /api/auth/logout` and loads the home page fresh.

### Invite requests

`_auth/request-form.tsx` sends the form with a captcha token (action `invite-request`). Field errors from auth
appear under their field (`username_taken`, `invalid_repo`, …); `request_pending` above the button. After
sending, the page says "Request sent" and nothing else: no promise of a date.

`_app/invite-requests.tsx` is the admin's queue on `/apps`, rendered only for `role === "admin"`:

- Each card shows name, email, the URL the project would get, the setup and the description.
- **Accept and create invite** calls `/accept` and shows the link `/register?code=…` **once** (auth keeps only
  the code's hash). "Copy link" copies it; "Write the email" opens the mail app with the address, subject and a
  short text signed with the operator's name (`site.ts`).
- **Decline** asks once more ("Yes, decline" / "Cancel") because it can't be undone. Nothing is sent to the
  person.
- Without 2FA on the admin account, auth answers `totp_required` and the queue says to turn 2FA on.

The backend side (routes, rules, retention, the Telegram alert) is in
[backend/internal/auth/README.md](../backend/internal/auth/README.md#invite-requests).

### Signed in on /register

While someone is signed in, `/register` shows "You're signed in as …" instead of the forms, with **Sign out and
continue** and **Back to your apps**.

Why: an admin who opened an invite link in his own browser created the new account, was sent to
`/login?created=1`, and that page saw the admin session and moved on to the admin's `/apps`. The account
existed, but nobody was signed in to it, and it looked like the link had led to the admin page. One browser
holds one session, so a new account is only made after signing out.

"Sign out and continue" keeps the URL, so `?code=…` stays filled in. The admin queue says to try a link in a
private window.

### Captcha

The three forms (sign-in, create account, request an invite) show Cloudflare Turnstile when auth has it on.
`_auth/turnstile.tsx`, no npm package: it loads Cloudflare's script itself.

1. `GET /api/auth/captcha` once per page load. `{"siteKey":""}`, a 404 or an error means off: no widget (a local
   preview has no auth, so it shows none). The server still decides: with the captcha on, a request without a
   token gets `400 captcha_required`.
2. With a site key: load `https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit` once, render the
   widget (`theme: dark`, `size: flexible`, `action` = `login`, `register` or `invite-request`).
3. The form gets `{required, token}` through `onChange`. Submitting while `required` and no token shows "Complete
   the human check first." An expired token (after 300 s) empties the token again.
4. If the script can't load (a blocker, no network), the widget says so and the form stays blocked.

Tokens work once: after a failed submit, give `<Turnstile>` a new `key` to get a fresh one (step 3 of M8 does
this when the forms call the API). The token goes in the header `X-Captcha-Token`, see
[backend/internal/auth/README.md#captcha](../backend/internal/auth/README.md#captcha). The CSP allows
`https://challenges.cloudflare.com` in `script-src` and `frame-src` (`scripts/csp.mjs`).

## Legal pages

`/legal/imprint`, `/legal/terms`, `/legal/privacy`, `/legal/dpa`, built from `src/app/_legal/` and linked in the
footer (column "Legal"). Written for German law and for what MyCloud is: a free, non-commercial learning project
run by one person.

| Page                      | What it covers                                                                                                                                                                                                                                                                |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Imprint                   | Provider identification (§ 5 DDG), responsible for content (§ 18 MStV), consumer dispute line (§ 36 VSBG)                                                                                                                                                                     |
| Terms                     | Free learning project, no availability or backups, invite rules, acceptable use, ending, liability limited to intent and gross negligence (§§ 521, 599 BGB), German law                                                                                                       |
| Privacy Policy            | Art. 13 GDPR: controller, where data lives (home servers, Contabo VPS for Vault only, Cloudflare), logs and metrics (7 days), account data, sign-in limits (15–60 min), cookies (strictly necessary only, § 25 TDDDG), rights, supervisory authority (LfDI Baden-Württemberg) |
| Data Processing Agreement | Art. 28 GDPR for personal data inside users' apps: instructions, security measures, sub-processors (Cloudflare, Contabo, GitHub), breach notice, deletion                                                                                                                     |

The operator's name, city (no street address, on purpose) and email are in one place: `src/app/_legal/operator.ts`. **Set a real email
before going live**; the imprint must have one. Change `updated` whenever a text changes.

The texts state facts about the platform. When one of these changes, update the matching page in the same PR:

| Fact                                                           | Where it comes from                                                                |
| -------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| Logs and metrics kept 7 days                                   | `deploy/platform/monitoring/values-loki.yaml`, `values-kube-prometheus-stack.yaml` |
| Sessions 7 days; sign-in limits 15 min and 1 h                 | `backend/internal/auth/service.go`, `ratelimit.go`                                 |
| Password hashing, encrypted TOTP secret, hashed recovery codes | `backend/internal/auth/migrations/`                                                |
| Sub-processors (Cloudflare, Contabo, GitHub)                   | `deploy/platform/cloudflared/`, Vault on the VPS, GHCR                             |
| No backups of tenant databases                                 | `deploy/charts/tenant-base/`                                                       |

Creating an account needs a ticked box accepting the Terms and the DPA; the invite request links the Privacy
Policy. These texts are written carefully but are not legal advice.

## The cursor

`src/ui/cursor.tsx`, mounted once in `layout.tsx`, so every page has it. On a mouse the system pointer is
replaced by a small stone-blue circle (20 px) that follows it closely. Over links, buttons and tabs it grows and
turns mint; on click it shrinks; over text fields it disappears and the normal I-beam shows. It moves with
`requestAnimationFrame` and transforms only, and the following is time-based, so it feels the same at 60 and
144 Hz.

The system pointer is hidden only once the custom one is drawing (class `has-cursor` on `<html>`, rules in
`globals.css`), so if JavaScript fails the normal cursor stays. Touch screens (`pointer: coarse`) and "reduce
motion" keep the system cursor. To make any element grow the ring, give it `data-cursor="hover"`.

## The cube hero

`_home/cube-hero.tsx`: the first screen. A layered cube in the middle of the word mark "MY · CLOUD". At rest it
doesn't turn: it floats, and its slabs drift a little apart and settle again (top slabs a bit more), like it's
breathing. It only turns while you scroll. It is **WebGL** (`three`, in `_home/cube-3d.ts`), with physically based materials so it reads
as a real object: a glossy Egyptian-blue lid (clearcoat), brushed metal, glass that refracts what's inside it
(transmission), graphite, a dark base; lit by a generated studio environment (`RoomEnvironment`, so no image or HDR file is
downloaded). Engravings, LEDs, the dot grid and the pulse line are drawn on small canvases at start-up and used as
bump and glow maps, so the CSP stays strict. `three` is loaded after the page (dynamic `import()`), so it doesn't
slow down the first paint; the canvas fades in when it's ready.

| Slab | Look                                                   | Label           |
| ---- | ------------------------------------------------------ | --------------- |
| 1    | Egyptian-blue lid, engraved logo and browser outline   | Web apps        |
| 2    | brushed metal with server bays and blue LEDs           | Backend & APIs  |
| 3    | glass with a chrome knot and a mint-green core inside  | AI assistant    |
| 4    | graphite with an engraved Git branch and glowing nodes | DevOps & GitOps |
| 5    | dark metal with a dot grid and a glowing pulse line    | Monitoring      |

Scrolling pins the section for 2.6 screens and scrubs one GSAP timeline (`scrub: 1`, so it follows the scroll
both ways and comes back to the first frame when you scroll back up). The floating fades out as soon as the cube
starts to open, so scrolling takes over smoothly:

1. The two words slide apart and fade, the intro text fades.
2. The cube moves left, opens (`CubeState.open` 0 → 1) and turns an eighth. The labels fade in one by one in a
   column to its right, each at the height its slab has when the cube is fully open (`labelRow`, projected once
   from the 3D scene and again on resize). They don't follow the slabs: they sit level with them.
3. A short hold, then the labels fade, the cube closes, turns another eighth and moves back to the centre.
4. The headline "Deploy from Git. Watch it come alive." and the invite button rise in under the cube; the pin
   ends and the page continues.

The intro animation on load moves wrappers (`[data-enter]`), never the elements the scroll timeline drives, and
the timeline sets its start values explicitly (`fromTo`), so reloading halfway down the page or scrolling back up
always lands on the right frame.

With "reduce motion" on, nothing moves: one still frame (word mark, closed cube, intro). Without WebGL, the CSS
cube (`cube.css`, six faces per slab) stands in, closed, and the labels sit at fixed heights. Rendering pauses while the hero is off screen. To change a slab's look, edit its material in `buildSlabs` (`cube-3d.ts`); its
height, in `cube-geometry.ts`.

## Security headers

nginx sends on every page (`nginx/security-headers.conf`):

| Header                                                                                                                                                                          | Value                                                                                                                                                                                                                             |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Content-Security-Policy`                                                                                                                                                       | `default-src 'self'`; scripts only from this site plus the **hashes** of Next.js' inline scripts; no `unsafe-inline` or `unsafe-eval` for scripts; `frame-ancestors 'none'`; `connect-src 'self'` (the APIs are on the same host) |
| `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy`, `Strict-Transport-Security` | the usual hardening                                                                                                                                                                                                               |

Why hashes: a static export has no server to add a fresh nonce per request, but Next.js writes small inline
`<script>` tags into every page. `scripts/csp.mjs` reads every `.html` in `out/`, hashes each inline script and
style (sha256), and writes `nginx/csp.conf`. Every page adds hashes, and nginx refuses a quoted value longer
than 4096 characters, so the policy is written in parts of at most 3000 characters (`set $csp_0 "…"; set $csp_1
"…";`) and joined in `set $csp "$csp_0$csp_1…";` (`nginxConf`, tested in `csp.test.mjs`). The hashes change
with every build, which is why the file is generated and not in Git. Styles that GSAP sets as `style="…"` attributes need
`style-src-attr 'unsafe-inline'`; that allows CSS only, never script.

## nginx

`nginx/default.conf`, on port 8080:

- `try_files $uri $uri.html $uri/index.html =404`: `/design` serves `design.html`; unknown paths get `404.html`.
- `/_next/static/` (file names contain a content hash): cached for a year, `immutable`. HTML: `no-cache`, so a new
  deploy shows at once.
- `/healthz`, `/readyz`: answered by nginx itself (the chart's probes). `/version.txt`: the image tag, written in the build stage (the nginx stage runs as user 101 and can't write into `/usr/share/nginx/html`).
- Every location that sends files includes `security-headers.conf`, because nginx drops server-level
  `add_header` lines in a location that has its own.

## Container

`Dockerfile`: `node:24-alpine` runs `npm ci` and `npm run build`; `nginxinc/nginx-unprivileged:stable-alpine` gets
`out/` and the config. In the cluster it runs as user 65532 with a read-only filesystem; nginx writes its pid and
temp files to `/tmp`, an `emptyDir` from the chart's `tmpDir: true`. The NetworkPolicy lets only Traefik in and
nothing out (`networkPolicy.denyEgress`). Chart options: `deploy/charts/service/README.md#static-sites-m8`.

Try it locally:

```bash
docker build -t mycloud-web:local frontend
docker run --rm --read-only --tmpfs /tmp --user 65532:65532 -p 8080:8080 mycloud-web:local
curl -sI localhost:8080/ | grep -i content-security-policy
```

## Adding a page

Create `src/app/<path>/page.tsx`; `npm run build` exports it as `<path>.html` and adds its inline scripts to the
CSP. Components go in `src/ui/` with a test. No other hosts: fonts, images and scripts are bundled or served from
this site, or the CSP blocks them.
