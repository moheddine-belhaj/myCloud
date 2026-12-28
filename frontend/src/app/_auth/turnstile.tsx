"use client";

import { useEffect, useRef, useState } from "react";

export type Captcha = { required: boolean; token: string };

type TurnstileOptions = {
  sitekey: string;
  action: string;
  theme: "dark";
  size: "flexible";
  callback: (token: string) => void;
  "expired-callback": () => void;
  "error-callback": () => void;
};

type TurnstileApi = {
  render: (el: HTMLElement, options: TurnstileOptions) => string;
  remove: (widgetId: string) => void;
};

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

const scriptUrl = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

let siteKeyRequest: Promise<string> | null = null;
let scriptRequest: Promise<TurnstileApi> | null = null;

// siteKey asks auth once per page load which Turnstile site key to use; "" means the captcha is off
// (also when auth can't be reached, as in a local preview: the server still has the last word).
function siteKey(): Promise<string> {
  siteKeyRequest ??= fetch("/api/auth/captcha", { credentials: "same-origin" })
    .then((r) => (r.ok ? r.json() : { siteKey: "" }))
    .then((b: { siteKey?: string }) => b.siteKey ?? "")
    .catch(() => "");
  return siteKeyRequest;
}

// loadTurnstile adds Cloudflare's script once and resolves when its API is ready.
function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  scriptRequest ??= new Promise((resolve, reject) => {
    const s = document.createElement("script");
    s.src = scriptUrl;
    s.async = true;
    s.onload = () => (window.turnstile ? resolve(window.turnstile) : reject(new Error("turnstile missing")));
    s.onerror = () => {
      scriptRequest = null;
      s.remove();
      reject(new Error("turnstile failed to load"));
    };
    document.head.appendChild(s);
  });
  return scriptRequest;
}

type Props = {
  action: "login" | "register" | "invite-request";
  onChange: (c: Captcha) => void;
  error?: string;
};

// captchaError returns the message to show when the check is needed but not done yet.
export function captchaError(c: Captcha): string | undefined {
  return c.required && !c.token ? "Complete the human check first." : undefined;
}

// Turnstile shows Cloudflare's human check when auth has it on, and reports whether a token is needed
// and the current one. Give it a new key to get a fresh token after a failed submit (tokens work once).
// How it fits together: frontend/README.md#captcha.
export function Turnstile({ action, onChange, error }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const report = useRef(onChange);
  const [status, setStatus] = useState<"off" | "loading" | "ready" | "error">("off");

  useEffect(() => {
    report.current = onChange;
  });

  useEffect(() => {
    let cancelled = false;
    let widget: string | undefined;
    siteKey()
      .then(async (key) => {
        if (cancelled || !key) return;
        setStatus("loading");
        report.current({ required: true, token: "" });
        const api = await loadTurnstile();
        if (cancelled || !box.current) return;
        widget = api.render(box.current, {
          sitekey: key,
          action,
          theme: "dark",
          size: "flexible",
          callback: (token) => report.current({ required: true, token }),
          "expired-callback": () => report.current({ required: true, token: "" }),
          "error-callback": () => {
            report.current({ required: true, token: "" });
            setStatus("error");
          },
        });
        setStatus("ready");
      })
      .catch(() => {
        if (!cancelled) setStatus("error");
      });
    return () => {
      cancelled = true;
      if (widget && window.turnstile) window.turnstile.remove(widget);
    };
  }, [action]);

  return (
    <div className="flex flex-col gap-1.5" hidden={status === "off"}>
      <div ref={box} className="min-h-[65px]" />
      {error && status !== "error" && <p className="text-xs text-failed">{error}</p>}
      {status === "error" && (
        <p role="alert" className="text-xs text-failed">
          The human check couldn&apos;t load. Allow challenges.cloudflare.com (some blockers stop it) and
          reload the page.
        </p>
      )}
    </div>
  );
}
