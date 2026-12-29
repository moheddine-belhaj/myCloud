"use client";

import { useEffect, type ReactNode } from "react";
import { Button } from "@/ui";
import { loginPath, type User } from "@/lib/auth";
import { refreshSession, useSession } from "@/lib/session";

// RequireSession shows its children only to someone signed in. Anyone else goes to sign-in and comes back
// to this page afterwards. The real protection is on the API: this only decides what the page shows.
export function RequireSession({ children }: { children: (user: User) => ReactNode }) {
  const session = useSession();

  useEffect(() => {
    if (session.status !== "out") return;
    const here = window.location.pathname + window.location.search + window.location.hash;
    window.location.replace(loginPath(here));
  }, [session.status]);

  if (session.status === "in") return <>{children(session.user)}</>;
  if (session.status === "error") {
    return (
      <div role="alert" className="flex flex-col items-start gap-4">
        <p className="text-muted">
          MyCloud can&apos;t be reached right now, so your session couldn&apos;t be checked.
        </p>
        <Button variant="secondary" onClick={() => void refreshSession()}>
          Try again
        </Button>
      </div>
    );
  }
  return (
    <p role="status" className="text-muted">
      {session.status === "out" ? "Taking you to sign in…" : "Checking your session…"}
    </p>
  );
}
