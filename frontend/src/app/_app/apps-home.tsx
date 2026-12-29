"use client";

import { Badge } from "@/ui";
import type { User } from "@/lib/auth";
import { InviteRequests } from "./invite-requests";
import { RequireSession } from "./require-session";

// AppsView is the /apps page body: the session check, then AppsHome.
export function AppsView() {
  return <RequireSession>{(user) => <AppsHome user={user} />}</RequireSession>;
}

// AppsHome greets the signed-in person and shows the account, and for admins the invite requests; the app
// list and live status come with the dashboard. Plan: Milestones/17-m8-frontend.md.
export function AppsHome({ user }: { user: User }) {
  const name = user.username || user.email;
  return (
    <div className="flex flex-col gap-12">
      <div className="flex flex-col gap-3">
        <p className="font-mono text-xs tracking-[0.14em] text-faint uppercase">Your apps</p>
        <h1 className="text-4xl font-semibold tracking-tight">
          Hello, {name}.<span className="block text-muted">Your apps will show up here.</span>
        </h1>
      </div>

      <section
        aria-labelledby="apps-empty"
        className="rounded-card border border-dashed border-line-strong p-8"
      >
        <h2 id="apps-empty" className="font-medium">
          No apps on this page yet
        </h2>
        <p className="mt-2 max-w-xl leading-relaxed text-muted">
          The dashboard with your apps and their live status is being built. Until then, apps are deployed
          through the API.
        </p>
      </section>

      {user.role === "admin" && <InviteRequests />}

      <section aria-labelledby="account" className="flex flex-col gap-4">
        <h2 id="account" className="font-mono text-xs tracking-[0.14em] text-faint uppercase">
          Account
        </h2>
        <dl className="grid max-w-xl gap-x-8 gap-y-3 border-y border-line py-5 text-sm sm:grid-cols-[10rem_1fr]">
          <dt className="text-faint">Email</dt>
          <dd>{user.email}</dd>
          <dt className="text-faint">Username</dt>
          <dd>{user.username || <span className="text-muted">not set yet</span>}</dd>
          <dt className="text-faint">Role</dt>
          <dd>{user.role}</dd>
          <dt className="text-faint">Two-step verification</dt>
          <dd>
            {user.totpEnabled ? (
              <Badge className="border-signal/40 text-signal">On</Badge>
            ) : (
              <span className="text-muted">Off</span>
            )}
          </dd>
        </dl>
      </section>
    </div>
  );
}
