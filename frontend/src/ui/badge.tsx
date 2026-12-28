import type { ComponentProps } from "react";
import { cn } from "./cn";

// Badge is a small label, in monospace for technical values.
export function Badge({ className, ...rest }: ComponentProps<"span">) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border border-line-strong bg-surface-2 px-2.5 py-0.5 font-mono text-xs text-muted",
        className,
      )}
      {...rest}
    />
  );
}
