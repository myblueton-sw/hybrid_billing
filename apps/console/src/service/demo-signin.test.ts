import assert from "node:assert/strict";
import { test } from "node:test";
import { demoPasswordFor, forgetDemoSignIn, loadDemoSignIn, parseDemoSignIn } from "./demo-signin.ts";

const body = { workspace: "sample-workspace", accounts: [{ login: "admin@example.invalid", password: "p1-xxxxxxxxxxxxxxxxxxxx" }] };
const answer = (status: number, value: unknown) => (async () => new Response(JSON.stringify(value), { status })) as typeof fetch;

test("a demo answer fills the password for its own workspace and login only", async () => {
  forgetDemoSignIn();
  assert.deepEqual(await loadDemoSignIn(answer(200, body)), body);
  assert.equal(demoPasswordFor("sample-workspace", "admin@example.invalid"), "p1-xxxxxxxxxxxxxxxxxxxx");
  assert.equal(demoPasswordFor("other", "admin@example.invalid"), "");
  assert.equal(demoPasswordFor("sample-workspace", "admin2@example.invalid"), "");
});

test("a server without demo sign-in offers nothing", async () => {
  await loadDemoSignIn(answer(200, body));
  assert.equal(await loadDemoSignIn(answer(404, { code: "unsupported_command" })), null);
  assert.equal(demoPasswordFor("sample-workspace", "admin@example.invalid"), "");
  assert.equal(await loadDemoSignIn((async () => { throw new Error("down"); }) as typeof fetch), null);
});

test("malformed demo answers are refused whole", () => {
  assert.equal(parseDemoSignIn(null), null);
  assert.equal(parseDemoSignIn({ workspace: "w", accounts: [] }), null);
  assert.equal(parseDemoSignIn({ workspace: "w", accounts: [{ login: "a" }] }), null);
  assert.equal(parseDemoSignIn({ workspace: "", accounts: body.accounts }), null);
});
