"use client";

import Link from "next/link";
import { useEffect, useState, type FormEvent } from "react";
import { Button, Input } from "@/ui";
import { ApiError, waitText } from "@/lib/api";
import { login, loginCode, safeNext } from "@/lib/auth";
import { refreshSession, useSession } from "@/lib/session";
import { PasswordInput } from "./password-input";
import { checkCode, checkEmail } from "./rules";
import { Turnstile, captchaError, type Captcha } from "./turnstile";

type Errors = { email?: string; password?: string; code?: string; captcha?: string; form?: string };

// messageFor turns an API error from sign-in into the text shown on the form.
function messageFor(e: unknown): string {
  if (!(e instanceof ApiError)) return "Something went wrong. Try again.";
  if (e.code === "too_many_attempts")
    return `Too many tries. Wait ${waitText(e.retryAfter)}, then try again.`;
  return e.message;
}

// goNext leaves the sign-in page for ?next= (only paths on this site) or /apps.
function goNext() {
  window.location.assign(safeNext(new URLSearchParams(window.location.search).get("next")));
}

// LoginForm is sign-in in two steps, like the auth API: email and password (POST /api/auth/login), then,
// for accounts with 2FA, the authenticator or a recovery code (POST /api/auth/login/totp). Once the session
// says "signed in" (also when someone opens the page signed in), one effect moves on to ?next=. Flow and messages: frontend/README.md#sign-in.
export function LoginForm() {
  const session = useSession();
  const [step, setStep] = useState<"password" | "code">("password");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [error, setError] = useState<Errors>({});
  const [captcha, setCaptcha] = useState<Captcha>({ required: false, token: "" });
  const [captchaKey, setCaptchaKey] = useState(0);
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState(false);

  useEffect(() => {
    if (session.status === "in") goNext();
  }, [session.status]);

  useEffect(() => {
    const id = window.setTimeout(
      () => setCreated(new URLSearchParams(window.location.search).has("created")),
      0,
    );
    return () => window.clearTimeout(id);
  }, []);

  const newCaptcha = () => {
    setCaptcha((c) => ({ required: c.required, token: "" }));
    setCaptchaKey((k) => k + 1);
  };

  const signIn = async (e: FormEvent) => {
    e.preventDefault();
    const found: Errors = {
      email: checkEmail(email) ?? undefined,
      password: password ? undefined : "Enter your password.",
      captcha: captchaError(captcha),
    };
    setError(found);
    if (found.email || found.password || found.captcha) return;
    setBusy(true);
    try {
      const { mfaRequired } = await login(email, password, captcha.token);
      if (mfaRequired) {
        setPassword("");
        setStep("code");
      } else {
        await refreshSession();
      }
    } catch (err) {
      setError({ form: messageFor(err) });
      newCaptcha();
    } finally {
      setBusy(false);
    }
  };

  const verify = async (e: FormEvent) => {
    e.preventDefault();
    const found = checkCode(code, recovery) ?? undefined;
    setError({ code: found });
    if (found) return;
    setBusy(true);
    try {
      await loginCode(code);
      await refreshSession();
    } catch (err) {
      if (err instanceof ApiError && err.code === "mfa_expired") {
        setStep("password");
        setCode("");
        setError({ form: "That took too long. Sign in with your password again." });
        newCaptcha();
      } else {
        setError({ code: messageFor(err) });
      }
    } finally {
      setBusy(false);
    }
  };

  if (session.status === "in") {
    return (
      <p role="status" className="text-muted">
        You&apos;re signed in. Taking you to your apps…
      </p>
    );
  }

  if (step === "code") {
    return (
      <form noValidate onSubmit={verify} className="flex flex-col gap-5">
        <div className="flex flex-col gap-2">
          <h2 className="text-xl font-semibold">Two-step check</h2>
          <p className="text-sm leading-relaxed text-muted">
            {recovery
              ? "Enter one of the recovery codes you saved when you turned on 2FA. Each works once."
              : "Enter the 6-digit code from your authenticator app."}
          </p>
        </div>
        <Input
          key={recovery ? "recovery" : "totp"}
          label={recovery ? "Recovery code" : "Code"}
          autoComplete="one-time-code"
          inputMode={recovery ? "text" : "numeric"}
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          className="font-mono tracking-[0.3em]"
          value={code}
          onChange={(e) => setCode(e.target.value)}
          error={error.code}
        />
        <div className="flex flex-wrap items-center gap-4">
          <Button type="submit" size="lg" disabled={busy}>
            {busy ? "Checking…" : "Verify"}
          </Button>
          <button
            type="button"
            className="text-sm text-accent-fg hover:underline"
            onClick={() => {
              setRecovery(!recovery);
              setCode("");
              setError({});
            }}
          >
            {recovery ? "Use the authenticator app" : "Use a recovery code"}
          </button>
        </div>
        <button
          type="button"
          className="self-start text-sm text-muted hover:text-fg"
          onClick={() => {
            setStep("password");
            setCode("");
            setError({});
            newCaptcha();
          }}
        >
          Back
        </button>
      </form>
    );
  }

  return (
    <form noValidate onSubmit={signIn} className="flex flex-col gap-5">
      {created && (
        <p role="status" className="rounded-lg border border-signal/30 bg-signal/5 px-3 py-2 text-sm text-fg">
          Your account is ready. Sign in with your email and password.
        </p>
      )}
      <Input
        label="Email"
        type="email"
        autoComplete="email"
        value={email}
        onChange={(e) => setEmail(e.target.value)}
        error={error.email}
      />
      <PasswordInput
        label="Password"
        autoComplete="current-password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        error={error.password}
      />
      <Turnstile
        key={captchaKey}
        action="login"
        onChange={setCaptcha}
        error={captcha.token ? undefined : error.captcha}
      />
      {error.form && (
        <p role="alert" className="text-sm text-failed">
          {error.form}
        </p>
      )}
      <Button type="submit" size="lg" className="self-start" disabled={busy}>
        {busy ? "Signing in…" : "Sign in"}
      </Button>
      <p className="text-sm text-muted">
        No account?{" "}
        <Link href="/register" className="text-accent-fg hover:underline">
          Request an invite
        </Link>
      </p>
    </form>
  );
}
