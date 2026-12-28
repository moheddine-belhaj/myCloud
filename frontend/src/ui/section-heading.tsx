import type { ReactNode } from "react";
import { cn } from "./cn";

type Props = {
  label?: string;
  title: ReactNode;
  sub?: ReactNode;
  text?: ReactNode;
  align?: "left" | "center";
  className?: string;
};

// SectionHeading opens a section: a small mono label, a title whose second line (sub) is grey, and an
// intro line. Style notes: frontend/README.md#design-system.
export function SectionHeading({ label, title, sub, text, align = "left", className }: Props) {
  return (
    <div
      className={cn(
        "flex max-w-2xl flex-col gap-4",
        align === "center" && "mx-auto items-center text-center",
        className,
      )}
    >
      {label && <p className="font-mono text-xs tracking-[0.14em] text-faint uppercase">{label}</p>}
      <h2 className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl">
        {title}
        {sub && <span className="block text-muted">{sub}</span>}
      </h2>
      {text && <p className="text-base leading-relaxed text-pretty text-muted sm:text-lg">{text}</p>}
    </div>
  );
}
