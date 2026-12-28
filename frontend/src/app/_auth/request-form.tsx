"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Badge, Button, Input, Textarea, cn } from "@/ui";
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
type Errors = Partial<Record<keyof Fields | "stack" | "captcha", string>>;

const empty: Fields = { fullName: "", email: "", username: "", project: "", description: "", repo: "" };

// validate returns one message per wrong field, the same rules the backend applies, plus the human check.
function validate(f: Fields, stack: StackId | null, captcha: Captcha): Errors {
  const e: Errors = {};
  const human = captchaError(captcha);
  if (human) e.captcha = human;
  if (f.fullName.trim().length < 2) e.fullName = "Enter your full name.";
  const email = checkEmail(f.email);
  if (email) e.email = email;
  const user = checkUsername(f.username);
  if (user) e.username = user;
  const project = checkProject(f.project);
  if (project) e.project = project;
  if (f.description.trim().length < 10) e.description = "Tell me in a sentence what it does.";
  const repo = checkRepo(f.repo);
  if (repo) e.repo = repo;
  if (!stack) e.stack = "Pick what it runs on.";
  return e;
}

// RequestForm asks for an invite: who you are, what you want to run and on what. A setup is suggested from
// the description. It only checks the fields for now; sending comes with the backend.
export function RequestForm() {
  const [f, setF] = useState<Fields>(empty);
  const [stack, setStack] = useState<StackId | null>(null);
  const [errors, setErrors] = useState<Errors>({});
  const [done, setDone] = useState(false);
  const [captcha, setCaptcha] = useState<Captcha>({ required: false, token: "" });

  const set = (k: keyof Fields) => (e: { target: { value: string } }) => {
    setF({ ...f, [k]: e.target.value });
    if (errors[k]) setErrors({ ...errors, [k]: undefined });
  };
  const suggested = suggestStack(f.description);
  const username = f.username.trim().toLowerCase();
  const project = f.project.trim().toLowerCase();

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = validate(f, stack, captcha);
    setErrors(found);
    if (Object.keys(found).length === 0) setDone(true);
  };

  if (done) {
    return (
      <div className="flex flex-col gap-6 rounded-card border border-line bg-surface p-8">
        <p className="font-mono text-xs tracking-[0.14em] text-signal uppercase">Request ready</p>
        <h2 className="text-2xl font-semibold tracking-tight">Thanks, {f.fullName.trim().split(" ")[0]}.</h2>
        <p className="leading-relaxed text-muted">
          Sending requests isn&apos;t connected yet, so nothing left this page. When it is, I read every
          request myself and answer by email with an invite code.
        </p>
        <dl className="grid gap-x-6 gap-y-2 border-y border-line py-4 font-mono text-sm sm:grid-cols-[8rem_1fr]">
          <dt className="text-faint">Project</dt>
          <dd>{appUrl(project, username)}</dd>
          <dt className="text-faint">Runs on</dt>
          <dd>{stacks.find((s) => s.id === stack)?.stack}</dd>
          <dt className="text-faint">Email</dt>
          <dd>{f.email.trim()}</dd>
        </dl>
        <Button variant="secondary" onClick={() => setDone(false)} className="self-start">
          Edit the request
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
        action="invite-request"
        onChange={setCaptcha}
        error={captcha.token ? undefined : errors.captcha}
      />
      <div className="flex flex-col gap-3">
        <Button type="submit" size="lg" className="self-start">
          Request an invite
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
