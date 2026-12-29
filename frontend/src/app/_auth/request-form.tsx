"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Badge, Button, Input, Textarea, cn } from "@/ui";
import { ApiError } from "@/lib/api";
import { requestInvite } from "@/lib/auth";
import { appUrl, checkEmail, checkProject, checkRepo, checkUsername } from "./rules";
import { stacks, suggestStack, type StackId } from "./stacks";
import { Turnstile, captchaError, type Captcha } from "./turnstile";

type Fields = {
  fullName: string;
  email: string;
  username: string;
  project: string;
  description: string;
  repo: string;
};
type Errors = Partial<Record<keyof Fields | "stack" | "captcha" | "form", string>>;

const fieldOf: Record<string, keyof Errors> = {
  invalid_full_name: "fullName",
  invalid_email: "email",
  invalid_username: "username",
  username_taken: "username",
  invalid_project: "project",
  invalid_description: "description",
  invalid_repo: "repo",
  invalid_stack: "stack",
};

// serverErrors puts auth's answer next to the field it is about, or above the button.
function serverErrors(e: unknown): Errors {
  if (!(e instanceof ApiError)) return { form: "Something went wrong. Try again." };
  const field = fieldOf[e.code];
  return field ? { [field]: e.message } : { form: e.message };
}

const empty: Fields = { fullName: "", email: "", username: "", project: "", description: "", repo: "" };

// validate returns one message per wrong field, the same rules the backend applies, plus the human check.
function validate(f: Fields, stack: StackId | null, captcha: Captcha): Errors {
  const e: Errors = {};
  const human = captchaError(captcha);
  if (human) e.captcha = human;
  const name = f.fullName.trim().length;
  if (name < 2 || name > 100) e.fullName = "Enter your full name (2 to 100 characters).";
  const email = checkEmail(f.email);
  if (email) e.email = email;
  const user = checkUsername(f.username);
  if (user) e.username = user;
  const project = checkProject(f.project);
  if (project) e.project = project;
  const desc = f.description.trim().length;
  if (desc < 10) e.description = "Tell me in a sentence what it does.";
  if (desc > 1000) e.description = "Keep it under 1000 characters.";
  const repo = checkRepo(f.repo);
  if (repo) e.repo = repo;
  if (!stack) e.stack = "Pick what it runs on.";
  return e;
}

// RequestForm asks for an invite (POST /api/auth/invite-requests): who you are, what you want to run and on
// what. A setup is suggested from the description. The admin decides on /apps. Flow:
// frontend/README.md#invite-requests.
export function RequestForm() {
  const [f, setF] = useState<Fields>(empty);
  const [stack, setStack] = useState<StackId | null>(null);
  const [errors, setErrors] = useState<Errors>({});
  const [done, setDone] = useState(false);
  const [captcha, setCaptcha] = useState<Captcha>({ required: false, token: "" });
  const [captchaKey, setCaptchaKey] = useState(0);
  const [busy, setBusy] = useState(false);

  const set = (k: keyof Fields) => (e: { target: { value: string } }) => {
    setF({ ...f, [k]: e.target.value });
    if (errors[k]) setErrors({ ...errors, [k]: undefined });
  };
  const suggested = suggestStack(f.description);
  const username = f.username.trim().toLowerCase();
  const project = f.project.trim().toLowerCase();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const found = validate(f, stack, captcha);
    setErrors(found);
    if (Object.keys(found).length > 0 || !stack) return;
    setBusy(true);
    try {
      await requestInvite({ ...f, stack }, captcha.token);
      setDone(true);
    } catch (err) {
      setErrors(serverErrors(err));
      setCaptcha((c) => ({ required: c.required, token: "" }));
      setCaptchaKey((k) => k + 1);
    } finally {
      setBusy(false);
    }
  };

  if (done) {
    return (
      <div className="flex flex-col gap-6 rounded-card border border-line bg-surface p-8">
        <p role="status" className="font-mono text-xs tracking-[0.14em] text-signal uppercase">
          Request sent
        </p>
        <h2 className="text-2xl font-semibold tracking-tight">Thanks, {f.fullName.trim().split(" ")[0]}.</h2>
        <p className="leading-relaxed text-muted">
          I read every request myself. If it fits, you get an invite code by email; the link in it opens the
          sign-up with the code filled in.
        </p>
        <dl className="grid gap-x-6 gap-y-2 border-y border-line py-4 font-mono text-sm sm:grid-cols-[8rem_1fr]">
          <dt className="text-faint">Project</dt>
          <dd>{appUrl(project, username)}</dd>
          <dt className="text-faint">Runs on</dt>
          <dd>{stacks.find((s) => s.id === stack)?.stack}</dd>
          <dt className="text-faint">Email</dt>
          <dd>{f.email.trim()}</dd>
        </dl>
        <Button href="/" variant="secondary" className="self-start">
          Back to the home page
        </Button>
      </div>
    );
  }

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <div className="grid gap-5 sm:grid-cols-2">
        <Input
          label="Full name"
          autoComplete="name"
          value={f.fullName}
          onChange={set("fullName")}
          error={errors.fullName}
        />
        <Input
          label="Email"
          type="email"
          autoComplete="email"
          value={f.email}
          onChange={set("email")}
          error={errors.email}
          hint="The invite code goes here."
        />
        <Input
          label="Username"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          value={f.username}
          onChange={set("username")}
          error={errors.username}
          hint="3–20 lowercase letters or digits. Names your space."
        />
        <Input
          label="Project name"
          autoCapitalize="none"
          spellCheck={false}
          value={f.project}
          onChange={set("project")}
          error={errors.project}
          hint={appUrl(project, username)}
        />
      </div>
      <Textarea
        label="What does it do?"
        value={f.description}
        onChange={set("description")}
        error={errors.description}
        placeholder="A small API for my bot that stores users in a database."
        maxLength={1000}
        hint="One or two sentences. It suggests a setup below."
      />
      <fieldset className="flex flex-col gap-3" aria-describedby={errors.stack ? "stack-error" : undefined}>
        <legend className="mb-3 text-sm font-medium">What will it run on?</legend>
        <div className="grid gap-3 sm:grid-cols-2">
          {stacks.map((s) => (
            <label
              key={s.id}
              className={cn(
                "relative flex cursor-pointer flex-col gap-1.5 rounded-lg border p-4 transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-accent/40",
                stack === s.id ? "border-signal bg-signal/5" : "border-line-strong hover:border-white/30",
              )}
            >
              <input
                type="radio"
                name="stack"
                value={s.id}
                checked={stack === s.id}
                onChange={() => {
                  setStack(s.id);
                  setErrors({ ...errors, stack: undefined });
                }}
                className="sr-only"
              />
              <span className="flex items-center gap-2 text-sm font-medium">
                {s.title}
                {suggested === s.id && <Badge className="border-signal/40 text-signal">Suggested</Badge>}
              </span>
              <span className="font-mono text-xs text-accent-fg">{s.stack}</span>
              <span className="text-xs leading-relaxed text-muted">{s.text}</span>
            </label>
          ))}
        </div>
        {errors.stack && (
          <p id="stack-error" className="text-xs text-failed">
            {errors.stack}
          </p>
        )}
      </fieldset>
      <Input
        label="Git repository (optional)"
        type="url"
        inputMode="url"
        autoCapitalize="none"
        spellCheck={false}
        placeholder="https://github.com/you/app"
        value={f.repo}
        onChange={set("repo")}
        error={errors.repo}
      />
      <Turnstile
        key={captchaKey}
        action="invite-request"
        onChange={setCaptcha}
        error={captcha.token ? undefined : errors.captcha}
      />
      <div className="flex flex-col gap-3">
        {errors.form && (
          <p role="alert" className="text-sm text-failed">
            {errors.form}
          </p>
        )}
        <Button type="submit" size="lg" className="self-start" disabled={busy}>
          {busy ? "Sending…" : "Request an invite"}
        </Button>
        <p className="text-xs leading-relaxed text-muted">
          I use these details only to answer your request. See the{" "}
          <Link href="/legal/privacy" className="text-accent-fg hover:underline">
            Privacy Policy
          </Link>
          .
        </p>
      </div>
    </form>
  );
}
