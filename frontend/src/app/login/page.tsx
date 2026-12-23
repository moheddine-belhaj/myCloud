import type { Metadata } from "next";
import { ComingSoon } from "@/ui";

export const metadata: Metadata = { title: "Sign in" };

// LoginPage is a placeholder until M8 PR 4 brings the login form.
export default function LoginPage() {
  return <ComingSoon title="Sign in" when="arrives in M8 PR 4" />;
}
