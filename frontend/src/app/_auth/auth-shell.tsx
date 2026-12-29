import Link from "next/link";
import type { ReactNode } from "react";
import { Container, Logo } from "@/ui";

type Props = { label: string; title: string; sub: string; points: string[]; children: ReactNode };

// AuthShell frames the sign-in and invite pages: the logo back home, a short pitch on the left and the
// form on the right (stacked on a phone).
export function AuthShell({ label, title, sub, points, children }: Props) {
  return (
    <div className="relative min-h-dvh overflow-x-clip">
      <div aria-hidden className="bg-dots pointer-events-none absolute inset-0 opacity-50" />
      <div
        aria-hidden
        className="pointer-events-none absolute top-[-10%] left-1/2 h-[420px] w-[720px] -translate-x-1/2 rounded-full bg-brand/20 blur-[120px]"
      />
      <header className="relative border-b border-line">
        <Container className="flex h-16 items-center justify-between">
          <Link href="/" aria-label="MyCloud home">
            <Logo />
          </Link>
          <Link href="/" className="text-sm text-muted transition-colors hover:text-fg">
            Back home
          </Link>
        </Container>
      </header>
      <main className="relative">
        <Container className="grid gap-12 py-16 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)] lg:gap-20 lg:py-24">
          <div className="flex flex-col gap-6 lg:pt-6">
            <p className="font-mono text-xs tracking-[0.14em] text-faint uppercase">{label}</p>
            <h1 className="text-4xl font-semibold tracking-tight text-balance sm:text-5xl">
              {title}
              <span className="block text-muted">{sub}</span>
            </h1>
            <ul className="mt-2 flex flex-col divide-y divide-line border-y border-line">
              {points.map((p) => (
                <li key={p} className="py-3 text-muted">
                  {p}
                </li>
              ))}
            </ul>
          </div>
          <div>{children}</div>
        </Container>
      </main>
    </div>
  );
}

// PreviewNote says plainly that a form isn't connected to the server yet (the invite request, until M8
// step 4).
export function PreviewNote() {
  return (
    <p className="rounded-lg border border-dashed border-line-strong px-3 py-2 font-mono text-[11px] tracking-[0.12em] text-faint uppercase">
      Preview · not connected to the server yet
    </p>
  );
}
