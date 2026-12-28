import { Container, Logo } from "@/ui";
import { footerColumns } from "./content";

// Footer closes every public page: logo and tagline, link columns, copyright line.
export function Footer() {
  return (
    <footer className="border-t border-line">
      <Container className="grid gap-12 py-16 sm:grid-cols-2 md:grid-cols-[2fr_1fr_1fr_1fr_1fr]">
        <div className="flex flex-col gap-4">
          <Logo />
          <p className="max-w-xs text-sm text-muted">Deploy from Git to a cloud you run yourself.</p>
        </div>
        {footerColumns.map((c) => (
          <div key={c.title} className="flex flex-col gap-1">
            <h3 className="pb-2 text-sm font-medium">{c.title}</h3>
            {c.links.map((l) => (
              <a
                key={l.label}
                href={l.href}
                className="py-1 text-sm text-muted transition-colors hover:text-fg"
              >
                {l.label}
              </a>
            ))}
          </div>
        ))}
      </Container>
      <div className="border-t border-line">
        <Container className="flex flex-wrap justify-between gap-2 py-6 font-mono text-xs text-faint">
          <span>© 2026 MyCloud</span>
          <span>Built on k3s, two nodes and a lot of YAML</span>
        </Container>
      </div>
    </footer>
  );
}
