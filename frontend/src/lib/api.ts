// The client for MyCloud's API (same origin, so the session cookie goes along by itself). Errors become
// ApiError with auth's code and message. Details: frontend/README.md#api-client.

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly retryAfter?: number,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

type Options = { method?: "GET" | "POST"; body?: unknown; captcha?: string };

const fallback: Record<number, [string, string]> = {
  429: ["too_many_requests", "Too many requests. Wait a moment and try again."],
  502: ["unavailable", "MyCloud can't be reached right now. Try again in a minute."],
  503: ["unavailable", "MyCloud can't be reached right now. Try again in a minute."],
  504: ["unavailable", "MyCloud can't be reached right now. Try again in a minute."],
};

// errorFrom turns a failed response into an ApiError: auth's JSON {error, message} when there is one,
// otherwise a plain message by status (Traefik's own 429 or a 502 has no JSON).
export async function errorFrom(res: Response): Promise<ApiError> {
  const retry = Number(res.headers.get("Retry-After")) || undefined;
  try {
    const body = (await res.json()) as { error?: string; message?: string };
    if (body.error && body.message) return new ApiError(res.status, body.error, body.message, retry);
  } catch {}
  const [code, message] = fallback[res.status] ?? [
    "unexpected",
    `Something went wrong (HTTP ${res.status}).`,
  ];
  return new ApiError(res.status, code, message, retry);
}

// api calls one endpoint and returns its JSON, or undefined for 204. It throws ApiError, also when the
// network fails (code "network").
export async function api<T = undefined>(
  path: string,
  { method = "GET", body, captcha }: Options = {},
): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (captcha) headers["X-Captcha-Token"] = captcha;
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      credentials: "same-origin",
      cache: "no-store",
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "network", "No connection. Check your network and try again.");
  }
  if (!res.ok) throw await errorFrom(res);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// waitText turns a Retry-After in seconds into "about N minutes" for lockout messages.
export function waitText(seconds?: number): string {
  if (!seconds) return "a few minutes";
  if (seconds < 90) return "a minute";
  return `about ${Math.ceil(seconds / 60)} minutes`;
}
