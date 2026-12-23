import { Button, GridBackground, Logo } from "@/ui";

// NotFound is the 404 page; nginx serves it as 404.html for unknown paths.
export default function NotFound() {
  return (
    <main className="relative flex min-h-dvh flex-col items-center justify-center gap-6 px-6 text-center">
      <GridBackground />
      <Logo className="relative" />
      <p className="relative font-mono text-sm text-muted">404 · nothing deployed at this path</p>
      <Button href="/" variant="secondary" className="relative">
        Back home
      </Button>
    </main>
  );
}
