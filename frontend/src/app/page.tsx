import { CubeHero } from "./_home/cube-hero";
import { Footer } from "./_home/footer";
import { Nav } from "./_home/nav";
import { CallToAction, Features, HowItWorks, Platform, Spec } from "./_home/sections";
import { StackDiagram } from "./_home/stack-diagram";
import { StackStrip } from "./_home/stack-strip";

// HomePage is the public first page: the pinned cube hero, the stack diagram, the deploy demo, then the
// sections. Animations still to come sit in AnimationSlot frames.
export default function HomePage() {
  return (
    <>
      <Nav />
      <main>
        <CubeHero />
        <StackStrip />
        <StackDiagram />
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
