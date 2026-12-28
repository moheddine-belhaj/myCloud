import type { ComponentProps } from "react";
import { cn } from "./cn";

type Props = ComponentProps<"div"> & { glow?: boolean };

// Card is a raised surface with a hairline border; glow adds a soft accent halo.
export function Card({ glow, className, ...rest }: Props) {
  return (
    <div
      className={cn(
        "rounded-card border border-line bg-surface/80 p-6 backdrop-blur",
        glow && "shadow-[0_0_60px_-20px] shadow-accent/40",
        className,
      )}
      {...rest}
    />
  );
}
