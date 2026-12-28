// Field rules shared by the sign-in and invite pages. They mirror the backend (auth service and
// deployspec), so a form never accepts what the API would refuse. Rules: frontend/README.md#auth-pages.

export const reservedUsers = [
  "admin",
  "root",
  "system",
  "mycloud",
  "platform",
  "tenant",
  "dev",
  "qa",
  "prod",
  "test",
];
export const reservedApps = [
  "www",
  "cloud",
  "mycloud",
  "api",
  "auth",
  "admin",
  "grafana",
  "argocd",
  "vault",
  "mail",
  "status",
];
export const passwordMin = 12;
export const passwordMax = 128;

const nameRe = /^[a-z][a-z0-9]{2,19}$/;
const emailRe = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const repoRe = /^https:\/\/github\.com\/[A-Za-z0-9-]+\/[A-Za-z0-9._-]+?(\.git)?\/?$/;
const totpRe = /^\d{6}$/;
const recoveryRe = /^[a-z2-7]{16}$/;

// checkName returns why a username or project name is refused, or null when it's fine.
function checkName(value: string, reserved: string[]): string | null {
  if (!nameRe.test(value)) return "3–20 lowercase letters or digits, starting with a letter.";
  if (reserved.includes(value)) return `"${value}" is reserved.`;
  return null;
}

// checkUsername applies the backend's username rule (it also names your space on the platform).
export function checkUsername(value: string): string | null {
  return checkName(value.trim().toLowerCase(), reservedUsers);
}

// checkProject applies the backend's app-name rule (it becomes part of the app's URL).
export function checkProject(value: string): string | null {
  return checkName(value.trim().toLowerCase(), reservedApps);
}

// checkEmail accepts anything shaped like name@domain.tld; the server has the last word.
export function checkEmail(value: string): string | null {
  return emailRe.test(value.trim()) ? null : "Enter an email address like you@example.com.";
}

// checkPassword applies the backend's length rule.
export function checkPassword(value: string): string | null {
  if (value.length < passwordMin || value.length > passwordMax) {
    return `Use ${passwordMin} to ${passwordMax} characters.`;
  }
  return null;
}

// checkRepo accepts an empty value or a public GitHub repository URL.
export function checkRepo(value: string): string | null {
  if (value.trim() === "") return null;
  return repoRe.test(value.trim()) ? null : "Use a GitHub URL like https://github.com/you/app.";
}

// checkCode accepts a 6-digit authenticator code, or a 16-character recovery code when recovery is on.
export function checkCode(value: string, recovery: boolean): string | null {
  const v = value.replace(/\s/g, "").toLowerCase();
  if (recovery) return recoveryRe.test(v) ? null : "A recovery code has 16 letters and digits.";
  return totpRe.test(v) ? null : "Enter the 6 digits from your authenticator app.";
}

// appUrl shows where a project would be served, the way the platform names hosts.
export function appUrl(project: string, username: string): string {
  return `https://${project || "project"}-${username || "you"}.mohedine.dev`;
}
