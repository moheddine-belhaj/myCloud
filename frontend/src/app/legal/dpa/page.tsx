import type { Metadata } from "next";
import Link from "next/link";
import { Contact, LegalPage } from "../../_legal/legal-page";

export const metadata: Metadata = { title: "Data Processing Agreement" };

// DpaPage is the Art. 28 GDPR agreement for personal data that users' apps process on MyCloud.
export default function DpaPage() {
  return (
    <LegalPage
      title="Data Processing Agreement"
      current="/legal/dpa"
      intro={
        <>
          <strong>When this applies:</strong> if an app you run on MyCloud processes personal data of other
          people (for example the users of your app), you are the controller and I process that data on your
          behalf. This agreement (Art. 28 GDPR) covers that. It is part of the{" "}
          <Link href="/legal/terms">Terms</Link> and applies as soon as you deploy an app.
        </>
      }
    >
      <h2>1. Parties and roles</h2>
      <ul>
        <li>
          <strong>Controller:</strong> you, the account holder (&quot;you&quot;).
        </li>
        <li>
          <strong>Processor:</strong> the operator of MyCloud (&quot;I&quot;):
        </li>
      </ul>
      <Contact />
      <p>
        Data about you as an account holder is not covered here: for that I am the controller, see the{" "}
        <Link href="/legal/privacy">Privacy Policy</Link>.
      </p>

      <h2>2. Subject, duration, nature and purpose</h2>
      <table>
        <tbody>
          <tr>
            <td>Subject</td>
            <td>
              Hosting and running your apps: building images from your code, running containers, storing your
              databases and secrets, delivering your apps&apos; traffic.
            </td>
          </tr>
          <tr>
            <td>Duration</td>
            <td>As long as you have apps on MyCloud; it ends with the deletion of your account.</td>
          </tr>
          <tr>
            <td>Nature</td>
            <td>Storage, transmission, and the automated processing your own code performs.</td>
          </tr>
          <tr>
            <td>Types of data</td>
            <td>
              Whatever your apps store or receive, for example names, email addresses, IP addresses, content
              your users create.
            </td>
          </tr>
          <tr>
            <td>Data subjects</td>
            <td>The users and visitors of your apps, and anyone whose data your apps process.</td>
          </tr>
        </tbody>
      </table>
      <p>
        <strong>Not allowed:</strong> special categories of personal data (Art. 9 GDPR), data on criminal
        offences (Art. 10), or any data whose loss or leak would seriously harm people. MyCloud is a learning
        project without backups or guaranteed availability (see the Terms) and is not suitable for such data.
      </p>

      <h2>3. Your instructions</h2>
      <p>
        I process the data only on your documented instructions. Your instructions are: these terms, and what
        you tell the platform to do (deploying, changing or deleting an app, its spec and settings). I do not
        look into your apps&apos; data unless you ask me to, or unless it is necessary to fix a fault or stop
        abuse; in that case I look only as far as needed and tell you. If I think an instruction breaks data
        protection law, I tell you.
      </p>

      <h2>4. Confidentiality</h2>
      <p>
        I run MyCloud alone; nobody else has access to the servers or your data. I keep your data
        confidential, also after this agreement ends.
      </p>

      <h2>5. Security measures (Art. 32 GDPR)</h2>
      <ul>
        <li>
          <strong>Access to the platform:</strong> invite-only accounts, passwords hashed with Argon2id,
          two-step verification, rate limits on sign-in, sessions that expire after 7 days.
        </li>
        <li>
          <strong>Isolation:</strong> each app runs in its own Kubernetes namespace with network policies that
          allow only the connections you declare, and restricted pod security (no root, no privileged
          containers).
        </li>
        <li>
          <strong>Secrets:</strong> stored encrypted in HashiCorp Vault, handed to your app at runtime, never
          in Git.
        </li>
        <li>
          <strong>Transport:</strong> TLS from the visitor to Cloudflare; an encrypted tunnel from Cloudflare
          to my servers; no open ports at home.
        </li>
        <li>
          <strong>Operation:</strong> all configuration in Git and applied by Argo CD; changes are reviewed
          and traceable. Audit logs of the cluster API and database connections; monitoring and alerts.
        </li>
        <li>
          <strong>Physical:</strong> the servers stand in a private, locked home. Only I have access.
        </li>
        <li>
          <strong>Limits:</strong> there are no backups of your apps&apos; data. Keep your own.
        </li>
      </ul>
      <p>I may improve these measures. I will not lower the level of protection.</p>

      <h2>6. Sub-processors</h2>
      <p>You agree that I use these sub-processors:</p>
      <table>
        <thead>
          <tr>
            <th>Sub-processor</th>
            <th>What for</th>
            <th>Where</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Cloudflare, Inc.</td>
            <td>DNS, TLS, attack protection, tunnel: all traffic to your apps passes through it</td>
            <td>USA and worldwide; EU-U.S. Data Privacy Framework and Standard Contractual Clauses</td>
          </tr>
          <tr>
            <td>Contabo GmbH</td>
            <td>Virtual server that runs the vault: stores your apps&apos; secrets, encrypted</td>
            <td>Germany</td>
          </tr>
          <tr>
            <td>GitHub, Inc.</td>
            <td>
              Your source code is fetched from the repository you name; the container registry for images
            </td>
            <td>USA; EU-U.S. Data Privacy Framework</td>
          </tr>
        </tbody>
      </table>
      <p>
        I will tell you by email at least 14 days before adding or replacing a sub-processor. You can object
        for a good reason; if we can&apos;t agree, you can end the use of MyCloud.
      </p>

      <h2>7. Helping you</h2>
      <ul>
        <li>
          <strong>Data subject requests:</strong> your apps hold the data, so you answer requests from your
          users. If a request reaches me, I forward it to you without delay. I help you where you can&apos;t
          do it yourself.
        </li>
        <li>
          <strong>Personal data breaches:</strong> I tell you without undue delay, if possible within 48 hours
          after I notice, with what I know about the breach, so you can meet your own duties (Art. 33, 34
          GDPR).
        </li>
        <li>I support you with impact assessments and consultations with authorities where needed.</li>
      </ul>

      <h2>8. Checks</h2>
      <p>
        The platform&apos;s code and configuration are public in the{" "}
        <a href="https://github.com/moheddine-belhaj/myCloud">repository</a>. I answer your questions about
        the measures above and give you the information you need to show compliance. On-site inspections are
        possible after notice, at a reasonable time, at your own cost; please keep in mind it is a private
        home.
      </p>

      <h2>9. End of the agreement</h2>
      <p>
        When you delete an app, its runtime, database and secrets are deleted. When your account ends, I
        delete all your apps&apos; data within 30 days, unless the law requires me to keep it. As there are no
        backups, no copies remain. Export what you need before that.
      </p>

      <h2>10. Liability and law</h2>
      <p>
        Liability follows Art. 82 GDPR and the Terms. German law applies. If this agreement and the Terms
        conflict on data protection, this agreement wins.
      </p>
    </LegalPage>
  );
}
