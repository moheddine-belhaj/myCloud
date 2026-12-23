import { ArrowLeft } from "lucide-react";
import { Badge } from "./badge";
import { Button } from "./button";
import { Card } from "./card";
import { GridBackground } from "./grid-background";
import { Logo } from "./logo";

// ComingSoon holds the place of a page that a later PR builds, so no link on the site leads to a 404.
export function ComingSoon({ title, when }: { title: string; when: string }) {
  return (
    <main className="relative flex min-h-dvh items-center justify-center px-6">
      <GridBackground />
      <Card className="relative flex w-full max-w-sm flex-col items-center gap-5 text-center">
        <Logo />
        <h1 className="text-xl font-semibold">{title}</h1>
        <Badge>{when}</Badge>
        <Button href="/" variant="secondary" size="sm">
          <ArrowLeft className="size-4" /> Back home
        </Button>
      </Card>
    </main>
  );
}
