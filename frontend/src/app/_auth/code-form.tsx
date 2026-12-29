"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { Button, Input } from "@/ui";
import { ApiError } from "@/lib/api";
import { register } from "@/lib/auth";
import { PasswordInput } from "./password-input";
import { checkEmail, checkPassword, checkUsername, passwordMax, passwordMin } from "./rules";
import { Turnstile, captchaError, type Captcha } from "./turnstile";

type Fields = { inviteCode: string; email: string; username: string; password: string };
type Errors = Partial<Record<keyof Fields | "terms" | "captcha" | "form", string>>;

const fieldOf: Record<string, keyof Fields> = {
  invalid_invite: "inviteCode",
  invalid_email: "email",
  email_taken: "email",
  invalid_username: "username",
  username_taken: "username",
  invalid_password: "password",
};

// serverErrors puts auth's answer next to the field it is about, or above the button.
function serverErrors(e: unknown): Errors {
  if (!(e instanceof ApiError)) return { form: "Something went wrong. Try again." };
  const field = fieldOf[e.code];
  return field ? { [field]: e.message } : { form: e.message };
}

// validate checks the fields of POST /api/auth/register with the backend's rules, that the Terms are
// accepted, and that the human check is done when it is on.
function validate(f: Fields, terms: boolean, captcha: Captcha): Errors {
  const e: Errors = {};
  const human = captchaError(captcha);
  if (human) e.captcha = human;
  if (!terms) e.terms = "Please accept the Terms to create an account.";
  if (f.inviteCode.trim() === "") e.inviteCode = "Paste the code from your invite email.";
  const email = checkEmail(f.email);
  if (email) e.email = email;
  const user = checkUsername(f.username);
  if (user) e.username = user;
  const pw = checkPassword(f.password);
  if (pw) e.password = pw;
  return e;
}

// CodeForm creates an account with an invite code (POST /api/auth/register), then sends the person to
// sign in. The code can come in the link (?code=…). Flow: frontend/README.md#sign-in.
export function CodeForm({ initialCode }: { initialCode: string }) {
  const [f, setF] = useState<Fields>({ inviteCode: initialCode, email: "", username: "", password: "" });
  const [errors, setErrors] = useState<Errors>({});
  const [terms, setTerms] = useState(false);
  const [captcha, setCaptcha] = useState<Captcha>({ required: false, token: "" });
  const [captchaKey, setCaptchaKey] = useState(0);
  const [busy, setBusy] = useState(false);
  const router = useRouter();

  const set = (k: keyof Fields) => (e: { target: { value: string } }) => {
    setF({ ...f, [k]: e.target.value });
    if (errors[k]) setErrors({ ...errors, [k]: undefined });
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const found = validate(f, terms, captcha);
    setErrors(found);
    if (Object.keys(found).length > 0) return;
    setBusy(true);
    try {
      await register(f, captcha.token);
      router.push("/login?created=1");
    } catch (err) {
      setErrors(serverErrors(err));
      setCaptcha((c) => ({ required: c.required, token: "" }));
      setCaptchaKey((k) => k + 1);
      setBusy(false);
    }
  };

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-5">
      <Input
        label="Invite code"
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        className="font-mono"
        value={f.inviteCode}
        onChange={set("inviteCode")}
        error={errors.inviteCode}
      />
      <div className="grid gap-5 sm:grid-cols-2">
        <Input
          label="Email"
          type="email"
          autoComplete="email"
          value={f.email}
          onChange={set("email")}
          error={errors.email}
        />
        <Input
          label="Username"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          value={f.username}
          onChange={set("username")}
          error={errors.username}
          hint="3–20 lowercase letters or digits."
        />
      </div>
      <PasswordInput
        label="Password"
        autoComplete="new-password"
        value={f.password}
        onChange={set("password")}
        error={errors.password}
        hint={`${passwordMin} to ${passwordMax} characters. A passphrase works well.`}
      />
      <div className="flex flex-col gap-1.5">
        <label className="flex items-start gap-3 text-sm text-muted">
          <input
            type="checkbox"
            checked={terms}
            onChange={(e) => {
              setTerms(e.target.checked);
              setErrors({ ...errors, terms: undefined });
            }}
            aria-invalid={errors.terms ? true : undefined}
            aria-describedby={errors.terms ? "terms-error" : undefined}
            className="mt-0.5 size-4 accent-[var(--color-brand)]"
          />
          <span>
            I accept the{" "}
            <Link href="/legal/terms" className="text-accent-fg hover:underline">
              Terms
            </Link>{" "}
            and the{" "}
            <Link href="/legal/dpa" className="text-accent-fg hover:underline">
              Data Processing Agreement
            </Link>
            , and have read the{" "}
            <Link href="/legal/privacy" className="text-accent-fg hover:underline">
              Privacy Policy
            </Link>
            .
          </span>
        </label>
        {errors.terms && (
          <p id="terms-error" className="text-xs text-failed">
            {errors.terms}
          </p>
        )}
      </div>
      <Turnstile
        key={captchaKey}
        action="register"
        onChange={setCaptcha}
        error={captcha.token ? undefined : errors.captcha}
      />
      {errors.form && (
        <p role="alert" className="text-sm text-failed">
          {errors.form}
        </p>
      )}
      <Button type="submit" size="lg" className="self-start" disabled={busy}>
        {busy ? "Creating…" : "Create account"}
      </Button>
    </form>
  );
}
