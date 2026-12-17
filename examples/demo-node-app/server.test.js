const test = require("node:test");
const assert = require("node:assert");
const http = require("node:http");
const { handle, escape } = require("./server");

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

test("landing page", async () => {
  const { status, body } = await get("/");
  assert.equal(status, 200);
  assert.match(body, /MyCloud/);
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
