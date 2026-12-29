"use client";

import { useCallback, useEffect, useState } from "react";
import { Button } from "@/ui";
import { ApiError } from "@/lib/api";
import {
  acceptInviteRequest,
  declineInviteRequest,
  inviteLink,
  listInviteRequests,
  type AcceptedRequest,
  type InviteRequest,
} from "@/lib/auth";
import { operator } from "../_legal/operator";
import { appUrl } from "../_auth/rules";
import { stacks } from "../_auth/stacks";

type Load =
  { status: "loading" } | { status: "error"; message: string } | { status: "ready"; list: InviteRequest[] };

// errorText explains a failed admin call; admin features need 2FA on the account.
function errorText(e: unknown): string {
  if (e instanceof ApiError && e.code === "totp_required") {
    return "Admin features need two-step verification. Turn it on for this account first.";
  }
  return e instanceof ApiError ? e.message : "Something went wrong. Try again.";
}

// mailto builds the invite email for the admin's mail program; nothing is sent by MyCloud itself.
function mailto(a: AcceptedRequest, link: string): string {
  const first = a.fullName.split(" ")[0];
  const until = new Date(a.expiresAt).toLocaleDateString("en-GB", { day: "numeric", month: "long" });
  const body = [
    `Hi ${first},`,
    "",
    "thanks for your request. Here is your invite to MyCloud, valid until " + until + ":",
    link,
    "",
    `Sign up with the username you asked for: ${a.username}.`,
    "",
    operator.name,
  ].join("\n");
  return `mailto:${encodeURIComponent(a.email)}?subject=${encodeURIComponent("Your MyCloud invite")}&body=${encodeURIComponent(body)}`;
}

// Accepted shows the invite made for a request: the link with the code, to copy or email. It is shown
// only now; the code itself is not stored.
function Accepted({ a }: { a: AcceptedRequest }) {
  const [copied, setCopied] = useState(false);
  const link = inviteLink(a.code, window.location.origin);
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-signal/30 bg-signal/5 p-4">
      <p className="text-sm text-fg">
        Invite created for {a.email}. Send this link now; it isn&apos;t shown again.
      </p>
      <code className="font-mono text-xs break-all text-accent-fg">{link}</code>
      <p className="text-xs text-muted">
        To try the link yourself, open it in a private window: this browser is signed in as you.
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="secondary"
          onClick={() =>
            void navigator.clipboard.writeText(link).then(
              () => setCopied(true),
              () => setCopied(false),
            )
          }
        >
          {copied ? "Copied" : "Copy link"}
        </Button>
        <a
          href={mailto(a, link)}
          className="inline-flex h-8 items-center rounded-lg px-3 text-sm text-accent-fg hover:underline"
        >
          Write the email
        </a>
      </div>
    </div>
  );
}

// RequestCard is one open request with Accept and a two-step Decline (no browser dialog).
function RequestCard({ r, onDone }: { r: InviteRequest; onDone: (id: string) => void }) {
  const [accepted, setAccepted] = useState<AcceptedRequest | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const stack = stacks.find((s) => s.id === r.stack);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <li className="flex flex-col gap-4 border-b border-line py-6">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="font-medium">
          {r.fullName} <span className="text-muted">· {r.email}</span>
        </h3>
        <time dateTime={r.createdAt} className="font-mono text-xs text-faint">
          {new Date(r.createdAt).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}
        </time>
      </div>
      <dl className="grid gap-x-6 gap-y-1.5 text-sm sm:grid-cols-[8rem_1fr]">
        <dt className="text-faint">Project</dt>
        <dd className="font-mono text-xs leading-5">{appUrl(r.project, r.username)}</dd>
        <dt className="text-faint">Runs on</dt>
        <dd>{stack ? `${stack.title} (${stack.stack})` : r.stack}</dd>
        {r.repo && (
          <>
            <dt className="text-faint">Repository</dt>
            <dd>
              <a
                href={r.repo}
                rel="noreferrer noopener"
                target="_blank"
                className="text-accent-fg hover:underline"
              >
                {r.repo.replace("https://", "")}
              </a>
            </dd>
          </>
        )}
      </dl>
      <p className="max-w-2xl text-sm leading-relaxed whitespace-pre-line text-muted">{r.description}</p>
      {accepted ? (
        <Accepted a={accepted} />
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            disabled={busy}
            onClick={() => void run(async () => setAccepted(await acceptInviteRequest(r.id)))}
          >
            Accept and create invite
          </Button>
          {confirm ? (
            <>
              <Button
                size="sm"
                variant="secondary"
                disabled={busy}
                onClick={() =>
                  void run(async () => {
                    await declineInviteRequest(r.id);
                    onDone(r.id);
                  })
                }
              >
                Yes, decline
              </Button>
              <Button size="sm" variant="ghost" onClick={() => setConfirm(false)}>
                Cancel
              </Button>
            </>
          ) : (
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => setConfirm(true)}>
              Decline
            </Button>
          )}
        </div>
      )}
      {error && (
        <p role="alert" className="text-sm text-failed">
          {error}
        </p>
      )}
    </li>
  );
}

// InviteRequests is the admin's queue on /apps: open requests, oldest first. Accepting shows the invite
// link once; declining removes the request from the list.
export function InviteRequests() {
  const [load, setLoad] = useState<Load>({ status: "loading" });

  const refresh = useCallback(() => {
    listInviteRequests().then(
      (list) => setLoad({ status: "ready", list }),
      (e: unknown) => setLoad({ status: "error", message: errorText(e) }),
    );
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  const drop = (id: string) =>
    setLoad((l) => (l.status === "ready" ? { status: "ready", list: l.list.filter((r) => r.id !== id) } : l));

  return (
    <section aria-labelledby="requests" className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-4">
        <h2 id="requests" className="font-mono text-xs tracking-[0.14em] text-faint uppercase">
          Invite requests
          {load.status === "ready" && load.list.length > 0 ? ` · ${load.list.length} open` : ""}
        </h2>
        <Button size="sm" variant="ghost" onClick={refresh}>
          Refresh
        </Button>
      </div>
      {load.status === "loading" && <p className="text-sm text-muted">Loading…</p>}
      {load.status === "error" && (
        <p role="alert" className="text-sm text-failed">
          {load.message}
        </p>
      )}
      {load.status === "ready" && load.list.length === 0 && (
        <p className="text-sm text-muted">No open requests.</p>
      )}
      {load.status === "ready" && load.list.length > 0 && (
        <ul className="border-t border-line">
          {load.list.map((r) => (
            <RequestCard key={r.id} r={r} onDone={drop} />
          ))}
        </ul>
      )}
    </section>
  );
}
