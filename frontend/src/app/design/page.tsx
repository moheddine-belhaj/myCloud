import type { Metadata } from "next";
import type { ReactNode } from "react";
import {
  AnimationSlot,
  Badge,
  Button,
  Card,
  GridBackground,
  Input,
  Logo,
  SectionHeading,
  StatusPill,
  phases,
} from "@/ui";

export const metadata: Metadata = { title: "Design system", robots: { index: false } };

const colors = [
  ["bg", "bg-bg"],
  ["surface", "bg-surface"],
  ["surface-2", "bg-surface-2"],
  ["fg", "bg-fg"],
  ["muted", "bg-muted"],
  ["faint", "bg-faint"],
  ["brand", "bg-brand"],
  ["accent", "bg-accent"],
  ["signal", "bg-signal"],
  ["building", "bg-building"],
  ["starting", "bg-starting"],
  ["running", "bg-running"],
  ["failed", "bg-failed"],
] as const;

// Section is one titled block of the design page.
function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-4">
      <h2 className="text-sm text-muted">{title}</h2>
      {children}
    </section>
  );
}

// DesignPage shows every token and component of src/ui in one place, to review the look.
export default function DesignPage() {
  return (
    <main className="relative isolate mx-auto flex max-w-5xl flex-col gap-14 px-6 py-16">
      <GridBackground className="-z-10" />
      <header className="flex items-center justify-between">
        <Logo />
        <Badge>design system</Badge>
      </header>

      <Section title="Colours">
        <div className="grid grid-cols-3 gap-3 sm:grid-cols-6">
          {colors.map(([name, cls]) => (
            <div key={name} className="flex flex-col gap-2">
              <div className={`h-14 rounded-lg border border-line ${cls}`} />
              <span className="font-mono text-xs text-muted">{name}</span>
            </div>
          ))}
        </div>
      </Section>

      <Section title="Type">
        <p className="text-5xl font-semibold tracking-tight">
          Ship it. <span className="text-muted">Live.</span>
        </p>
        <p className="text-lg text-muted">Body text in Geist Sans, muted for secondary lines.</p>
        <p className="font-mono text-sm text-accent-fg">https://hello-you.mohedine.dev</p>
      </Section>

      <Section title="Buttons">
        <div className="flex flex-wrap items-center gap-3">
          <Button>Primary</Button>
          <Button variant="secondary">Secondary</Button>
          <Button variant="ghost">Ghost</Button>
          <Button size="sm">Small</Button>
          <Button size="lg">Large</Button>
          <Button disabled>Disabled</Button>
        </div>
      </Section>

      <Section title="Inputs">
        <div className="grid max-w-xl gap-4 sm:grid-cols-2">
          <Input label="Email" type="email" placeholder="you@example.com" hint="We never share it." />
          <Input label="Username" defaultValue="Bad Name" error="Lowercase letters and digits, 3–20." />
        </div>
      </Section>

      <Section title="Status">
        <div className="flex flex-wrap gap-2">
          {phases.map((p) => (
            <StatusPill key={p} phase={p} />
          ))}
        </div>
      </Section>

      <Section title="Section heading and animation slot">
        <SectionHeading title="A section title" text="One intro line under the title, muted." />
        <AnimationSlot name="example" chrome />
      </Section>

      <Section title="Cards and badges">
        <div className="grid gap-4 sm:grid-cols-2">
          <Card>
            <div className="flex items-center justify-between">
              <span className="font-medium">hello</span>
              <StatusPill phase="running" />
            </div>
            <p className="mt-2 font-mono text-xs text-muted">hello-you.mohedine.dev</p>
          </Card>
          <Card glow>
            <div className="flex gap-2">
              <Badge>node 24</Badge>
              <Badge>postgres 18</Badge>
            </div>
            <p className="mt-3 text-sm text-muted">A card with the accent glow.</p>
          </Card>
        </div>
      </Section>
    </main>
  );
}
