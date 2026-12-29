import { afterEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, waitText } from "./api";
import { me, safeNext } from "./auth";

// reply makes fetch answer once with status, body and headers, and returns the mock to inspect the call.
function reply(status: number, body?: string, headers: Record<string, string> = {}) {
  const f = vi.fn().mockResolvedValue(new Response(body ?? null, { status, headers }));
  vi.stubGlobal("fetch", f);
  return f;
}

afterEach(() => vi.unstubAllGlobals());

describe("api", () => {
  it("sends JSON, the cookie and the captcha token", async () => {
    const f = reply(200, '{"mfaRequired":true}', { "Content-Type": "application/json" });
    await expect(api("/api/auth/login", { method: "POST", body: { a: 1 }, captcha: "tok" })).resolves.toEqual(
      {
        mfaRequired: true,
      },
    );
    const [, init] = f.mock.calls[0] as [string, RequestInit];
    expect(init.credentials).toBe("same-origin");
    expect(init.headers).toMatchObject({ "Content-Type": "application/json", "X-Captcha-Token": "tok" });
    expect(init.body).toBe('{"a":1}');
  });

  it("returns undefined for 204", async () => {
    reply(204);
    await expect(api("/api/auth/logout", { method: "POST" })).resolves.toBeUndefined();
  });

  it("turns auth's JSON error into an ApiError", async () => {
    reply(429, '{"error":"too_many_attempts","message":"Too many failed attempts."}', {
      "Retry-After": "600",
    });
    const err = await api("/x").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 429, code: "too_many_attempts", retryAfter: 600 });
  });

  it("explains errors without JSON (Traefik's 429, a 502)", async () => {
    reply(429, "Too Many Requests");
    await expect(api("/x")).rejects.toMatchObject({ code: "too_many_requests" });
    reply(502, "<html>");
    await expect(api("/x")).rejects.toMatchObject({ code: "unavailable" });
  });

  it("reports a network failure", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await expect(api("/x")).rejects.toMatchObject({ status: 0, code: "network" });
  });
});

describe("me", () => {
  it("is null without a session and throws on other errors", async () => {
    reply(401, '{"error":"unauthenticated","message":"Log in first."}');
    await expect(me()).resolves.toBeNull();
    reply(503, "");
    await expect(me()).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("safeNext", () => {
  it.each([
    [null, "/apps"],
    ["/apps", "/apps"],
    ["/apps?x=1#y", "/apps?x=1#y"],
    ["/legal/terms", "/legal/terms"],
    ["//evil.example", "/apps"],
    ["/\\evil.example", "/apps"],
    ["https://evil.example/apps", "/apps"],
    ["javascript:alert(1)", "/apps"],
    ["/login", "/apps"],
  ])("%s → %s", (raw, want) => {
    expect(safeNext(raw)).toBe(want);
  });
});

describe("waitText", () => {
  it("rounds Retry-After to minutes", () => {
    expect(waitText(undefined)).toBe("a few minutes");
    expect(waitText(30)).toBe("a minute");
    expect(waitText(600)).toBe("about 10 minutes");
  });
});
