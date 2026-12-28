// stacks are the setups offered on the invite request, matching what the platform runs today (Node.js 22 or
// 24, PostgreSQL 17 or 18), plus "something else" to ask for more.
export const stacks = [
  {
    id: "node",
    title: "Web app or API",
    stack: "Node.js 24",
    text: "Express, Fastify or plain Node, built from your repo.",
  },
  {
    id: "node-pg",
    title: "App with a database",
    stack: "Node.js 24 + PostgreSQL 18",
    text: "The database is wired to your app and reachable only from it.",
  },
  {
    id: "next",
    title: "Next.js site",
    stack: "Next.js on Node.js 24",
    text: "A website or dashboard, server-rendered or static.",
  },
  {
    id: "other",
    title: "Something else",
    stack: "Tell me in the description",
    text: "Go, Python, Redis… not offered yet, but it helps to know.",
  },
] as const;

export type StackId = (typeof stacks)[number]["id"];

const hints: ReadonlyArray<[StackId, RegExp]> = [
  ["next", /\b(next(\.?js)?|react|website|landing|blog|portfolio|dashboard)\b/i],
  ["node-pg", /\b(database|postgres(ql)?|sql|users?|accounts?|login|store|save|crud|orders?)\b/i],
  ["other", /\b(go(lang)?|python|django|flask|rust|java|php|redis|mongo(db)?)\b/i],
  ["node", /\b(api|bot|node(\.?js)?|express|fastify|webhook|backend)\b/i],
];

// suggestStack picks the setup that fits a project description best, or null when nothing matches.
export function suggestStack(description: string): StackId | null {
  return hints.find(([, re]) => re.test(description))?.[0] ?? null;
}
