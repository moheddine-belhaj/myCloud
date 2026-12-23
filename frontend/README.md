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

| Path                  | What                                                                                                                                                                                                                                                                      |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `src/app/`            | Pages (App Router). `layout.tsx` (fonts, black theme), `page.tsx` (home, built from `_home/`), `login/` and `register/` (placeholders until PR 4 and 5), `design/` (every token and component on one page: `/design`), `not-found.tsx` (served as `404.html`), `icon.svg` |
| `src/app/_home/`      | The home page: `cube-hero` (the pinned 3D cube, `cube.css`, `cube-geometry.ts`), `stack-strip`, `sections` (how it works, platform, features, spec, call to action), `nav`, `footer`; texts and links in `content.ts`                                                     |
| `src/ui/`             | The design system: `Button`, `Input`, `Card`, `Badge`, `StatusPill`, `Container`, `SectionHeading`, `AnimationSlot`, `ComingSoon`, `GridBackground`, `Logo`, `cn`; tests in `ui.test.tsx`                                                                                 |
| `src/app/globals.css` | Tailwind and the design tokens (`@theme`)                                                                                                                                                                                                                                 |
| `scripts/csp.mjs`     | Builds the Content-Security-Policy after `next build` (see below); tests in `csp.test.mjs`                                                                                                                                                                                |
| `nginx/`              | `default.conf` (the server) and `security-headers.conf`                                                                                                                                                                                                                   |
| `Dockerfile`          | Two stages: Node builds, nginx serves                                                                                                                                                                                                                                     |

## Design system

Dark by default, one accent, lots of space. Tokens live in `src/app/globals.css` and become Tailwind utilities
(`bg-surface`, `text-muted`, `border-line`, …):

| Token                                                  | Use                                                       |
| ------------------------------------------------------ | --------------------------------------------------------- |
| `bg`, `surface`, `surface-2`                           | page, cards, inputs and pills                             |
| `fg`, `muted`, `faint`                                 | text: main, secondary, hints                              |
| `line`, `line-strong`                                  | hairline borders                                          |
| `accent` → `accent-2`                                  | violet → blue: primary buttons, glows, the gradient text  |
| `pending`, `building`, `starting`, `running`, `failed` | deployment phases, the same names the deployer sends (M7) |

Fonts: Geist Sans and Geist Mono (package `geist`), bundled into the build, so no request leaves the site.
Utilities: `bg-dots` (the canvas grid), `text-gradient`. `/design` shows all of it.

Black background, white primary buttons, no gradient text, no arrows glued to buttons, no tracked-caps labels
above headings: hierarchy comes from type size and hairlines, not containers. The violet accent is for the cube
and code highlights. Icons: `lucide-react`
(line icons, bundled, tree-shaken).

## Animations

- **GSAP** (`gsap`, `@gsap/react`, `ScrollTrigger`) drives the cube hero. The sections below it don't fade in on
  scroll: one strong animation, and the rest of the page is still (a design review found every section fading up
  to be a template habit). Every animation runs inside
  `gsap.matchMedia("(prefers-reduced-motion: no-preference)")`, so visitors who ask for less motion get the page
  still and fully visible; `globals.css` stops CSS animations for them too.
- **Animation slots**: the explaining animations further down aren't built yet. `AnimationSlot name="…"` reserves
  each one's frame at its final size (`deploy-flow`, `isolation`, `secrets`, `live-status`), so the layout doesn't
  move when an animation replaces it.

## The cube hero

`_home/cube-hero.tsx`: the first screen. A layered cube in the middle of the word mark "MY · CLOUD". At rest it
doesn't turn: it floats, and its slabs drift a little apart and settle again (top slabs a bit more), like it's
breathing. It only turns while you scroll. It is **WebGL** (`three`, in `_home/cube-3d.ts`), with physically based materials so it reads
as a real object: a glossy violet lid (clearcoat), brushed metal, glass that refracts what's inside it
(transmission), graphite, a dark base; lit by a generated studio environment (`RoomEnvironment`, so no image or HDR file is
downloaded). Engravings, LEDs, the dot grid and the pulse line are drawn on small canvases at start-up and used as
bump and glow maps, so the CSP stays strict. `three` is loaded after the page (dynamic `import()`), so it doesn't
slow down the first paint; the canvas fades in when it's ready.

| Slab | Look                                                   | Label           |
| ---- | ------------------------------------------------------ | --------------- |
| 1    | violet lid, engraved logo and browser outline          | Web apps        |
| 2    | brushed metal with server bays and green LEDs          | Backend & APIs  |
| 3    | glass with a chrome knot turning inside                | AI assistant    |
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
style (sha256), and writes `nginx/csp.conf` (`set $csp "…";`). The hashes change with every build, which is why
the file is generated and not in Git. Styles that GSAP sets as `style="…"` attributes need
`style-src-attr 'unsafe-inline'`; that allows CSS only, never script.

## nginx

`nginx/default.conf`, on port 8080:

- `try_files $uri $uri.html $uri/index.html =404`: `/design` serves `design.html`; unknown paths get `404.html`.
- `/_next/static/` (file names contain a content hash): cached for a year, `immutable`. HTML: `no-cache`, so a new
  deploy shows at once.
- `/healthz`, `/readyz`: answered by nginx itself (the chart's probes). `/version.txt`: the image tag.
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
