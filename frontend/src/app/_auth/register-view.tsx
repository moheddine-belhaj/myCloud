"use client";

import { useEffect, useState } from "react";
import { cn } from "@/ui";
import { PreviewNote } from "./auth-shell";
import { CodeForm } from "./code-form";
import { RequestForm } from "./request-form";

const tabs = [
  { id: "request", label: "Request an invite" },
  { id: "code", label: "I have a code" },
] as const;

type Tab = (typeof tabs)[number]["id"];

// RegisterView switches between asking for an invite and using one. A link with ?code=… or #code opens
// the code form directly.
export function RegisterView() {
  const [tab, setTab] = useState<Tab>("request");
  const [code, setCode] = useState("");

  useEffect(() => {
    const found = new URLSearchParams(window.location.search).get("code") ?? "";
    if (!found && window.location.hash !== "#code") return;
    const id = window.setTimeout(() => {
      setCode(found);
      setTab("code");
    }, 0);
    return () => window.clearTimeout(id);
  }, []);

  const pick = (t: Tab) => {
    setTab(t);
    window.history.replaceState(null, "", t === "code" ? "#code" : window.location.pathname);
  };

  return (
    <div className="flex flex-col gap-6">
      <div role="tablist" aria-label="Invite" className="grid grid-cols-2 rounded-lg border border-line p-1">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            id={`tab-${t.id}`}
            aria-selected={tab === t.id}
            aria-controls={`panel-${t.id}`}
            onClick={() => pick(t.id)}
            className={cn(
              "h-9 rounded-md text-sm transition-colors",
              tab === t.id ? "bg-surface-2 text-fg" : "text-muted hover:text-fg",
            )}
          >
            {t.label}
          </button>
        ))}
      </div>
      {tab === "request" && <PreviewNote />}
      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
        {tab === "request" ? <RequestForm /> : <CodeForm key={code} initialCode={code} />}
      </div>
    </div>
  );
}
