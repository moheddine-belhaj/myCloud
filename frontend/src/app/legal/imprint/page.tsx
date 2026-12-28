import type { Metadata } from "next";
import { Contact, LegalPage } from "../../_legal/legal-page";
import { operator } from "../../_legal/operator";

export const metadata: Metadata = { title: "Imprint" };

// ImprintPage is the provider identification German law asks of every website (§ 5 DDG, § 18 MStV).
export default function ImprintPage() {
  return (
    <LegalPage
      title="Imprint"
      current="/legal/imprint"
      intro={
        <>
          MyCloud is a private, non-commercial learning project. It is not a company and sells nothing. This
          page is the provider identification (Impressum) required by German law.
        </>
      }
    >
      <h2>Provider (§ 5 DDG)</h2>
      <Contact />

      <h2>Responsible for the content (§ 18 (2) MStV)</h2>
      <p>{operator.name}, contact as above.</p>

      <h2>About this project</h2>
      <p>
        MyCloud is built and run by one person to learn and show cloud engineering: Kubernetes, GitOps,
        security and monitoring. It runs on two small servers at home. Access is by invite only and free of
        charge. There is no company, no VAT number and no commercial register entry.
      </p>

      <h2>Liability for links</h2>
      <p>
        This site links to other websites (for example GitHub). I have no influence on their content, and the
        respective provider is responsible for it. If I learn that a linked page breaks the law, I remove the
        link.
      </p>

      <h2>Copyright</h2>
      <p>
        The source code of MyCloud is public on{" "}
        <a href="https://github.com/moheddine-belhaj/myCloud">GitHub</a>; the license in the repository
        applies. Texts and graphics on this site are mine unless stated otherwise.
      </p>

      <h2>Consumer dispute resolution</h2>
      <p>
        I am neither willing nor obliged to take part in dispute resolution proceedings before a consumer
        arbitration board (§ 36 VSBG).
      </p>
    </LegalPage>
  );
}
