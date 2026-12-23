import { cn } from "./cn";

export const phases = ["pending", "building", "starting", "running", "failed", "deleted"] as const;
export type Phase = (typeof phases)[number];

const styles: Record<Phase, { dot: string; text: string; live: boolean }> = {
  pending: { dot: "bg-pending", text: "text-pending", live: false },
  building: { dot: "bg-building", text: "text-building", live: true },
  starting: { dot: "bg-starting", text: "text-starting", live: true },
  running: { dot: "bg-running", text: "text-running", live: false },
  failed: { dot: "bg-failed", text: "text-failed", live: false },
  deleted: { dot: "bg-faint", text: "text-faint", live: false },
};

// StatusPill shows a deployment phase (the deployer's phases, M7); building and starting pulse.
export function StatusPill({ phase, className }: { phase: Phase; className?: string }) {
  const s = styles[phase];
  return (
    <span
      role="status"
      className={cn(
        "inline-flex items-center gap-2 rounded-full border border-line bg-surface-2 px-3 py-1 font-mono text-xs",
        s.text,
        className,
      )}
    >
      <span aria-hidden className={cn("size-2 rounded-full", s.dot, s.live && "animate-pulse-soft")} />
      {phase}
    </span>
  );
}
