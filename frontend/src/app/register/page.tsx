import type { Metadata } from "next";
import { AuthShell } from "../_auth/auth-shell";
import { RegisterView } from "../_auth/register-view";

export const metadata: Metadata = { title: "Request an invite" };

// RegisterPage is invite-only sign-up: ask for an invite, or create the account with the code you got.
export default function RegisterPage() {
  return (
    <AuthShell
      label="Invite only"
      title="Run your project on MyCloud."
      sub="Tell me what you're building."
      points={[
        "Every request is read by a person",
        "You get an invite code by email",
        "Then one spec and one call to go live",
      ]}
    >
      <RegisterView />
    </AuthShell>
  );
}
