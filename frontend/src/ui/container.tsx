import type { ComponentProps } from "react";
import { cn } from "./cn";

// Container centres content at the page width (72rem) with side padding.
export function Container({ className, ...rest }: ComponentProps<"div">) {
  return <div className={cn("mx-auto w-full max-w-6xl px-6", className)} {...rest} />;
}
