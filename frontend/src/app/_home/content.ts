export const repoUrl = "https://github.com/moheddine-belhaj/myCloud";

export const navLinks = [
  { href: "#how", label: "How it works" },
  { href: "#platform", label: "Platform" },
  { href: "#features", label: "Features" },
  { href: "#spec", label: "Spec" },
] as const;

// layers are the cube's five slabs, top to bottom: what the platform runs for you.
export const layers = [
  { title: "Web apps", stack: "Node.js and Next.js, from your Git repo" },
  { title: "Backend & APIs", stack: "Go, gRPC, REST" },
  { title: "AI assistant", stack: "Coming: text to spec, failed-deploy explainer" },
  { title: "DevOps & GitOps", stack: "Argo CD, CI/CD, Vault" },
  { title: "Monitoring", stack: "Prometheus, Grafana, Loki" },
] as const;

export const stack = [
  "Kubernetes",
  "Argo CD",
  "Vault",
  "PostgreSQL",
  "Go",
  "gRPC",
  "Traefik",
  "Prometheus",
] as const;

export const steps: ReadonlyArray<{ title: string; text: string }> = [
  {
    title: "Describe",
    text: "A short spec: your repo, a Node.js runtime, a Postgres database and the wire between them.",
  },
  {
    title: "Apply",
    text: "One call. The platform checks it, builds the image from your code and rolls it out.",
  },
  {
    title: "Watch",
    text: "Follow pending, building, starting and running live, until your URL answers.",
  },
];

export const rows: ReadonlyArray<{
  slot: string;
  title: string;
  text: string;
  points: string[];
}> = [
  {
    slot: "isolation",
    title: "Every app gets a walled space of its own",
    text: "Each app runs in its own namespace, fenced in by guardrails it can't change.",
    points: [
      "Network walls between apps",
      "CPU, memory and process limits",
      "Approved images only",
      "Rate limits at the edge",
    ],
  },
  {
    slot: "secrets",
    title: "Secrets go in, and never come back out",
    text: "Values are written straight to a vault. The platform can store them, but never read them back.",
    points: ["Write-only for the platform", "Injected when your app starts", "One path per app, enforced"],
  },
  {
    slot: "live-status",
    title: "See every deploy as it happens",
    text: "Status streams to your browser while the build and rollout run, with the reason when something fails.",
    points: [
      "pending → building → starting → running",
      "Server-sent events, no polling",
      "History of every phase",
    ],
  },
];

// features is the "What you get" list: each line names a capability and how the platform does it.
export const features: ReadonlyArray<{ title: string; text: string }> = [
  { title: "Deploy from Git", text: "Point at a repo and a branch. The image is built inside the cluster." },
  {
    title: "Postgres in one click",
    text: "A database per app, reachable only from the app that's wired to it.",
  },
  {
    title: "Isolated by default",
    text: "Six independent layers keep apps apart, and a test suite checks them.",
  },
  { title: "Secrets in a vault", text: "Never in Git, never in a log, never readable by the platform." },
  { title: "Live status", text: "Phases stream to the browser while your app comes up." },
  {
    title: "Invite-only accounts",
    text: "Sign-up needs an invite; sign-in supports authenticator codes and recovery codes.",
  },
];

export const footerColumns = [
  {
    title: "Product",
    links: [
      { href: "#how", label: "How it works" },
      { href: "#platform", label: "Platform" },
      { href: "#features", label: "Features" },
    ],
  },
  {
    title: "Project",
    links: [
      { href: repoUrl, label: "Source code" },
      { href: `${repoUrl}/blob/main/docs/roadmap.md`, label: "Roadmap" },
    ],
  },
  {
    title: "Account",
    links: [
      { href: "/login", label: "Sign in" },
      { href: "/register", label: "Get an invite" },
    ],
  },
] as const;

export const demoSpec = `{
  "version": 1,
  "name": "hello",
  "services": [
    {
      "id": "web",
      "type": "node",
      "runtime": "24",
      "repo": "https://github.com/you/hello.git",
      "ref": "main"
    },
    { "id": "db", "type": "postgres", "version": "18" }
  ],
  "wires": [{ "from": "web", "to": "db" }]
}`;
