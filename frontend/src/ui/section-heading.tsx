import type { ReactNode } from "react";
import { cn } from "./cn";

type Props = { title: ReactNode; text?: ReactNode; align?: "left" | "center"; className?: string };

// SectionHeading is the title and intro line that open a section.
export function SectionHeading({ title, text, align = "left", className }: Props) {
  return (
    <div
      className={cn(
        "flex max-w-2xl flex-col gap-4",
        align === "center" && "mx-auto items-center text-center",
        className,
      )}
    >
      <h2 className="text-balance text-3xl font-semibold tracking-tight sm:text-4xl">{title}</h2>
      {text && <p className="text-pretty text-base leading-relaxed text-muted sm:text-lg">{text}</p>}
    </div>
  );
}
