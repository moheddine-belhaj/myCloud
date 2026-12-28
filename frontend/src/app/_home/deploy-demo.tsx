"use client";

import { useEffect, useState } from "react";
import { StatusPill, cn, type Phase } from "@/ui";
import { steps } from "./content";

const terminal: ReadonlyArray<ReadonlyArray<{ text: string; tone?: "cmd" | "ok" | "dim" }>> = [
  [
    { text: "$ cat app.json", tone: "cmd" },
    { text: '{ "name": "hello",', tone: "dim" },
    { text: '  "services": [ web: node 24, db: postgres 18 ],', tone: "dim" },
    { text: '  "wires": [ web → db ] }', tone: "dim" },
    { text: "✓ valid against the spec schema", tone: "ok" },
  ],
  [
    { text: "$ curl -X POST /api/deployments --data @app.json", tone: "cmd" },
    { text: "202 Accepted", tone: "ok" },
    { text: "building image from github.com/you/hello@main", tone: "dim" },
    { text: "creating namespace, network walls, database", tone: "dim" },
    { text: "rolling out web (1 replica)", tone: "dim" },
  ],
  [
    { text: "$ curl https://hello-you.mohedine.dev", tone: "cmd" },
    { text: "200 OK", tone: "ok" },
    { text: "Hello from hello, database connected.", tone: "dim" },
  ],
];

const flow: Phase[] = ["pending", "building", "starting", "running"];

// phaseAt returns the phase the status panel shows for a tab after `tick` steps of the timer.
function phaseAt(tab: number, tick: number): Phase | null {
  if (tab === 0) return null;
  if (tab === 2) return "running";
  return flow[Math.min(tick, 2)] ?? "pending";
}

// DeployDemo is the "How it works" window: tabs Describe, Deploy, Run over a simulated terminal and the
// live status. It plays by itself until someone picks a tab. Nothing in it is real; it says so.
// Timings: frontend/README.md#the-deploy-demo.
export function DeployDemo() {
  const [tab, setTab] = useState(0);
  const [tick, setTick] = useState(0);
  const [auto, setAuto] = useState(true);

  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const id = window.setInterval(() => setTick((t) => t + 1), 1400);
    return () => window.clearInterval(id);
  }, [tab]);

  useEffect(() => {
    if (!auto || tick < 4) return;
    const next = window.setTimeout(() => {
      setTab((t) => (t + 1) % steps.length);
      setTick(0);
    }, 0);
    return () => window.clearTimeout(next);
  }, [auto, tick]);

  const pick = (i: number) => {
    setAuto(false);
    setTab(i);
    setTick(window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 3 : 0);
  };

  const phase = phaseAt(tab, tick);
  const lines = terminal[tab] ?? [];

  return (
    <div className="relative">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-[10%] -bottom-16 h-40 rounded-full bg-signal/15 blur-[90px]"
      />
      <div
        role="tablist"
        aria-label="Deploy steps"
        className="relative grid grid-cols-3 border-b border-line"
      >
        {steps.map((s, i) => (
          <button
            key={s.title}
            type="button"
            role="tab"
            id={`demo-tab-${i}`}
            aria-selected={tab === i}
            aria-controls="demo-panel"
            onClick={() => pick(i)}
            className={cn(
              "flex flex-col gap-2 border-t-2 py-5 pr-4 text-left transition-colors",
              tab === i ? "border-signal" : "border-transparent hover:border-line-strong",
            )}
          >
            <span className="font-mono text-xs tracking-[0.14em] whitespace-nowrap text-faint uppercase">
              <span className="hidden sm:inline">{String(i + 1).padStart(2, "0")} · </span>
              {s.title}
            </span>
            <span
              className={cn("hidden text-sm leading-relaxed sm:block", tab === i ? "text-fg" : "text-muted")}
            >
              {s.text}
            </span>
          </button>
        ))}
      </div>
      <figure
        id="demo-panel"
        role="tabpanel"
        aria-labelledby={`demo-tab-${tab}`}
        className="relative mt-8 overflow-hidden rounded-card border border-line bg-surface"
      >
        <div className="flex h-10 items-center gap-1.5 border-b border-line px-4">
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="ml-auto font-mono text-[11px] tracking-[0.14em] text-faint uppercase">
            Demo · simulated
          </span>
        </div>
        <div className="grid md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
          <pre className="min-h-64 overflow-x-auto p-5 font-mono text-[13px] leading-7">
            {lines.map((l) => (
              <div
                key={l.text}
                className={cn(
                  l.tone === "cmd" && "text-fg",
                  l.tone === "ok" && "text-running",
                  l.tone === "dim" && "text-muted",
                )}
              >
                {l.text}
              </div>
            ))}
          </pre>
          <div className="flex flex-col gap-4 border-t border-line p-5 md:border-t-0 md:border-l">
            <p className="font-mono text-xs tracking-[0.14em] text-faint uppercase">Status</p>
            {phase ? (
              <ol className="flex flex-col gap-3">
                {flow.map((p, i) => {
                  const now = flow.indexOf(phase);
                  return (
                    <li key={p} className="flex h-7 items-center gap-3 font-mono text-xs">
                      {i === now ? (
                        <StatusPill phase={p} />
                      ) : (
                        <span className={cn("px-3", i < now ? "text-muted" : "text-faint/50")}>
                          {i < now ? "✓ " : ""}
                          {p}
                        </span>
                      )}
                    </li>
                  );
                })}
              </ol>
            ) : (
              <p className="text-sm leading-relaxed text-muted">
                Nothing runs yet. The spec is checked first.
              </p>
            )}
            {tab === 2 && <p className="font-mono text-sm text-accent-fg">https://hello-you.mohedine.dev</p>}
          </div>
        </div>
      </figure>
    </div>
  );
}
