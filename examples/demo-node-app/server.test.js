const test = require("node:test");
const assert = require("node:assert");
const http = require("node:http");
const { Pool } = require("pg");
const { handle, escape, countVisit } = require("./server");

// get starts the handler on a free port and returns status and body of one request.
function get(path) {
  return new Promise((resolve, reject) => {
    const server = http.createServer(handle).listen(0, () => {
      http.get({ port: server.address().port, path }, (res) => {
        let body = "";
        res.on("data", (c) => (body += c));
        res.on("end", () => server.close(() => resolve({ status: res.statusCode, body })));
      }).on("error", reject);
    });
  });
}

test("landing page without a database", async () => {
  const { status, body } = await get("/");
  assert.equal(status, 200);
  assert.match(body, /MyCloud/);
  assert.match(body, /No database wired/);
});

test("health check", async () => {
  const { status, body } = await get("/healthz");
  assert.equal(status, 200);
  assert.deepEqual(JSON.parse(body), { status: "ok" });
});

test("unknown path", async () => {
  assert.equal((await get("/nope")).status, 404);
});

test("escape", () => {
  assert.equal(escape(`<b>"x"</b>`), "&#60;b&#62;&#34;x&#34;&#60;/b&#62;");
});

test("unreachable database is reported, not thrown", async () => {
  const db = new Pool({ connectionString: "postgres://app:x@127.0.0.1:1/app", connectionTimeoutMillis: 500 });
  const visit = await countVisit(db);
  assert.match(visit.text, /Database not reachable/);
  await db.end();
});

test("visits are counted in Postgres", { skip: !process.env.TEST_DATABASE_URL && "set TEST_DATABASE_URL" }, async () => {
  const db = new Pool({ connectionString: process.env.TEST_DATABASE_URL });
  const first = await countVisit(db);
  const second = await countVisit(db);
  assert.equal(second.id, first.id + 1);
  await db.end();
});
