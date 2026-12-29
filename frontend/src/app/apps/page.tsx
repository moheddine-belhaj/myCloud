import type { Metadata } from "next";
import { Container } from "@/ui";
import { Footer } from "../_home/footer";
import { Nav } from "../_home/nav";
import { AppsView } from "../_app/apps-home";

export const metadata: Metadata = { title: "Your apps", robots: { index: false } };

// AppsPage is the first page behind sign-in: who you are and, from the next step on, your apps.
export default function AppsPage() {
  return (
    <>
      <Nav />
      <main className="min-h-[70vh] pt-16">
        <Container className="py-16 lg:py-24">
          <AppsView />
        </Container>
      </main>
      <Footer />
    </>
  );
}
