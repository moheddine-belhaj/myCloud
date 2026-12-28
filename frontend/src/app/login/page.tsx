import type { Metadata } from "next";
import { AuthShell } from "../_auth/auth-shell";
import { LoginForm } from "../_auth/login-form";

export const metadata: Metadata = { title: "Sign in" };

// LoginPage is sign-in: email and password, then the 2FA step for accounts that use it.
export default function LoginPage() {
  return (
    <AuthShell
      label="Sign in"
      title="Welcome back."
      sub="Your apps are where you left them."
      points={[
        "Sessions in a secure cookie, never in the browser's storage",
        "Authenticator codes and recovery codes",
        "Slowed down after too many wrong tries",
      ]}
    >
      <LoginForm />
    </AuthShell>
  );
}
