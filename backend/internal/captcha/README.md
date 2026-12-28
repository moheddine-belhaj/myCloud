# captcha

Checks Cloudflare Turnstile tokens with the siteverify API. Used by auth on login and register (M8).

- `captcha.go` – `Verifier`: `New(secret)`, `Verify(ctx, token, remoteIP, action)`. Errors wrap `ErrMissing`,
  `ErrRejected` (the token's fault) or `ErrUnavailable` (Cloudflare's or our secret's fault), so the caller can
  answer 400 or 503.
- `captcha_test.go` – against a fake siteverify server: success, test-key answers without an action, missing,
  too long, other form's action, Cloudflare's error codes, HTTP errors, unreachable.

Standard library only. How auth uses it: [../auth/README.md#captcha](../auth/README.md#captcha).
