import { CubeHero } from "./_home/cube-hero";
import { Footer } from "./_home/footer";
import { Nav } from "./_home/nav";
import { CallToAction, Features, HowItWorks, Platform, Spec } from "./_home/sections";
import { StackStrip } from "./_home/stack-strip";

// HomePage is the public first page: the pinned cube hero, then the sections. Animations still to come
// sit in AnimationSlot frames (M8 PR 2 and 3).
export default function HomePage() {
  return (
    <>
      <Nav />
      <main>
        <CubeHero />
        <StackStrip />
        <HowItWorks />
        <Platform />
        <Features />
        <Spec />
        <CallToAction />
      </main>
      <Footer />
    </>
  );
}
