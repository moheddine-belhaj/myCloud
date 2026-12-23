import { Container } from "@/ui";
import { stack } from "./content";

// StackStrip is the "Runs on" line under the hero: the open-source parts the platform is built on.
export function StackStrip() {
  return (
    <div className="border-y border-line">
      <Container className="flex flex-wrap items-center justify-center gap-x-10 gap-y-3 py-6">
        <span className="text-sm text-muted">Runs on</span>
        {stack.map((s) => (
          <span key={s} className="text-sm font-medium text-fg">
            {s}
          </span>
        ))}
      </Container>
    </div>
  );
}
