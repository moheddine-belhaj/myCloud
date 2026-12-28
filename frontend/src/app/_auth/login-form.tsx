"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Button, Input } from "@/ui";
import { PreviewNote } from "./auth-shell";
import { PasswordInput } from "./password-input";
import { checkCode, checkEmail } from "./rules";
import { Turnstile, captchaError, type Captcha } from "./turnstile";

// LoginForm is sign-in in two steps, like the auth API: email and password (POST /api/auth/login), then,
// for accounts with 2FA, the authenticator or a recovery code (POST /api/auth/login/totp). In this preview
// the second step always shows, so it can be seen; nothing is sent.
export function LoginForm() {
  const [step, setStep] = useState<"password" | "code">("password");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [error, setError] = useState<{ email?: string; password?: string; code?: string; captcha?: string }>(
    {},
  );
  const [captcha, setCaptcha] = useState<Captcha>({ required: false, token: "" });
  const [done, setDone] = useState(false);

  const signIn = (e: FormEvent) => {
    e.preventDefault();
    const found = {
      email: checkEmail(email) ?? undefined,
      password: password ? undefined : "Enter your password.",
      captcha: captchaError(captcha),
    };
    setError(found);
    if (!found.email && !found.password && !found.captcha) setStep("code");
  };

  const verify = (e: FormEvent) => {
    e.preventDefault();
    const found = checkCode(code, recovery) ?? undefined;
    setError({ code: found });
    setDone(!found);
  };

  if (step === "code") {
    return (
      <form noValidate onSubmit={verify} className="flex flex-col gap-5">
        <PreviewNote />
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
          <Button type="submit" size="lg">
            Verify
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
            setDone(false);
          }}
        >
          Back
        </button>
        {done && (
          <p role="status" className="text-sm text-muted">
            Looks good. Signing in isn&apos;t connected yet.
          </p>
        )}
      </form>
    );
  }

  return (
    <form noValidate onSubmit={signIn} className="flex flex-col gap-5">
      <PreviewNote />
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
      <Turnstile action="login" onChange={setCaptcha} error={captcha.token ? undefined : error.captcha} />
      <Button type="submit" size="lg" className="self-start">
        Sign in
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
