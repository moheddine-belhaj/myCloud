import { AnimationSlot, Button, Container, SectionHeading, cn } from "@/ui";
import { demoSpec, features, rows, steps } from "./content";

// HowItWorks lists the three steps of a deploy in order, then the frame of the deploy-flow animation.
export function HowItWorks() {
  return (
    <section id="how" className="scroll-mt-16 py-28">
      <Container className="flex flex-col gap-14">
        <SectionHeading
          title="From a spec to a live URL in three steps"
          text="No YAML to write and no cluster to learn. The platform turns one small file into a running, isolated app."
        />
        <ol className="grid gap-10 md:grid-cols-3 md:gap-8">
          {steps.map((s, i) => (
            <li key={s.title} className="flex flex-col gap-3 border-t border-line-strong pt-5">
              <span className="font-mono text-sm text-muted">{i + 1}</span>
              <h3 className="text-xl font-medium">{s.title}</h3>
              <p className="leading-relaxed text-muted">{s.text}</p>
            </li>
          ))}
        </ol>
        <AnimationSlot name="deploy-flow" />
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
              <SectionHeading title={r.title} text={r.text} />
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

// Features is "What you get": one line per capability, the name and how the platform does it.
export function Features() {
  return (
    <section id="features" className="scroll-mt-16 border-t border-line py-28">
      <Container className="grid gap-12 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <SectionHeading
          title="What you get"
          text="The parts you'd otherwise wire together yourself, already connected and locked down."
        />
        <dl className="divide-y divide-line border-y border-line">
          {features.map((f) => (
            <div key={f.title} className="grid gap-1 py-5 sm:grid-cols-[14rem_minmax(0,1fr)] sm:gap-6">
              <dt className="font-medium">{f.title}</dt>
              <dd className="leading-relaxed text-muted">{f.text}</dd>
            </div>
          ))}
        </dl>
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
        ? "text-running"
        : /^\d+$/.test(t)
          ? "text-building"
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
            title="One small file describes your app"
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
          Your next app is one Apply away.
        </h2>
        <div className="flex flex-wrap gap-3">
          <Button href="/register" size="lg">
            Get an invite
          </Button>
          <Button href="/login" size="lg" variant="secondary">
            Sign in
          </Button>
        </div>
      </Container>
    </section>
  );
}
