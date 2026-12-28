"use client";

import { useEffect, useRef, useState } from "react";
import { SectionHeading, cn } from "@/ui";
import { stackLayers } from "./content";

type P = [number, number, number];

const scale = 220;
const thick = 0.12;
const gap = 0.62;

// xy projects a point of the unit slab (x, y across, z up) to SVG coordinates.
function xy([x, y, z]: P): [number, number] {
  return [(x - y) * 0.866 * scale, (x + y) * 0.5 * scale - z * scale];
}

// iso is xy as an SVG "x,y" pair.
function iso(p: P): string {
  const [sx, sy] = xy(p);
  return `${sx.toFixed(1)},${sy.toFixed(1)}`;
}

// poly returns the SVG points attribute of a polygon given in slab coordinates.
function poly(points: P[]): string {
  return points.map(iso).join(" ");
}

// rect returns a rectangle on a slab's top face, from (x0, y0) to (x1, y1) at height z.
function rect(x0: number, y0: number, x1: number, y1: number, z: number): string {
  return poly([
    [x0, y0, z],
    [x1, y0, z],
    [x1, y1, z],
    [x0, y1, z],
  ]);
}

// details draws the marks on a slab's top face: files and a wire, four platform parts, two nodes.
function details(index: number, z: number) {
  if (index === 0) {
    return (
      <>
        <polygon points={rect(0.14, 0.18, 0.44, 0.5, z)} />
        <polygon points={rect(0.56, 0.18, 0.86, 0.5, z)} />
        <polyline
          points={poly([
            [0.44, 0.34, z],
            [0.56, 0.34, z],
          ])}
        />
        <polygon points={rect(0.14, 0.62, 0.86, 0.82, z)} strokeDasharray="4 4" />
      </>
    );
  }
  if (index === 1) {
    return (
      <>
        <polygon points={rect(0.12, 0.12, 0.46, 0.46, z)} />
        <polygon points={rect(0.54, 0.12, 0.88, 0.46, z)} />
        <polygon points={rect(0.12, 0.54, 0.46, 0.88, z)} />
        <polygon points={rect(0.54, 0.54, 0.88, 0.88, z)} />
      </>
    );
  }
  return (
    <>
      <polygon points={rect(0.12, 0.2, 0.46, 0.8, z)} />
      <polygon points={rect(0.54, 0.2, 0.88, 0.8, z)} />
      {[0.32, 0.44, 0.56, 0.68].map((y) => (
        <polyline
          key={y}
          points={poly([
            [0.18, y, z],
            [0.4, y, z],
          ])}
        />
      ))}
      {[0.32, 0.44, 0.56, 0.68].map((y) => (
        <polyline
          key={`b${y}`}
          points={poly([
            [0.6, y, z],
            [0.82, y, z],
          ])}
        />
      ))}
    </>
  );
}

// Slab draws one layer of the diagram: sides, top face, its marks and a label; active ones turn mint green.
function Slab({ index, active }: { index: number; active: boolean }) {
  const z = (stackLayers.length - 1 - index) * gap;
  const top = z + thick;
  const [lx, ly] = xy([1, 0, top]);
  return (
    <g
      className={cn("transition-[stroke,opacity] duration-500", active ? "stroke-signal" : "stroke-white/25")}
      strokeWidth="1.2"
      strokeLinejoin="round"
    >
      <ellipse
        cx="0"
        cy={(0.5 * scale - top * scale).toFixed(1)}
        rx={scale * 0.95}
        ry={scale * 0.5}
        fill="url(#stack-glow)"
        stroke="none"
        className={cn("transition-opacity duration-500", active ? "opacity-100" : "opacity-0")}
      />
      <polygon
        className="fill-[#0e1014]"
        points={poly([
          [0, 1, z],
          [1, 1, z],
          [1, 1, top],
          [0, 1, top],
        ])}
      />
      <polygon
        className="fill-[#0b0d10]"
        points={poly([
          [1, 0, z],
          [1, 1, z],
          [1, 1, top],
          [1, 0, top],
        ])}
      />
      <polygon className="fill-[#14171d]" points={rect(0, 0, 1, 1, top)} />
      <polygon
        className={cn("transition-opacity duration-500 fill-signal", active ? "opacity-10" : "opacity-0")}
        points={rect(0, 0, 1, 1, top)}
      />
      <g fill="none">{details(index, top)}</g>
      <line x1={lx + 12} y1={ly} x2={lx + 52} y2={ly} strokeDasharray="2 3" />
      <text
        x={lx + 60}
        y={ly + 4}
        stroke="none"
        className={cn(
          "font-mono text-[13px] tracking-[0.14em] uppercase transition-[fill] duration-500",
          active ? "fill-fg" : "fill-white/40",
        )}
      >
        {stackLayers[index]?.label}
      </text>
    </g>
  );
}

const corners: ReadonlyArray<[number, number]> = [
  [0, 1],
  [1, 1],
  [1, 0],
];

// Connectors draws the dashed lines from a slab's visible corners up to the slab above it.
function Connectors({ index }: { index: number }) {
  const z = (stackLayers.length - 1 - index) * gap + thick;
  return corners.map(([x, y]) => {
    const [x1, y1] = xy([x, y, z]);
    const [x2, y2] = xy([x, y, z + gap - thick]);
    return (
      <line
        key={`${x}${y}`}
        x1={x1}
        y1={y1}
        x2={x2}
        y2={y2}
        className="stroke-white/15"
        strokeDasharray="3 4"
      />
    );
  });
}

// StackDiagram is "The stack": an isometric drawing of the three layers between your code and a running
// app. The drawing stays in place while the text beside it scrolls; the layer being read lights up.
// How it works: frontend/README.md#the-stack-diagram.
export function StackDiagram() {
  const [active, setActive] = useState(0);
  const items = useRef<Array<HTMLElement | null>>([]);

  useEffect(() => {
    const seen = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => {
          if (e.isIntersecting) setActive(Number((e.target as HTMLElement).dataset.index));
        });
      },
      { rootMargin: "-50% 0px -50% 0px" },
    );
    items.current.forEach((el) => el && seen.observe(el));
    return () => seen.disconnect();
  }, []);

  return (
    <section id="stack" className="scroll-mt-16 border-t border-line py-28">
      <div className="mx-auto w-full max-w-6xl px-6">
        <SectionHeading
          label="The stack"
          title="Three layers between your code"
          sub="and a running app."
          text="You only touch the top one. The platform and the cluster under it are set up once and kept in Git."
        />
        <div className="mt-16 grid gap-12 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
          <div className="md:sticky md:top-24 md:h-[min(560px,calc(100vh-8rem))]">
            <svg
              viewBox="-220 -330 600 600"
              className="size-full max-h-[560px]"
              role="img"
              aria-label="Three stacked layers: you, MyCloud, cluster"
            >
              <defs>
                <radialGradient id="stack-glow">
                  <stop offset="0" stopColor="#2ee6a6" stopOpacity="0.22" />
                  <stop offset="1" stopColor="#2ee6a6" stopOpacity="0" />
                </radialGradient>
              </defs>
              {[2, 1, 0].map((i) => (
                <g key={i}>
                  <Slab index={i} active={active === i} />
                  {i > 0 && <Connectors index={i} />}
                </g>
              ))}
            </svg>
          </div>
          <ol className="flex flex-col">
            {stackLayers.map((l, i) => (
              <li
                key={l.title}
                data-index={i}
                ref={(el) => {
                  items.current[i] = el;
                }}
                className={cn(
                  "flex flex-col justify-center gap-4 border-t border-line py-10 transition-opacity duration-500 md:min-h-[60vh]",
                  active === i ? "md:opacity-100" : "md:opacity-35",
                )}
              >
                <p className="font-mono text-xs tracking-[0.14em] text-faint uppercase">
                  {String(i + 1).padStart(2, "0")} · {l.label}
                </p>
                <h3 className="text-2xl font-medium tracking-tight">{l.title}</h3>
                <p className="leading-relaxed text-muted">{l.text}</p>
                <ul className="flex flex-wrap gap-2">
                  {l.parts.map((p) => (
                    <li
                      key={p}
                      className="rounded-md border border-line px-2.5 py-1 font-mono text-xs text-muted"
                    >
                      {p}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ol>
        </div>
      </div>
    </section>
  );
}
