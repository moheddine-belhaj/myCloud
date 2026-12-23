import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import { hashes, policy } from "./csp.mjs";

const sha = (s) => `'sha256-${createHash("sha256").update(s).digest("base64")}'`;

describe("csp", () => {
  const page = `<html><head><style>a{}</style><script src="/_next/x.js"></script></head>
<body><script>self.a=1</script><script id="b" type="text/javascript">self.b=2</script><script></script></body></html>`;

  it("hashes inline scripts only, skips src and empty ones", () => {
    expect(hashes([page], /<script(?![^>]*\bsrc=)[^>]*>([\s\S]*?)<\/script>/g)).toEqual(
      [sha("self.a=1"), sha("self.b=2")].sort(),
    );
  });

  it("deduplicates across pages", () => {
    const p = policy([page, page]);
    expect(p.match(/sha256-/g)).toHaveLength(3);
  });

  it("never allows inline scripts by keyword", () => {
    const p = policy([page]);
    const scriptSrc = p.split("; ").find((d) => d.startsWith("script-src "));
    expect(scriptSrc).not.toContain("unsafe-inline");
    expect(scriptSrc).not.toContain("unsafe-eval");
    expect(p).toContain("frame-ancestors 'none'");
  });
});
