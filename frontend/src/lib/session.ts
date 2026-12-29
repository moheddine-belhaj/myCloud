"use client";

import { useEffect, useSyncExternalStore } from "react";
import { me, type User } from "./auth";

export type Session =
  { status: "loading" } | { status: "out" } | { status: "in"; user: User } | { status: "error" };

const loading: Session = { status: "loading" };
let current: Session = loading;
let request: Promise<void> | null = null;
const listeners = new Set<() => void>();

// set stores a new session state and tells every component that shows it.
function set(s: Session) {
  current = s;
  listeners.forEach((l) => l());
}

// refreshSession asks auth who is signed in. Calls at the same time share one request.
export function refreshSession(): Promise<void> {
  request ??= me()
    .then((user) => set(user ? { status: "in", user } : { status: "out" }))
    .catch(() => set({ status: "error" }))
    .finally(() => {
      request = null;
    });
  return request;
}

// useSession gives a component the session and loads it once per page. The server render and the first
// client render say "loading", so static pages hydrate without a mismatch.
export function useSession(): Session {
  const s = useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => current,
    () => loading,
  );
  useEffect(() => {
    if (current.status === "loading") void refreshSession();
  }, []);
  return s;
}
