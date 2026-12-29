"use client";

import { useGSAP } from "@gsap/react";
import gsap from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { Button } from "@/ui";
import { layers } from "./content";
import type { CubeScene, CubeState } from "./cube-3d";
import { heights, offsets } from "./cube-geometry";
import "./cube.css";

gsap.registerPlugin(ScrollTrigger, useGSAP);

const faces = ["top", "bottom", "front", "back", "right", "left"] as const;
const kinds = ["slab-accent", "slab-metal", "slab-glass", "slab-graphite", "slab-dark"] as const;

// Etching draws the engraved mark on a slab's front face.
function Etching({ kind }: { kind: (typeof kinds)[number] }) {
  if (kind === "slab-metal") {
    return (
      <svg viewBox="0 0 300 62" className="absolute inset-0 size-full" aria-hidden>
        <g fill="none" stroke="rgb(0 0 0 / 0.38)" strokeWidth="1.2">
          <rect x="22" y="10" width="256" height="12" rx="2" />
          <rect x="22" y="25" width="256" height="12" rx="2" />
          <rect x="22" y="40" width="256" height="12" rx="2" />
          <line x1="200" y1="16" x2="250" y2="16" />
          <line x1="200" y1="31" x2="250" y2="31" />
          <line x1="200" y1="46" x2="250" y2="46" />
        </g>
        <g fill="#487bff">
          <circle cx="34" cy="16" r="2.2" />
          <circle cx="34" cy="31" r="2.2" />
          <circle cx="34" cy="46" r="2.2" />
        </g>
      </svg>
    );
  }
  if (kind === "slab-dark") {
    return (
      <svg viewBox="0 0 300 62" className="absolute inset-0 size-full" aria-hidden>
        <polyline
          points="20,40 70,40 86,20 102,48 118,30 134,40 190,40 204,14 218,44 232,40 280,40"
          fill="none"
          stroke="#487bff"
          strokeWidth="2"
          strokeLinejoin="round"
          style={{ filter: "drop-shadow(0 0 4px #487bff)" }}
        />
      </svg>
    );
  }
  if (kind === "slab-graphite") {
    return (
      <svg viewBox="0 0 300 48" className="absolute inset-0 size-full" aria-hidden>
        <g fill="none" stroke="rgb(157 184 255 / 0.7)" strokeWidth="2" strokeLinecap="round">
          <path d="M30 26 H270 M95 26 C125 26 125 12 158 12 H210 C232 12 232 26 255 26" />
        </g>
        <g fill="#9db8ff">
          <circle cx="30" cy="26" r="3.5" />
          <circle cx="95" cy="26" r="3.5" />
          <circle cx="158" cy="12" r="3.5" />
          <circle cx="210" cy="12" r="3.5" />
          <circle cx="270" cy="26" r="3.5" />
        </g>
      </svg>
    );
  }
  if (kind === "slab-accent") {
    return (
      <svg viewBox="0 0 300 52" className="absolute inset-0 size-full" aria-hidden>
        <g fill="none" stroke="rgb(255 255 255 / 0.45)" strokeWidth="1.2">
          <rect x="60" y="8" width="180" height="36" rx="3" />
          <line x1="60" y1="15" x2="240" y2="15" />
          <rect x="68" y="21" width="44" height="17" rx="1.5" />
          <rect x="118" y="21" width="56" height="7" rx="1.5" />
          <rect x="118" y="31" width="40" height="7" rx="1.5" />
          <rect x="180" y="21" width="52" height="17" rx="1.5" />
        </g>
      </svg>
    );
  }
  return null;
}

// Core is the glowing mark floating inside the glass slab (the AI layer): a small network of nodes on two
// crossed planes, so it reads as a solid shape from every angle while the cube turns.
function Core() {
  return (
    <>
      {[0, 90].map((deg) => (
        <div key={deg} className="cube-core" style={{ transform: `rotateY(${deg}deg)` }} aria-hidden>
          <svg
            viewBox="0 0 120 60"
            className="h-[60px] w-32"
            style={{ filter: "drop-shadow(0 0 8px #2ee6a6)" }}
          >
            <g fill="none" stroke="#9ff5d6" strokeWidth="3" strokeLinecap="round">
              <path d="M20 30 L60 12 L100 30 L60 48 Z M20 30 L100 30 M60 12 L60 48" />
            </g>
            <g fill="#2ee6a6" stroke="#e0fff3" strokeWidth="2.5">
              <circle cx="20" cy="30" r="6" />
              <circle cx="60" cy="12" r="6" />
              <circle cx="100" cy="30" r="6" />
              <circle cx="60" cy="48" r="6" />
              <circle cx="60" cy="30" r="7" />
            </g>
          </svg>
        </div>
      ))}
    </>
  );
}

// Slab is one layer of the cube: six faces around a centre that the timeline moves.
function Slab({ index, children }: { index: number; children?: ReactNode }) {
  const kind = kinds[index] ?? "slab-dark";
  return (
    <div
      data-slab={index}
      className={`cube-slab ${kind}`}
      style={
        { "--h": `${heights[index]}px`, transform: `translateY(${offsets(3)[index]}px)` } as CSSProperties
      }
    >
      {faces.map((f) => (
        <div key={f} className={`cube-face is-${f}`}>
          {f === "front" && <Etching kind={kind} />}
          {f === "top" && kind === "slab-accent" && (
            <div className="grid size-full place-items-center text-[64px] font-black tracking-tighter text-white/25">
              mc
            </div>
          )}
        </div>
      ))}
      {children}
    </div>
  );
}

// CubeHero is the first screen: the word mark around a layered cube. Scrolling pins it, pushes the
// words away, opens the cube to name each layer, closes it while it turns, and ends on the headline. At rest
// the cube doesn't turn: its slabs float apart a little and settle again.
// The cube is WebGL (cube-3d.ts, loaded after the page); without WebGL the CSS cube stands in, closed.
// With "reduce motion" on, it stays on the first frame. Timeline: frontend/README.md#the-cube-hero.
export function CubeHero() {
  const root = useRef<HTMLElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const labels = useRef<Array<HTMLLIElement | null>>([]);
  const state = useRef<CubeState>({ open: 0, turn: 0, floating: true });
  const [mode, setMode] = useState<"loading" | "webgl" | "css">("loading");

  useEffect(() => {
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    state.current.floating = !reduce;
    let scene: CubeScene | undefined;
    let raf = 0;
    let visible = true;
    let last = performance.now();
    let cancelled = false;
    const el = canvas.current;
    const placeLabels = () => {
      labels.current.forEach((li, i) => {
        if (li && scene) li.style.top = `${scene.labelRow(i)}px`;
      });
    };
    const draw = (dt: number) => scene?.render(dt);
    const loop = (t: number) => {
      const dt = Math.min((t - last) / 1000, 0.05);
      last = t;
      if (visible) draw(dt);
      raf = requestAnimationFrame(loop);
    };
    const fit = new ResizeObserver(() => {
      if (scene && el) {
        scene.resize(el.clientWidth, el.clientHeight);
        placeLabels();
        draw(0);
      }
    });
    const seen = new IntersectionObserver(([e]) => {
      visible = e?.isIntersecting ?? true;
    });
    if (root.current) seen.observe(root.current);
    import("./cube-3d")
      .then(({ createCubeScene }) => {
        if (cancelled || !el) return;
        scene = createCubeScene(el, state.current);
        scene.resize(el.clientWidth, el.clientHeight);
        placeLabels();
        fit.observe(el);
        setMode("webgl");
        if (reduce) draw(0);
        else raf = requestAnimationFrame(loop);
      })
      .catch(() => setMode("css"));
    return () => {
      cancelled = true;
      cancelAnimationFrame(raf);
      fit.disconnect();
      seen.disconnect();
      scene?.dispose();
    };
  }, []);

  useGSAP(
    () => {
      const mm = gsap.matchMedia();
      const shift = () => (window.innerWidth >= 1024 ? "-16vw" : "-24vw");
      const s = state.current;

      mm.add("(prefers-reduced-motion: no-preference)", () => {
        gsap.from("[data-enter]", { opacity: 0, y: 40, duration: 1.2, stagger: 0.12, ease: "power3.out" });

        const at = { immediateRender: false };
        const tl = gsap.timeline({
          defaults: { ease: "power2.inOut" },
          scrollTrigger: {
            trigger: root.current,
            start: "top top",
            end: "+=260%",
            scrub: 1,
            pin: true,
            invalidateOnRefresh: true,
          },
        });
        tl.fromTo(
          "[data-word='0']",
          { xPercent: 0, opacity: 1 },
          { xPercent: -60, opacity: 0, duration: 1, ...at },
          0,
        )
          .fromTo(
            "[data-word='1']",
            { xPercent: 0, opacity: 1 },
            { xPercent: 60, opacity: 0, duration: 1, ...at },
            0,
          )
          .fromTo("[data-intro]", { opacity: 1, y: 0 }, { opacity: 0, y: -20, duration: 0.6, ...at }, 0)
          .fromTo(".cube-stage", { scale: 1, y: 0 }, { scale: 1, y: 40, duration: 1, ...at }, 0)
          .fromTo(".cube-stage", { x: 0 }, { x: shift, duration: 1, ...at }, 1)
          .fromTo(s, { open: 0, turn: 0 }, { open: 1, turn: Math.PI / 4, duration: 1, ...at }, 1)
          .fromTo(
            "[data-label]",
            { opacity: 0, x: -16 },
            { opacity: 1, x: 0, duration: 0.5, stagger: 0.18, ...at },
            1.4,
          )
          .fromTo("[data-label-line]", { scaleX: 0 }, { scaleX: 1, duration: 0.5, stagger: 0.18, ...at }, 1.4)
          .to({}, { duration: 0.8 })
          .to("[data-label]", { opacity: 0, x: 16, duration: 0.5, stagger: 0.06 }, 3)
          .to(s, { open: 0, turn: Math.PI / 2, duration: 1 }, 3.2)
          .to(".cube-stage", { x: 0, scale: 0.9, y: -60, duration: 1 }, 3.2)
          .fromTo(
            "[data-outro]",
            { opacity: 0, y: 40 },
            { opacity: 1, y: 0, duration: 0.8, stagger: 0.1, ...at },
            3.7,
          );
      });
    },
    { scope: root },
  );

  return (
    <section ref={root} className="relative h-dvh min-h-[640px] overflow-hidden pt-16">
      <div
        aria-hidden
        className="cube-glow pointer-events-none absolute left-1/2 top-[42%] h-[70vh] w-[70vw] -translate-x-1/2 -translate-y-1/2"
      />

      <div
        aria-hidden
        data-enter
        className="pointer-events-none absolute inset-x-0 top-[40%] hidden -translate-y-1/2 grid-cols-[1fr_clamp(240px,38vw,600px)_1fr] items-center px-[2vw] sm:grid"
      >
        <span data-word="0" className="wordmark justify-self-end text-[8vw] text-white">
          MY
        </span>
        <span />
        <span data-word="1" className="wordmark justify-self-start text-[8vw] text-white">
          CLOUD
        </span>
      </div>

      <div data-enter aria-hidden className="pointer-events-none absolute inset-x-0 top-[13%] sm:hidden">
        <span data-word="0" className="wordmark block text-center text-[20vw] text-white">
          MYCLOUD
        </span>
      </div>

      <div data-enter className="absolute left-1/2 top-[42%] -translate-x-1/2 -translate-y-1/2 sm:top-[40%]">
        <div className="cube-stage relative">
          <div className="scale-[0.45] sm:scale-75 lg:scale-100">
            <canvas
              ref={canvas}
              aria-hidden
              className={`block h-[920px] w-[760px] transition-opacity duration-700 ${mode === "webgl" ? "opacity-100" : "opacity-0"}`}
            />
            {mode === "css" && (
              <div className="cube-scene absolute inset-0">
                <div className="cube-group">
                  {layers.map((_, i) => (
                    <Slab key={i} index={i}>
                      {i === 2 && <Core />}
                    </Slab>
                  ))}
                </div>
              </div>
            )}
            <ul className="absolute left-1/2 top-1/2" aria-label="What MyCloud runs">
              {layers.map((l, i) => (
                <li
                  key={l.title}
                  ref={(li) => {
                    labels.current[i] = li;
                  }}
                  data-label
                  className="absolute flex items-center opacity-0"
                  style={{
                    left: 300,
                    top: `${(offsets(54)[i] ?? 0) * 0.92}px`,
                    transform: "translateY(-50%)",
                  }}
                >
                  <span data-label-line className="h-px w-12 origin-left bg-line-strong" />
                  <span className="flex flex-col pl-4">
                    <span className="whitespace-nowrap text-2xl font-medium text-fg">{l.title}</span>
                    <span className="whitespace-nowrap font-mono text-xs text-muted">{l.stack}</span>
                  </span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </div>

      <div className="absolute inset-x-0 bottom-0">
        <div className="mx-auto flex w-full max-w-[100rem] items-end justify-between gap-8 px-6 pb-10 sm:px-10">
          <div data-enter className="flex max-w-xl flex-col gap-4">
            <h1
              data-intro
              className="text-balance text-3xl font-medium leading-tight tracking-tight sm:text-5xl"
            >
              Your code, live on a self-hosted cloud.
            </h1>
            <p data-intro className="max-w-md text-pretty text-muted sm:text-lg">
              Web apps, APIs and databases, built, isolated and watched from one place. Self-hosted, and
              invite-only for now.
            </p>
            <div data-intro className="mt-2 flex flex-wrap gap-3">
              <Button href="/register" size="lg">
                Request an invite
              </Button>
              <Button href="#how" size="lg" variant="secondary">
                See how it works
              </Button>
            </div>
          </div>
        </div>
      </div>

      <div className="pointer-events-none absolute inset-x-0 bottom-[8%] flex flex-col items-center gap-8 px-6 text-center">
        <p
          data-outro
          className="text-balance text-5xl font-semibold tracking-tighter opacity-0 sm:text-7xl lg:text-8xl"
        >
          Deploy from Git.
          <br />
          <span className="text-muted">Watch it come alive.</span>
        </p>
        <div data-outro className="pointer-events-auto opacity-0">
          <Button href="/register" size="lg">
            Request an invite
          </Button>
        </div>
      </div>
    </section>
  );
}
