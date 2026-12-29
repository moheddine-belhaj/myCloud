// operator holds who runs MyCloud, shown on every legal page. Fill in a real contact email before
// the pages go live: the imprint must name one (§ 5 DDG). See frontend/README.md#legal-pages.
export const operator = {
  name: "Moheddine Bel Haj Alaya",
  city: "Heilbronn",
  country: "Germany",
  email: "contact@REPLACE-ME.example",
  site: "MyCloud (cloud.mohedine.dev)",
  updated: "29 December 2026",
} as const;

// emailMissing reports whether the contact email is still the placeholder.
export function emailMissing(): boolean {
  return operator.email.includes("REPLACE-ME");
}
