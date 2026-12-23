import type { Metadata } from "next";
import { ComingSoon } from "@/ui";

export const metadata: Metadata = { title: "Get an invite" };

// RegisterPage is a placeholder until M8 PR 5 brings registration with an invite.
export default function RegisterPage() {
  return <ComingSoon title="Get an invite" when="arrives in M8 PR 5" />;
}
