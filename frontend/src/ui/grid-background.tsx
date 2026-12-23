import { cn } from "./cn";

// GridBackground draws the dotted canvas grid with a soft accent glow, fading out at the edges.
export function GridBackground({ className }: { className?: string }) {
  return (
    <div aria-hidden className={cn("pointer-events-none absolute inset-0 overflow-hidden", className)}>
      <div className="bg-dots absolute inset-0 [mask-image:radial-gradient(ellipse_at_center,black_30%,transparent_75%)]" />
      <div className="absolute left-1/2 top-[-20%] h-[480px] w-[720px] -translate-x-1/2 rounded-full bg-accent/20 blur-[120px]" />
      <div className="absolute right-[-10%] top-[30%] h-[320px] w-[420px] rounded-full bg-accent-2/10 blur-[120px]" />
    </div>
  );
}
