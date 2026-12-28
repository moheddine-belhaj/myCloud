"use client";

import { useEffect, useRef } from "react";

const interactive = "a, button, [role='tab'], [role='button'], summary, label, [data-cursor='hover']";
const typing = "input, textarea, select, [contenteditable='true']";

// Cursor replaces the system pointer on mouse devices with a small stone-blue circle that follows it.
// The circle grows and turns mint over links and buttons, shrinks on click, and hides over text fields (the normal
// I-beam shows there). Touch screens and "reduce motion" keep the system cursor. Details:
// frontend/README.md#the-cursor.
export function Cursor() {
  const ring = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const fine = window.matchMedia("(pointer: fine)");
    const still = window.matchMedia("(prefers-reduced-motion: reduce)");
    if (!fine.matches || still.matches) return;

    const root = document.documentElement;
    const pos = { x: -100, y: -100 };
    const trail = { x: -100, y: -100, s: 1 };
    const look = { hover: false, down: false, text: false, shown: false };
    let frame = 0;
    let last = performance.now();

    const paint = (now: number) => {
      const k = 1 - Math.pow(0.55, (now - last) / 16.7);
      last = now;
      trail.x += (pos.x - trail.x) * k;
      trail.y += (pos.y - trail.y) * k;
      const target = look.text ? 0 : look.down ? 0.75 : look.hover ? 1.8 : 1;
      trail.s += (target - trail.s) * Math.min(1, k * 1.25);
      if (ring.current) {
        ring.current.style.transform = `translate3d(${trail.x}px, ${trail.y}px, 0) scale(${trail.s})`;
        ring.current.style.opacity = look.shown ? "1" : "0";
        ring.current.dataset.hover = String(look.hover);
      }
      frame = requestAnimationFrame(paint);
    };

    const move = (e: PointerEvent) => {
      if (e.pointerType !== "mouse") return;
      pos.x = e.clientX;
      pos.y = e.clientY;
      if (!look.shown) {
        trail.x = pos.x;
        trail.y = pos.y;
        look.shown = true;
        root.classList.add("has-cursor");
      }
      const el = e.target instanceof Element ? e.target : null;
      look.text = Boolean(el?.closest(typing));
      look.hover = !look.text && Boolean(el?.closest(interactive));
    };
    const press = () => (look.down = true);
    const release = () => (look.down = false);
    const leave = () => (look.shown = false);
    const enter = () => (look.shown = root.classList.contains("has-cursor"));

    window.addEventListener("pointermove", move, { passive: true });
    window.addEventListener("pointerdown", press);
    window.addEventListener("pointerup", release);
    document.addEventListener("pointerleave", leave);
    document.addEventListener("pointerenter", enter);
    frame = requestAnimationFrame(paint);

    return () => {
      cancelAnimationFrame(frame);
      root.classList.remove("has-cursor");
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerdown", press);
      window.removeEventListener("pointerup", release);
      document.removeEventListener("pointerleave", leave);
      document.removeEventListener("pointerenter", enter);
    };
  }, []);

  return (
    <div
      aria-hidden
      className="pointer-events-none fixed inset-0 z-[100] hidden [@media(pointer:fine)]:block"
    >
      <div
        ref={ring}
        className="cursor-ring absolute -top-2.5 -left-2.5 size-5 rounded-full border-[1.5px] border-accent opacity-0 transition-[opacity,background-color,border-color] duration-200"
      />
    </div>
  );
}
