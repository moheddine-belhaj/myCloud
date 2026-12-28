import { cn } from "./cn";

type Props = { name: string; ratio?: "wide" | "square" | "tall"; chrome?: boolean; className?: string };

const ratios = { wide: "aspect-[16/9]", square: "aspect-square", tall: "aspect-[4/5]" };

// AnimationSlot reserves the frame of an animation that isn't built yet: same size and border as the
// final one, so the layout doesn't move when it arrives. name says which animation goes there.
export function AnimationSlot({ name, ratio = "wide", chrome = false, className }: Props) {
  return (
    <figure
      data-animation-slot={name}
      className={cn(
        "relative overflow-hidden rounded-card border border-line bg-surface",
        ratios[ratio],
        className,
      )}
    >
      {chrome && (
        <div className="flex h-10 items-center gap-1.5 border-b border-line px-4">
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="size-2.5 rounded-full bg-white/15" />
        </div>
      )}
      <div className="bg-dots absolute inset-0 opacity-60" aria-hidden />
      <figcaption className="absolute inset-0 flex items-center justify-center">
        <span className="rounded-full border border-dashed border-line-strong bg-bg/70 px-3 py-1 font-mono text-xs text-faint">
          animation · {name}
        </span>
      </figcaption>
    </figure>
  );
}
