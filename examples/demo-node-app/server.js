const http = require("node:http");
const os = require("node:os");
const { Pool } = require("pg");

const port = Number(process.env.PORT || 3000);
const greeting = process.env.GREETING || "Hello from a MyCloud tenant app";
const started = new Date();
const pool = process.env.DATABASE_URL
  ? new Pool({ connectionString: process.env.DATABASE_URL, max: 3, connectionTimeoutMillis: 3000 })
  : null;
let schema = null;

if (pool) {
  pool.on("error", (err) => log("WARN", "idle database connection closed", { code: err.code || err.name }));
}

// log writes one JSON line, like the platform's own services.
function log(level, msg, fields = {}) {
  console.log(JSON.stringify({ time: new Date().toISOString(), level, msg, ...fields }));
}

// escape keeps text safe inside the HTML page.
function escape(text) {
  return String(text).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

// ensureSchema creates the visits table once; a failure is retried on the next visit.
function ensureSchema(db) {
  if (!schema) {
    schema = db
      .query("CREATE TABLE IF NOT EXISTS visits (id bigserial PRIMARY KEY, at timestamptz NOT NULL DEFAULT now())")
      .catch((err) => {
        schema = null;
        throw err;
      });
  }
  return schema;
}

// countVisit stores one visit and returns its number, or explains why there is none.
async function countVisit(db = pool) {
  if (!db) return { text: "No database wired" };
  try {
    await ensureSchema(db);
    const { rows } = await db.query("INSERT INTO visits DEFAULT VALUES RETURNING id");
    return { text: `Visit #${rows[0].id}`, id: Number(rows[0].id) };
  } catch (err) {
    log("ERROR", "database unavailable", { code: err.code || err.name });
    return { text: `Database not reachable (${err.code || err.name})` };
  }
}

// page renders the landing page with what the pod knows about itself.
function page(visit) {
  const rows = [
    ["Visits", visit.text],
    ["Node.js", process.version],
    ["Pod", os.hostname()],
    ["Started", started.toISOString()],
    ["Uptime", `${Math.round(process.uptime())} s`],
  ];
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>MyCloud demo</title>
<style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:4rem auto;padding:0 1rem}td{padding:.25rem 1rem .25rem 0}</style>
</head><body>
<h1>${escape(greeting)}</h1>
<p>Built from Git and running in an isolated tenant namespace on MyCloud.</p>
<table>${rows.map(([k, v]) => `<tr><td>${escape(k)}</td><td><code>${escape(v)}</code></td></tr>`).join("")}</table>
</body></html>`;
}

// handle answers / and /healthz, everything else is 404.
async function handle(req, res) {
  if (req.url === "/healthz") {
    res.writeHead(200, { "content-type": "application/json" });
    return res.end('{"status":"ok"}');
  }
  if (req.url === "/" && req.method === "GET") {
    const visit = await countVisit();
    res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
    return res.end(page(visit));
  }
  res.writeHead(404, { "content-type": "text/plain" });
  res.end("not found\n");
}

const server = http.createServer(handle);

if (require.main === module) {
  server.listen(port, () => log("INFO", "listening", { port, node: process.version, database: Boolean(pool) }));
  process.on("SIGTERM", () => {
    log("INFO", "shutting down");
    server.close(() => (pool ? pool.end() : Promise.resolve()).then(() => process.exit(0)));
  });
}

module.exports = { handle, escape, countVisit };
