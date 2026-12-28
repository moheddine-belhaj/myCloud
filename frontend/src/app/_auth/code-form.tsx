"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Button, Input } from "@/ui";
import { PasswordInput } from "./password-input";
import { checkEmail, checkPassword, checkUsername, passwordMax, passwordMin } from "./rules";

type Fields = { inviteCode: string; email: string; username: string; password: string };
type Errors = Partial<Record<keyof Fields | "terms", string>>;

// validate checks the fields of POST /api/auth/register with the backend's rules, and that the Terms are
// accepted.
function validate(f: Fields, terms: boolean): Errors {
  const e: Errors = {};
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

// CodeForm creates an account with an invite code: the fields of POST /api/auth/register. The code can
// come in the link (?code=…). It only checks the fields for now.
export function CodeForm({ initialCode }: { initialCode: string }) {
  const [f, setF] = useState<Fields>({ inviteCode: initialCode, email: "", username: "", password: "" });
  const [errors, setErrors] = useState<Errors>({});
  const [done, setDone] = useState(false);
  const [terms, setTerms] = useState(false);

  const set = (k: keyof Fields) => (e: { target: { value: string } }) => {
    setF({ ...f, [k]: e.target.value });
    if (errors[k]) setErrors({ ...errors, [k]: undefined });
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = validate(f, terms);
    setErrors(found);
    setDone(Object.keys(found).length === 0);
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
      <Button type="submit" size="lg" className="self-start">
        Create account
      </Button>
      {done && (
        <p role="status" className="text-sm text-muted">
          Looks good. Creating the account isn&apos;t connected yet.
        </p>
      )}
    </form>
  );
}
