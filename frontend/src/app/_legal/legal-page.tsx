import Link from "next/link";
import type { ReactNode } from "react";
import { Container } from "@/ui";
import { Footer } from "../_home/footer";
import { Nav } from "../_home/nav";
import { operator } from "./operator";

export const legalLinks = [
  { href: "/legal/imprint", label: "Imprint" },
  { href: "/legal/terms", label: "Terms" },
  { href: "/legal/privacy", label: "Privacy Policy" },
  { href: "/legal/dpa", label: "Data Processing Agreement" },
] as const;

type Props = { title: string; intro: ReactNode; current: string; children: ReactNode };

// LegalPage frames the legal texts: nav, a side list of the four documents, the text in readable
// width, and the footer. The text styles live here, so pages are plain headings, paragraphs and lists.
export function LegalPage({ title, intro, current, children }: Props) {
  return (
    <>
      <Nav />
      <main className="pt-16">
        <Container className="grid gap-12 py-16 lg:grid-cols-[14rem_minmax(0,1fr)] lg:py-24">
          <nav aria-label="Legal documents" className="lg:sticky lg:top-28 lg:self-start">
            <p className="mb-4 font-mono text-xs tracking-[0.14em] text-faint uppercase">Legal</p>
            <ul className="flex flex-wrap gap-x-5 gap-y-2 lg:flex-col">
              {legalLinks.map((l) => (
                <li key={l.href}>
                  <Link
                    href={l.href}
                    aria-current={l.href === current ? "page" : undefined}
                    className="text-sm text-muted transition-colors hover:text-fg aria-[current=page]:text-fg"
                  >
                    {l.label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
          <article
            className={[
              "max-w-3xl text-[15px] leading-7 text-muted",
              "[&_h2]:mt-12 [&_h2]:mb-4 [&_h2]:text-xl [&_h2]:font-semibold [&_h2]:tracking-tight [&_h2]:text-fg",
              "[&_h3]:mt-8 [&_h3]:mb-2 [&_h3]:font-medium [&_h3]:text-fg",
              "[&_p]:mb-4 [&_ul]:mb-4 [&_ul]:list-disc [&_ul]:space-y-1.5 [&_ul]:pl-5 [&_ol]:mb-4 [&_ol]:list-decimal [&_ol]:space-y-1.5 [&_ol]:pl-5",
              "[&_strong]:font-medium [&_strong]:text-fg [&_a]:text-accent-fg [&_a]:underline-offset-4 hover:[&_a]:underline",
              "[&_table]:mb-6 [&_table]:w-full [&_table]:text-sm [&_th]:border-b [&_th]:border-line-strong [&_th]:py-2 [&_th]:pr-4 [&_th]:text-left [&_th]:font-medium [&_th]:text-fg [&_td]:border-b [&_td]:border-line [&_td]:py-2 [&_td]:pr-4 [&_td]:align-top",
            ].join(" ")}
          >
            <p className="!mb-3 font-mono text-xs tracking-[0.14em] text-faint uppercase">
              Last updated {operator.updated}
            </p>
            <h1 className="mb-6 text-4xl font-semibold tracking-tight text-fg">{title}</h1>
            <div className="mb-10 rounded-lg border border-line bg-surface p-5 text-fg">{intro}</div>
            {children}
          </article>
        </Container>
      </main>
      <Footer />
    </>
  );
}

// Contact prints the operator's name, city and email.
export function Contact() {
  return (
    <p>
      {operator.name}
      <br />
      {operator.city}
      <br />
      {operator.country}
      <br />
      Email: <a href={`mailto:${operator.email}`}>{operator.email}</a>
    </p>
  );
}
