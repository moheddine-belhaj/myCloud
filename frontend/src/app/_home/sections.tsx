import { AnimationSlot, Button, Container, SectionHeading, cn } from "@/ui";
import { demoSpec, features, rows } from "./content";
import { DeployDemo } from "./deploy-demo";
import { LineIcon } from "./line-icons";

// HowItWorks is the three steps of a deploy, played in the simulated deploy window.
export function HowItWorks() {
  return (
    <section id="how" className="scroll-mt-16 border-t border-line py-28">
      <Container className="flex flex-col gap-14">
        <SectionHeading
          label="How it works"
          title="From a spec to a live URL."
          sub="In three steps."
          text="No YAML to write and no cluster to learn. The platform turns one small file into a running, isolated app."
        />
        <DeployDemo />
      </Container>
    </section>
  );
}

// Platform alternates text and animation frames, one row per part of the platform.
export function Platform() {
  return (
    <section id="platform" className="scroll-mt-16 border-t border-line py-28">
      <Container className="flex flex-col gap-28">
        {rows.map((r, i) => (
          <div key={r.slot} className="grid items-center gap-12 md:grid-cols-2">
            <div className={cn("flex flex-col gap-6", i % 2 === 1 && "md:order-2")}>
              <SectionHeading label={r.label} title={r.title} text={r.text} />
              <ul className="flex flex-col divide-y divide-line border-y border-line">
                {r.points.map((p) => (
                  <li key={p} className="py-3 text-fg">
                    {p}
                  </li>
                ))}
              </ul>
            </div>
            <AnimationSlot name={r.slot} ratio="square" />
          </div>
        ))}
      </Container>
    </section>
  );
}

// Features is "What you get": a grid of capabilities, each with a small line drawing.
export function Features() {
  return (
    <section id="features" className="scroll-mt-16 border-t border-line py-28">
      <Container className="flex flex-col gap-14">
        <SectionHeading
          label="Features"
          title="What you get."
          sub="Already wired and locked down."
          text="The parts you'd otherwise wire together yourself."
        />
        <ul className="grid border-t border-l border-line sm:grid-cols-2 lg:grid-cols-3">
          {features.map((f) => (
            <li
              key={f.title}
              className="group flex flex-col gap-4 border-r border-b border-line p-8 transition-colors hover:bg-surface"
            >
              <LineIcon name={f.icon} />
              <h3 className="mt-4 font-medium">{f.title}</h3>
              <p className="leading-relaxed text-muted">{f.text}</p>
            </li>
          ))}
        </ul>
      </Container>
    </section>
  );
}

// tokens splits a JSON text into keys, strings, numbers and the rest, to colour it without a library.
function tokens(json: string) {
  const parts = json.split(/("(?:[^"\\]|\\.)*"|\b\d+\b)/g);
  return parts.map((t, i) => {
    const isString = t.startsWith('"');
    const isKey = isString && (parts[i + 1] ?? "").trimStart().startsWith(":");
    const cls = isKey
      ? "text-accent-fg"
      : isString
        ? "text-fg"
        : /^\d+$/.test(t)
          ? "text-accent"
          : "text-muted";
    return (
      <span key={i} className={cls}>
        {t}
      </span>
    );
  });
}

// Spec shows the deployment spec next to a short explanation.
export function Spec() {
  return (
    <section id="spec" className="scroll-mt-16 border-t border-line py-28">
      <Container className="grid items-center gap-12 md:grid-cols-2">
        <div className="flex flex-col gap-6">
          <SectionHeading
            label="Spec"
            title="One small file"
            sub="describes your app."
            text="The same file works from the API today and from the canvas tomorrow. It's checked before anything runs, so a typo fails fast instead of half-deploying."
          />
          <ul className="flex flex-col divide-y divide-line border-y border-line">
            {[
              "Services, versions and wires",
              "Secrets by name, values stored apart",
              "Validated against a JSON Schema",
            ].map((p) => (
              <li key={p} className="py-3">
                {p}
              </li>
            ))}
          </ul>
        </div>
        <figure className="overflow-hidden rounded-card border border-line bg-surface">
          <figcaption className="border-b border-line px-5 py-3 font-mono text-xs text-muted">
            app.json
          </figcaption>
          <pre className="overflow-x-auto p-5 font-mono text-[13px] leading-relaxed">
            <code>{tokens(demoSpec)}</code>
          </pre>
        </figure>
      </Container>
    </section>
  );
}

// CallToAction is the closing line before the footer.
export function CallToAction() {
  return (
    <section className="border-t border-line py-28">
      <Container className="flex flex-col items-start gap-8 md:flex-row md:items-end md:justify-between">
        <h2 className="max-w-2xl text-balance text-4xl font-semibold tracking-tight sm:text-5xl">
          Your next app
          <span className="block text-muted">is one Apply away.</span>
        </h2>
        <div className="flex flex-wrap gap-3">
          <Button href="/register" size="lg">
            Request an invite
          </Button>
          <Button href="/login" size="lg" variant="secondary">
            Sign in
          </Button>
        </div>
      </Container>
    </section>
  );
}
