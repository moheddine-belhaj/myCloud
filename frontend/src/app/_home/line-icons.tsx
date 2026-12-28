import type { ReactNode } from "react";

const paths: Record<string, ReactNode> = {
  git: (
    <>
      <path d="M8 40 L24 48 L40 40 L24 32 Z" />
      <circle cx="16" cy="12" r="3" />
      <circle cx="16" cy="30" r="3" />
      <circle cx="32" cy="18" r="3" className="transition-colors group-hover:stroke-signal" />
      <path d="M16 15 V27 M32 21 C32 26 22 24 18 28" />
    </>
  ),
  db: (
    <>
      <ellipse cx="24" cy="12" rx="13" ry="5" className="transition-colors group-hover:stroke-signal" />
      <path d="M11 12 V34 C11 37 17 39 24 39 C31 39 37 37 37 34 V12" />
      <path d="M11 23 C11 26 17 28 24 28 C31 28 37 26 37 23" />
    </>
  ),
  walls: (
    <>
      <path d="M6 30 L24 39 L42 30 L24 21 Z" />
      <path d="M24 21 V39" />
      <path d="M15 25.5 V12 L24 7.5 L33 12 V25.5" strokeDasharray="2 3" />
      <path d="M15 34.5 L15 26 L24 21" className="transition-colors group-hover:stroke-signal" />
    </>
  ),
  vault: (
    <>
      <path d="M8 16 L24 8 L40 16 L40 34 L24 42 L8 34 Z" />
      <path d="M8 16 L24 24 L40 16 M24 24 V42" />
      <ellipse cx="32" cy="29" rx="3.5" ry="4.5" className="transition-colors group-hover:stroke-signal" />
    </>
  ),
  pulse: (
    <>
      <path d="M6 32 L24 41 L42 32 L24 23 Z" />
      <path
        d="M8 20 L16 20 L19 12 L24 28 L28 16 L31 20 L40 20"
        className="transition-colors group-hover:stroke-signal"
      />
    </>
  ),
  key: (
    <>
      <circle cx="16" cy="18" r="7" className="transition-colors group-hover:stroke-signal" />
      <path d="M21 23 L38 40 M31 33 L35 29 M35 37 L39 33" />
      <path d="M6 38 L18 44" strokeDasharray="2 3" />
    </>
  ),
};

// LineIcon draws one of the small isometric line drawings of the feature grid; its key line turns
// mint green when the card is hovered.
export function LineIcon({ name }: { name: string }) {
  return (
    <svg
      viewBox="0 0 48 48"
      className="size-12 text-white/50"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.3"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      {paths[name]}
    </svg>
  );
}
