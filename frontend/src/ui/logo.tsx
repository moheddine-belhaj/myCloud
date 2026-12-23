import { cn } from "./cn";

// Logo is the MyCloud mark (two blocks joined by a wire) with the word mark.
export function Logo({ className, mark = false }: { className?: string; mark?: boolean }) {
  return (
    <span className={cn("inline-flex items-center gap-2.5 font-semibold tracking-tight text-fg", className)}>
      <svg viewBox="0 0 32 32" className="size-7" aria-hidden>
        <defs>
          <linearGradient id="logo-g" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="#8b5cf6" />
            <stop offset="1" stopColor="#3b82f6" />
          </linearGradient>
        </defs>
        <rect x="1" y="1" width="30" height="30" rx="8" fill="url(#logo-g)" />
        <rect x="6.5" y="8" width="8" height="8" rx="2.5" fill="white" />
        <rect x="17.5" y="16" width="8" height="8" rx="2.5" fill="white" fillOpacity="0.85" />
        <path
          d="M14.5 12 H17 Q19.5 12 19.5 14.5 V16"
          stroke="white"
          strokeWidth="1.8"
          fill="none"
          strokeLinecap="round"
        />
      </svg>
      {!mark && <span>MyCloud</span>}
    </span>
  );
}
