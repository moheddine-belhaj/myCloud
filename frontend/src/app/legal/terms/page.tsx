import type { Metadata } from "next";
import Link from "next/link";
import { Contact, LegalPage } from "../../_legal/legal-page";

export const metadata: Metadata = { title: "Terms" };

// TermsPage sets the rules for using MyCloud: a free, invite-only learning project without guarantees.
export default function TermsPage() {
  return (
    <LegalPage
      title="Terms of Use"
      current="/legal/terms"
      intro={
        <>
          <strong>Short version:</strong> MyCloud is a free learning project run by one person on home
          servers. Use it to try things out, not for anything that must stay online or must not be lost. Keep
          your own copies of your code and data. Don&apos;t use it for anything illegal or harmful.
        </>
      }
    >
      <h2>1. Who and what</h2>
      <p>
        These terms apply between you and <Link href="/legal/imprint">the operator named in the imprint</Link>{" "}
        (&quot;I&quot;) for the use of MyCloud: the website, your account, and the platform that builds and
        runs apps from your Git repository.
      </p>

      <h2>2. A learning project</h2>
      <ul>
        <li>MyCloud is free of charge and non-commercial. I run it to learn and to show my work.</li>
        <li>
          It runs on two small servers in a private home in Germany, with a home internet connection. Power
          cuts, updates, experiments and mistakes happen.
        </li>
        <li>There is no guaranteed availability, no support hours and no service level of any kind.</li>
        <li>
          <strong>There are no backups of your apps or databases.</strong> Data can be lost, for example after
          a hardware failure. Keep your own copies.
        </li>
        <li>Features, limits and the whole service can change or end.</li>
      </ul>

      <h2>3. Account and invite</h2>
      <ul>
        <li>
          Accounts are by invite only. I decide freely whether to send an invite; there is no claim to one.
        </li>
        <li>
          You must be at least 16 years old. Give a real, working email address: it is how I reach you about
          your account.
        </li>
        <li>
          Keep your password secret and turn on two-step verification. You are responsible for what happens
          with your account.
        </li>
        <li>An invite code works once and only for you. Don&apos;t share or sell it.</li>
      </ul>

      <h2>4. What you may not do</h2>
      <p>You may not use MyCloud to:</p>
      <ul>
        <li>
          store, publish or send anything illegal, including content that infringes copyright or other rights;
        </li>
        <li>run malware, phishing pages, spam, or anything that attacks or scans other systems;</li>
        <li>mine cryptocurrency, or use resources far beyond what your app reasonably needs;</li>
        <li>
          try to break out of your app&apos;s isolation, reach other users&apos; apps, or attack the platform;
        </li>
        <li>
          process special categories of personal data (health, religion, biometrics and the like, Art. 9 GDPR)
          or other data whose loss or leak would seriously harm someone;
        </li>
        <li>run anything critical for you or others: this is not a production hosting service.</li>
      </ul>
      <p>Found a security problem? Tell me by email instead of testing it on the live system. Thank you.</p>

      <h2>5. Your apps and content</h2>
      <ul>
        <li>
          Your code and data stay yours. You allow me to store, build and run them only as far as needed to
          provide the service to you.
        </li>
        <li>
          You are responsible for your apps and for what they publish. If your app processes personal data of
          other people, you are the controller, and the{" "}
          <Link href="/legal/dpa">Data Processing Agreement</Link> applies.
        </li>
        <li>
          Limits apply per account and app (for example CPU, memory, storage). I set and may change them.
        </li>
      </ul>

      <h2>6. Stopping and suspending</h2>
      <ul>
        <li>
          You can stop any time: delete your apps, and ask me by email to delete your account. I do it within
          30 days.
        </li>
        <li>
          I can end the service for you with two weeks&apos; notice by email, or end MyCloud as a whole with
          the same notice.
        </li>
        <li>
          I can stop an app or lock an account immediately if it breaks these terms, puts the platform or
          others at risk, or if the law requires it. I will tell you why, unless that is not allowed.
        </li>
        <li>After the end, your apps, databases and account data are deleted.</li>
      </ul>

      <h2>7. Liability</h2>
      <p>
        MyCloud is a free service, given out of courtesy. In line with the rules for gifts and loans under
        German law (§§ 521, 599 BGB), I am only liable for intent and gross negligence. This limit does not
        apply to injury to life, body or health, to claims under the Product Liability Act, or where I
        concealed a defect fraudulently.
      </p>

      <h2>8. Changes to these terms</h2>
      <p>
        I may change these terms, for example when a feature is added. I will email you the changes at least
        two weeks before they apply. If you don&apos;t agree, you can stop using MyCloud and have your account
        deleted.
      </p>

      <h2>9. Law</h2>
      <p>
        German law applies. If you are a consumer living in another EU country, the mandatory consumer
        protection rules of that country still apply to you. If a clause of these terms is invalid, the rest
        stays valid.
      </p>

      <h2>Contact</h2>
      <Contact />
    </LegalPage>
  );
}
