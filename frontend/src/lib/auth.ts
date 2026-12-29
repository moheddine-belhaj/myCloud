import { api, ApiError } from "./api";

// User is what GET /api/auth/me answers.
export type User = {
  id: string;
  email: string;
  username?: string;
  role: "admin" | "user" | string;
  createdAt: string;
  totpEnabled: boolean;
};

// login sends email and password (step 1). mfaRequired means the 2FA code comes next (loginCode).
export async function login(
  email: string,
  password: string,
  captcha: string,
): Promise<{ mfaRequired: boolean }> {
  const res = await api<{ mfaRequired: boolean } | undefined>("/api/auth/login", {
    method: "POST",
    body: { email: email.trim(), password },
    captcha,
  });
  return { mfaRequired: res?.mfaRequired ?? false };
}

// loginCode sends the authenticator or recovery code (step 2); the __Host-mfa cookie from step 1 goes along.
export function loginCode(code: string): Promise<undefined> {
  return api("/api/auth/login/totp", { method: "POST", body: { code: code.replace(/\s/g, "") } });
}

// register creates an account with an invite code; the person signs in afterwards.
export function register(
  f: { inviteCode: string; email: string; username: string; password: string },
  captcha: string,
): Promise<{ id: string; email: string; username: string }> {
  return api("/api/auth/register", {
    method: "POST",
    body: {
      inviteCode: f.inviteCode.trim(),
      email: f.email.trim(),
      username: f.username.trim().toLowerCase(),
      password: f.password,
    },
    captcha,
  });
}

// logout ends the session; auth answers 204 even without one.
export function logout(): Promise<undefined> {
  return api("/api/auth/logout", { method: "POST" });
}

// me returns the signed-in user, or null when there is no valid session.
export async function me(): Promise<User | null> {
  try {
    return await api<User>("/api/auth/me");
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) return null;
    throw e;
  }
}

// safeNext returns where to go after signing in: a path on this site from ?next=, or /apps. Anything
// that could leave the site (//host, https://…, /\host) is ignored.
export function safeNext(raw: string | null | undefined): string {
  if (!raw || !raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\")) return "/apps";
  try {
    const url = new URL(raw, "https://mycloud.invalid");
    if (url.origin !== "https://mycloud.invalid") return "/apps";
    if (url.pathname === "/login" || url.pathname === "/register") return "/apps";
    return url.pathname + url.search + url.hash;
  } catch {
    return "/apps";
  }
}

// loginPath is the sign-in link that comes back to path afterwards.
export function loginPath(path: string): string {
  return `/login?next=${encodeURIComponent(path)}`;
}
