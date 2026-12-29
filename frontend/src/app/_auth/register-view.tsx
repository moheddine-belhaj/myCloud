"use client";

import { useEffect, useState } from "react";
import { Button, cn } from "@/ui";
import { logout } from "@/lib/auth";
import { refreshSession, useSession } from "@/lib/session";
import { CodeForm } from "./code-form";
import { RequestForm } from "./request-form";

const tabs = [
  { id: "request", label: "Request an invite" },
  { id: "code", label: "I have a code" },
] as const;

type Tab = (typeof tabs)[number]["id"];

// SignedIn stands in for the forms while someone is signed in: a new account must not be created inside
// another person's session. "Sign out and continue" keeps the URL, so an invite code stays filled in.
// Why: frontend/README.md#signed-in-on-register.
function SignedIn({ email }: { email: string }) {
  const [busy, setBusy] = useState(false);
  const signOut = async () => {
    setBusy(true);
    try {
      await logout();
    } catch {}
    await refreshSession();
    setBusy(false);
  };
  return (
    <div className="flex flex-col gap-4 rounded-lg border border-line p-5">
      <p className="text-sm text-fg">You&apos;re signed in as {email}.</p>
      <p className="text-sm text-muted">
        To create a new account or request an invite, sign out first. If this invite is for someone else, send
        them the link instead.
      </p>
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => void signOut()} disabled={busy}>
          {busy ? "Signing out…" : "Sign out and continue"}
        </Button>
        <Button href="/apps" variant="secondary">
          Back to your apps
        </Button>
      </div>
    </div>
  );
}

// RegisterView switches between asking for an invite and using one. A link with ?code=… or #code opens
// the code form directly.
export function RegisterView() {
  const session = useSession();
  const [tab, setTab] = useState<Tab>("request");
  const [code, setCode] = useState("");

  useEffect(() => {
    const found = new URLSearchParams(window.location.search).get("code") ?? "";
    if (!found && window.location.hash !== "#code") return;
    const id = window.setTimeout(() => {
      setCode(found);
      setTab("code");
    }, 0);
    return () => window.clearTimeout(id);
  }, []);

  const pick = (t: Tab) => {
    setTab(t);
    window.history.replaceState(null, "", t === "code" ? "#code" : window.location.pathname);
  };

  if (session.status === "in") return <SignedIn email={session.user.email} />;

  return (
    <div className="flex flex-col gap-6">
      <div role="tablist" aria-label="Invite" className="grid grid-cols-2 rounded-lg border border-line p-1">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            id={`tab-${t.id}`}
            aria-selected={tab === t.id}
            aria-controls={`panel-${t.id}`}
            onClick={() => pick(t.id)}
            className={cn(
              "h-9 rounded-md text-sm transition-colors",
              tab === t.id ? "bg-surface-2 text-fg" : "text-muted hover:text-fg",
            )}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
        {tab === "request" ? <RequestForm /> : <CodeForm key={code} initialCode={code} />}
      </div>
    </div>
  );
}
