const http = require("node:http");
const os = require("node:os");

const port = Number(process.env.PORT || 3000);
const greeting = process.env.GREETING || "Hello from a MyCloud tenant app";
const started = new Date();

// log writes one JSON line, like the platform's own services.
function log(level, msg, fields = {}) {
  console.log(JSON.stringify({ time: new Date().toISOString(), level, msg, ...fields }));
}

// escape keeps text safe inside the HTML page.
function escape(text) {
  return String(text).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

// page renders the landing page with what the pod knows about itself.
function page() {
  const rows = [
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
function handle(req, res) {
  if (req.url === "/healthz") {
    res.writeHead(200, { "content-type": "application/json" });
    return res.end('{"status":"ok"}');
  }
  if (req.url === "/" && (req.method === "GET" || req.method === "HEAD")) {
    res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
    return res.end(page());
  }
  res.writeHead(404, { "content-type": "text/plain" });
  res.end("not found\n");
}

const server = http.createServer(handle);

if (require.main === module) {
  server.listen(port, () => log("INFO", "listening", { port, node: process.version }));
  process.on("SIGTERM", () => {
    log("INFO", "shutting down");
    server.close(() => process.exit(0));
  });
}

module.exports = { handle, escape };
