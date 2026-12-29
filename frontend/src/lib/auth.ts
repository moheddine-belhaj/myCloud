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

// InviteRequestInput is what the request form sends.
export type InviteRequestInput = {
  fullName: string;
  email: string;
  username: string;
  project: string;
  description: string;
  stack: string;
  repo: string;
};

// requestInvite sends the form at /register; anyone can, behind the captcha.
export function requestInvite(f: InviteRequestInput, captcha: string): Promise<{ status: string }> {
  return api("/api/auth/invite-requests", {
    method: "POST",
    body: {
      fullName: f.fullName.trim(),
      email: f.email.trim(),
      username: f.username.trim().toLowerCase(),
      project: f.project.trim().toLowerCase(),
      description: f.description.trim(),
      stack: f.stack,
      repo: f.repo.trim(),
    },
    captcha,
  });
}

// InviteRequest is an open request in the admin's list.
export type InviteRequest = InviteRequestInput & { id: string; createdAt: string };

// AcceptedRequest is the invite made for a request; the code is shown once.
export type AcceptedRequest = {
  code: string;
  expiresAt: string;
  fullName: string;
  email: string;
  username: string;
};

// listInviteRequests returns the open requests (admins with 2FA only).
export function listInviteRequests(): Promise<InviteRequest[]> {
  return api("/api/auth/invite-requests");
}

// acceptInviteRequest creates the invite for a request (valid 7 days).
export function acceptInviteRequest(id: string): Promise<AcceptedRequest> {
  return api(`/api/auth/invite-requests/${encodeURIComponent(id)}/accept`, { method: "POST", body: {} });
}

// declineInviteRequest closes a request without an invite.
export function declineInviteRequest(id: string): Promise<undefined> {
  return api(`/api/auth/invite-requests/${encodeURIComponent(id)}/decline`, { method: "POST" });
}

// inviteLink is the sign-up link that opens the code tab with the code filled in.
export function inviteLink(code: string, origin: string): string {
  return `${origin}/register?code=${encodeURIComponent(code)}`;
}
