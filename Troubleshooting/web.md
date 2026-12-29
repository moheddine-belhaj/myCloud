# web (M8)

The frontend service: `frontend/`, `deploy/services/web/`, `.github/workflows/frontend.yml`.
Design and PRs: `Milestones/17-m8-frontend.md`. How it's built: `frontend/README.md`.

## 1. M8 PR 1: after the merge

The push to `main` runs `frontend.yml`: checks, image, then the commit `deploy(dev): web sha-… [skip ci]`.
Argo CD creates `web-dev` by itself (the ApplicationSet finds `deploy/services/web/dev`).

```bash
k -n argocd get application web-dev                                   # Synced, Healthy
k -n mycloud-dev get pods -l app.kubernetes.io/name=web               # 1/1 Running
k -n mycloud-dev get ingress web -o jsonpath='{.spec.rules[0].host}{.spec.rules[0].http.paths[0].path}'; echo   # cloud-dev.mohedine.dev/
k -n mycloud-dev get networkpolicy web -o jsonpath='{.spec.policyTypes}'; echo                                  # ["Ingress","Egress"]
```

Through Traefik (port-forward as in `Troubleshooting/deploy-api.md` §3), then in the browser:

```bash
k -n kube-system port-forward svc/traefik 8000:80
H='Host: cloud-dev.mohedine.dev'
curl -s -H "$H" localhost:8000/version.txt                            # sha-… (the deployed tag)
curl -s -o /dev/null -w '%{http_code}\n' -H "$H" localhost:8000/      # 200
curl -s -o /dev/null -w '%{http_code}\n' -H "$H" localhost:8000/nope  # 404 (the styled page)
curl -s -H "$H" localhost:8000/api/auth/version                       # still auth: {"service":"auth",…}
curl -sI -H "$H" localhost:8000/ | grep -iE 'content-security|x-frame|strict-transport'
```

| Test | How | Expect |
|---|---|---|
| Home page | open `https://cloud-dev.mohedine.dev/` | black page, "MY · CLOUD" around a floating cube; scrolling parts the words, opens the cube with five labels, closes it and shows the headline; the sections below are still; dashed `animation · …` frames where animations will go |
| Design system | open `/design` | colours, type, buttons, inputs, pills, cards |
| No CSP violations | browser devtools → Console, reload | no `Refused to execute inline script` / `Refused to load` |
| Reduced motion | devtools → Rendering → `prefers-reduced-motion: reduce`, reload | the first frame stays still (no pin, no turning), every section visible |
| Read-only filesystem | `k -n mycloud-dev exec deploy/web -- touch /usr/share/nginx/html/x` | `Read-only file system` |
| Not root | `k -n mycloud-dev exec deploy/web -- id -u` | `65532` |
| No way out | `k -n mycloud-dev exec deploy/web -- wget -T 3 -qO- http://auth:8080/api/auth/version` | times out (egress closed; DNS too, so it may say `bad address`) |
| APIs unaffected | `curl -s -H "$H" localhost:8000/api/deployments/_version` with a session | `{"service":"deploy-api",…}` |

## 2. M8 PR 2: after the merge

Only the image changes. On `https://cloud-dev.mohedine.dev/`: the buttons are Egyptian blue; scrolling through
"The stack" lights You, MyCloud, Cluster in turn; the demo window switches tabs by itself until you click one;
DevTools → Console shows no `Refused to …`.

## 3. M8 step 3: sign-in after the merge

On `https://cloud-dev.mohedine.dev` (Cloudflare Access first):

1. `/apps` sends you to `/login?next=%2Fapps`.
2. A wrong password shows "Wrong email or password." and a new human check.
3. The right password (and the 2FA code if it is on) lands on `/apps` with "Hello, <username>." The nav shows
   "Sign out" and "Your apps".
4. `/login` while signed in goes straight to `/apps`.
5. "Sign out" goes home and the nav shows "Sign in" again; `/apps` asks to sign in again.
6. DevTools → Application → Cookies: `__Host-session` is `HttpOnly`, `Secure`; nothing in Local Storage.

| Problem | Cause | Fix |
|---|---|---|
| `/apps` says "MyCloud can't be reached right now" | `GET /api/auth/me` failed (auth down, 5xx) | `k -n mycloud-dev get pods -l app.kubernetes.io/name=auth`, auth logs; "Try again" on the page |
| Sign-in always says "Complete the human check, then try again." | auth has the captcha on, the page shows no widget: `/api/auth/captcha` answered `""` or failed, or the script is blocked | `curl` `/api/auth/captcha` (see `auth_service.md` → M8 captcha); allow `challenges.cloudflare.com` in blockers |
| "That took too long. Sign in with your password again." | The 2FA step has 5 minutes (`__Host-mfa`) | Sign in again |
| "Too many requests. Wait a moment" | Traefik's per-IP limit on `/api/*` | Wait; it is not the account lockout |
| Signed in, but the nav still says "Sign in" on another tab | Each page asks `/api/auth/me` once when it loads | Reload that tab |
| After sign-in you land on `/apps` although the link had `?next=…` | `next` was not a path on this site, or pointed at `/login`/`/register` | Expected: `safeNext` blocks open redirects |

## 4. Problems

| Symptom | Cause | Fix |
|---|---|---|
| `web-dev` pod `ImagePullBackOff`, tag `sha-REPLACEME` | `frontend.yml` hasn't pushed yet, or its deploy-dev job failed | Actions → frontend; re-run |
| Pod `CrashLoopBackOff`, log `open() "/tmp/nginx.pid" failed (30: Read-only file system)` | `tmpDir` missing | `tmpDir: true` in `deploy/services/web/values.yaml`; chart `service` ≥ 0.4.0 |
| Cube flat or missing, or the page doesn't pin on scroll | JavaScript blocked (CSP) or an old browser without CSS 3D | Console; see the next row |
| Cube missing or drawn flat (the CSS stand-in), or the page doesn't pin on scroll | WebGL off or blocked in the browser (then the CSS cube shows, closed), or JavaScript blocked (next row) | Browser console; `chrome://gpu` |
| A stack layer never lights up | The texts are shorter than half the screen (very tall window), so none crosses the middle | Expected only on very tall screens; the first layer stays lit |
| The demo keeps switching tabs | Autoplay runs until you click a tab | Click any tab |
| `web` pod crashes, log says `too long parameter, probably missing terminating """ character` in `csp.conf` | The CSP grew past nginx's 4096-character limit for one value (more pages, more hashes) | Fixed in `scripts/csp.mjs`: the policy is written in parts (`$csp_0`, `$csp_1`, …) |
| Fan noise or a slow laptop on the home page | The WebGL cube renders every frame while the hero is on screen | It pauses off screen; with "reduce motion" it draws one frame only |
| Page loads but stays blank or nothing animates; console `Refused to execute inline script` | The CSP hashes don't match the HTML (a file edited after the build, or `csp.conf` from another build) | Always build with `npm run build` (it runs `scripts/csp.mjs`); rebuild the image |
| `/api/auth/...` answers with web's 404 page | The auth or deploy-api Ingress is missing, so `/` catches everything | `k -n mycloud-dev get ingress`; sync `auth-dev`, `deploy-api-dev` |
| `429` on the home page | The shared rate limit (`ratelimit` middleware, per client IP) | Expected under load; values in `deploy/services/auth` (`rateLimit.*`) |
| CI build fails at `printf '%s\n' "$VERSION" > /usr/share/nginx/html/version.txt` (exit code 1) | The nginx image runs as an unprivileged user (101); the web root belongs to root, so a `RUN` there can't write | Fixed: `version.txt` is written into `out/` in the Node build stage and copied with the site |
| Opening an invite link while signed in as admin creates the account, then lands on the admin's `/apps` | Before the fix, `/register` worked inside an existing session; `/login?created=1` then saw "signed in" and moved on | Fixed: `/register` now says "You're signed in as …" with "Sign out and continue". To test a link yourself, use a private window |
| Old page after a deploy | Browser cached HTML | HTML is `no-cache`; hard reload. `/version.txt` shows the running tag |
| `backend.yml` deploy-dev changed web's tag | An old `backend.yml` that bumps every service | Since M8 PR 1 it only bumps `auth`, `deployer`, `deploy-api` |
