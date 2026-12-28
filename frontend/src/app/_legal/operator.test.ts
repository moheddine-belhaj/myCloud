import { describe, expect, it } from "vitest";
import { legalLinks } from "./legal-page";
import { operator } from "./operator";

describe("legal pages", () => {
  it("name a provider without a street address", () => {
    expect(operator.name).not.toBe("");
    expect(operator).toEqual(expect.objectContaining({ city: "Heilbronn", country: "Germany" }));
    expect(Object.keys(operator)).not.toContain("street");
  });

  it("list the four documents", () => {
    expect(legalLinks.map((l) => l.href)).toEqual([
      "/legal/imprint",
      "/legal/terms",
      "/legal/privacy",
      "/legal/dpa",
    ]);
  });
});
