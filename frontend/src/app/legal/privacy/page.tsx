import type { Metadata } from "next";
import Link from "next/link";
import { Contact, LegalPage } from "../../_legal/legal-page";

export const metadata: Metadata = { title: "Privacy Policy" };

// PrivacyPage explains what personal data MyCloud processes, why, for how long, and your rights (Art. 13
// GDPR). Facts come from the code: frontend/README.md#legal-pages lists where each one is checked.
export default function PrivacyPage() {
  return (
    <LegalPage
      title="Privacy Policy"
      current="/legal/privacy"
      intro={
        <>
          <strong>Short version:</strong> no ads, no analytics, no tracking. The only script from another site
          is Cloudflare&apos;s human check on the sign-in and sign-up forms. I only store what is needed to
          give you an account and run your apps, mostly on my own servers in Germany. Cloudflare carries the
          traffic. One cookie keeps you signed in.
        </>
      }
    >
      <h2>1. Controller</h2>
      <p>The controller under the GDPR is:</p>
      <Contact />
      <p>
        MyCloud is a private, non-commercial learning project run by one person. There is no data protection
        officer (none is required).
      </p>

      <h2>2. Where the data lives</h2>
      <ul>
        <li>
          <strong>My own servers in Germany.</strong> The website, accounts, databases and your apps run on
          two servers in my home in Heilbronn. No hosting company has access to them.
        </li>
        <li>
          <strong>A rented virtual server at Contabo</strong> (Contabo GmbH, Germany) runs only the vault: it
          stores secrets in encrypted form, meaning the platform&apos;s passwords and keys and the secrets
          your apps use (for example database passwords). It holds no accounts, apps or app data, and is
          reachable only through a private, encrypted network.
        </li>
        <li>
          <strong>Cloudflare</strong> (Cloudflare, Inc., USA) sits in front of the site: DNS, TLS, protection
          against attacks, the human check on forms (Turnstile), and the encrypted tunnel to my servers. All
          requests pass through Cloudflare, which therefore processes your IP address and request data.
          Cloudflare is certified under the EU-U.S. Data Privacy Framework; I also rely on its Data Processing
          Addendum with the EU Standard Contractual Clauses.
        </li>
      </ul>

      <h2>3. Visiting the website</h2>
      <p>
        When you open a page, your browser sends technical data: IP address, time, requested address, and
        browser details (user agent). This is needed to deliver the page and keep the service safe.
      </p>
      <ul>
        <li>
          <strong>Logs:</strong> the services write technical logs that can contain IP addresses, user IDs and
          error messages. They are kept for at most <strong>7 days</strong> and then deleted automatically.
        </li>
        <li>
          <strong>Metrics:</strong> counts such as requests per second and response times, without personal
          data, kept for 7 days.
        </li>
        <li>
          <strong>Legal basis:</strong> Art. 6 (1) (f) GDPR. My legitimate interest is running the site
          securely and finding faults.
        </li>
      </ul>
      <p>
        The website uses no analytics, no ads and no social media plugins. Fonts and code are served from
        MyCloud itself; the one exception is the human check on forms (section 6).
      </p>

      <h2>4. Requesting an invite</h2>
      <p>
        If you request an invite, I receive what you enter: name, email address, preferred username, project
        name, project description, the setup you picked and, if given, your repository link. I use it only to
        decide on your request and to answer you. It is stored in the auth database on my servers at home. I
        get a short notification that a new request exists; it does not contain your name or email address.
      </p>
      <ul>
        <li>Legal basis: Art. 6 (1) (b) GDPR (steps before a contract, at your request).</li>
        <li>
          If I send an invite, the request is deleted once your account exists. If I decline, or the invite is
          never used, it is deleted 6 months after my decision.
        </li>
      </ul>

      <h2>5. Your account</h2>
      <table>
        <thead>
          <tr>
            <th>Data</th>
            <th>Why</th>
            <th>How long</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Email, username, role, creation date</td>
            <td>Your account; signing in; contacting you</td>
            <td>Until the account is deleted</td>
          </tr>
          <tr>
            <td>Password</td>
            <td>Signing in. Stored only as an Argon2id hash, never in plain text</td>
            <td>Until the account is deleted</td>
          </tr>
          <tr>
            <td>Two-step verification: secret (encrypted), recovery codes (hashed)</td>
            <td>Protecting your account</td>
            <td>Until you turn it off or delete the account</td>
          </tr>
          <tr>
            <td>Sessions: token (hashed), browser (user agent), expiry</td>
            <td>Keeping you signed in</td>
            <td>7 days, or until you sign out</td>
          </tr>
          <tr>
            <td>Failed sign-ins per IP address and account</td>
            <td>Stopping password guessing</td>
            <td>15 to 60 minutes</td>
          </tr>
          <tr>
            <td>Invite code you used</td>
            <td>Knowing who invited whom</td>
            <td>Until the account is deleted</td>
          </tr>
        </tbody>
      </table>
      <p>
        Legal basis: Art. 6 (1) (b) GDPR (providing the service you signed up for); for the sign-in protection
        also Art. 6 (1) (f) GDPR (security).
      </p>

      <h2>6. Human check on forms</h2>
      <p>
        Sign-in, account creation and the invite request use <strong>Cloudflare Turnstile</strong>{" "}
        (Cloudflare, Inc., see section 2) to tell people from bots. When one of these pages loads, Turnstile
        reads technical information from your browser and device, such as your IP address and browser details,
        and may ask you to tick a box. The result is a short-lived token that MyCloud checks with Cloudflare
        once, together with your IP address. Turnstile is not used for advertising, and I don&apos;t store the
        token.
      </p>
      <ul>
        <li>
          Legal basis: Art. 6 (1) (f) GDPR. My legitimate interest is protecting accounts against password
          guessing and automated sign-ups. Reading the browser information is strictly necessary for this
          security function of the service you asked for (§ 25 (2) no. 2 TDDDG).
        </li>
        <li>
          More: Cloudflare&apos;s <a href="https://www.cloudflare.com/privacypolicy/">privacy policy</a>.
        </li>
      </ul>

      <h2>7. Your apps</h2>
      <ul>
        <li>
          <strong>What I store:</strong> your app specs and their versions, the status of each deploy, and a
          record of who deployed or deleted which app and when. Images are built from the repository you name;
          for a GitHub repository the code is fetched from GitHub, Inc. (USA).
        </li>
        <li>
          <strong>Data inside your apps</strong> (for example the users of your app in your database) is
          processed by me on your behalf. For that, you are the controller and the{" "}
          <Link href="/legal/dpa">Data Processing Agreement</Link> applies.
        </li>
        <li>
          Legal basis: Art. 6 (1) (b) GDPR. Deleting an app deletes its runtime, database and secrets. The
          deploy record is kept until your account is deleted.
        </li>
      </ul>

      <h2>8. Cookies</h2>
      <p>
        MyCloud sets only cookies that are strictly necessary, so no consent banner is needed (§ 25 (2)
        TDDDG):
      </p>
      <ul>
        <li>
          <strong>Session cookie</strong>: keeps you signed in. Secure, HttpOnly, only for this site, ends
          after 7 days or when you sign out.
        </li>
        <li>
          <strong>Sign-in step cookie</strong>: remembers for a few minutes that your password was right while
          you enter the two-step code.
        </li>
      </ul>

      <h2>9. Alerts</h2>
      <p>
        When something breaks, the monitoring sends me a message through a Telegram bot. These alerts name
        services and numbers (for example &quot;auth is down&quot;), not users or personal data.
      </p>

      <h2>10. Who else sees data</h2>
      <p>
        Only the providers named above, in the role described. I do not sell, rent or share data with anyone
        else, unless the law obliges me to.
      </p>

      <h2>11. Your rights</h2>
      <p>You have the right to:</p>
      <ul>
        <li>access the data I hold about you (Art. 15 GDPR);</li>
        <li>have it corrected (Art. 16) or deleted (Art. 17);</li>
        <li>restrict processing (Art. 18) and get your data in a portable format (Art. 20);</li>
        <li>
          <strong>object</strong> at any time to processing based on Art. 6 (1) (f) GDPR, for reasons arising
          from your situation (Art. 21);
        </li>
        <li>
          complain to a supervisory authority (Art. 77), for example the one responsible for me: Der
          Landesbeauftragte für den Datenschutz und die Informationsfreiheit Baden-Württemberg (
          <a href="https://www.baden-wuerttemberg.datenschutz.de">baden-wuerttemberg.datenschutz.de</a>).
        </li>
      </ul>
      <p>Write to the email address above. I answer within one month.</p>

      <h2>12. Do you have to give data?</h2>
      <p>
        No law obliges you to. Without an email address and password, however, I cannot create an account for
        you. There is no automated decision-making or profiling.
      </p>

      <h2>13. Security</h2>
      <p>
        Traffic is encrypted (TLS). My servers have no open ports to the internet; Cloudflare reaches them
        through an encrypted tunnel. Each app runs isolated in its own space, with network walls around it.
        Passwords are hashed, secrets are kept in a vault, and access to the platform is logged.
      </p>

      <h2>14. Changes</h2>
      <p>When MyCloud changes, this page changes first. The date at the top shows the current version.</p>
    </LegalPage>
  );
}
