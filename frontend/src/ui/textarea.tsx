"use client";

import { useId, type ComponentProps } from "react";
import { cn } from "./cn";

type Props = Omit<ComponentProps<"textarea">, "id"> & { label: string; hint?: string; error?: string };

// Textarea is a labelled multi-line field, styled and wired like Input.
export function Textarea({ label, hint, error, className, ...rest }: Props) {
  const id = useId();
  const note = error ?? hint;
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm font-medium text-fg">
        {label}
      </label>
      <textarea
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={note ? `${id}-note` : undefined}
        className={cn(
          "min-h-24 rounded-lg border bg-surface px-3 py-2 text-sm leading-relaxed text-fg placeholder:text-faint transition-colors",
          "focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30",
          error ? "border-failed/70" : "border-line-strong",
          className,
        )}
        {...rest}
      />
      {note && (
        <p id={`${id}-note`} className={cn("text-xs", error ? "text-failed" : "text-muted")}>
          {note}
        </p>
      )}
    </div>
  );
}
