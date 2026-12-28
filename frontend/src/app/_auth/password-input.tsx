"use client";

import { Eye, EyeOff } from "lucide-react";
import { useState, type ComponentProps } from "react";
import { Input } from "@/ui";

type Props = Omit<ComponentProps<typeof Input>, "type">;

// PasswordInput is an Input with a show/hide button, so nobody needs a "repeat password" field.
export function PasswordInput(props: Props) {
  const [shown, setShown] = useState(false);
  return (
    <div className="relative">
      <Input {...props} type={shown ? "text" : "password"} className="pr-11" />
      <button
        type="button"
        onClick={() => setShown(!shown)}
        aria-label={shown ? "Hide password" : "Show password"}
        aria-pressed={shown}
        className="absolute top-[30px] right-1.5 grid size-8 place-items-center rounded-md text-muted transition-colors hover:text-fg"
      >
        {shown ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
      </button>
    </div>
  );
}
