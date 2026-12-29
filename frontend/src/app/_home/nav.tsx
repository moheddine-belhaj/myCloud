"use client";

import { Menu, X } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { Button, Container, Logo } from "@/ui";
import { logout } from "@/lib/auth";
import { useSession } from "@/lib/session";
import { navLinks } from "./content";

// signOut ends the session and loads the home page fresh, so no page keeps showing account data. If the
// request fails, the session simply runs out after 7 days.
async function signOut() {
  try {
    await logout();
  } catch {}
  window.location.replace(`${window.location.origin}/`);
}

// AccountButtons shows "Sign in" and "Request an invite", or "Your apps" and "Sign out" once signed in.
function AccountButtons({ wide }: { wide?: boolean }) {
  const session = useSession();
  const cls = wide ? "flex-1" : undefined;
  if (session.status === "in") {
    return (
      <>
        <Button
          onClick={() => void signOut()}
          variant={wide ? "secondary" : "ghost"}
          size={wide ? "md" : "sm"}
          className={cls}
        >
          Sign out
        </Button>
        <Button href="/apps" size={wide ? "md" : "sm"} className={cls}>
          Your apps
        </Button>
      </>
    );
  }
  return (
    <>
      <Button href="/login" variant={wide ? "secondary" : "ghost"} size={wide ? "md" : "sm"} className={cls}>
        Sign in
      </Button>
      <Button href="/register" size={wide ? "md" : "sm"} className={cls}>
        Request an invite
      </Button>
    </>
  );
}

// Nav is the fixed top bar, over the hero: logo, section links, and the account buttons (signed in or
// not); a menu button on small screens.
export function Nav() {
  const [open, setOpen] = useState(false);
  return (
    <header className="fixed inset-x-0 top-0 z-50 border-b border-line bg-bg/60 backdrop-blur-xl">
      <Container className="flex h-16 items-center justify-between gap-6">
        <Link href="/" aria-label="MyCloud home">
          <Logo />
        </Link>
        <nav aria-label="Main" className="hidden items-center gap-1 md:flex">
          {navLinks.map((l) => (
            <a
              key={l.href}
              href={l.href}
              className="rounded-md px-3 py-2 text-sm text-muted transition-colors hover:text-fg"
            >
              {l.label}
            </a>
          ))}
        </nav>
        <div className="hidden items-center gap-2 md:flex">
          <AccountButtons />
        </div>
        <button
          type="button"
          className="rounded-md p-2 text-muted hover:text-fg md:hidden"
          aria-label={open ? "Close menu" : "Open menu"}
          aria-expanded={open}
          aria-controls="mobile-menu"
          onClick={() => setOpen((o) => !o)}
        >
          {open ? <X className="size-5" /> : <Menu className="size-5" />}
        </button>
      </Container>
      {open && (
        <nav id="mobile-menu" aria-label="Mobile" className="border-t border-line md:hidden">
          <Container className="flex flex-col gap-1 py-4">
            {navLinks.map((l) => (
              <a
                key={l.href}
                href={l.href}
                onClick={() => setOpen(false)}
                className="rounded-md px-3 py-2 text-muted hover:bg-surface-2 hover:text-fg"
              >
                {l.label}
              </a>
            ))}
            <div className="mt-2 flex gap-2">
              <AccountButtons wide />
            </div>
          </Container>
        </nav>
      )}
    </header>
  );
}
