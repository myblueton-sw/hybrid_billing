import assert from "node:assert/strict";
import { test } from "node:test";
import { countedSteps, demoActionAvailable, demoLoadCall, demoLoadMaxSteps, demoLoadPath, parseDemoLoad } from "./demo-load.ts";

const running = { state: "running", steps: [{ status: "ok", text: "signed in: workspace sample-workspace as admin, admin2 and admin3" }, { status: "skip", text: "attribution activation: plan p stays proposed" }] };

test("a demo load answer is read whole and counts finished steps", () => {
  const view = parseDemoLoad(running);
  assert.deepEqual(view, running);
  assert.equal(countedSteps(view!), 2);
  assert.deepEqual(parseDemoLoad({ state: "idle", steps: [] }), { state: "idle", steps: [] });
});

test("a full multi-cloud load of 72 steps and a load at the shared limit are read whole", () => {
  assert.equal(demoLoadMaxSteps, 160);
  for (const length of [72, demoLoadMaxSteps]) {
    const steps = Array.from({ length }, (_, i) => ({ status: i === length - 1 ? "done" : "ok", text: `step ${i}` }));
    const view = parseDemoLoad({ state: "done", steps });
    assert.equal(view?.steps.length, length);
    assert.equal(countedSteps(view!), length - 1);
  }
});

test("malformed demo load answers are refused whole", () => {
  for (const bad of [null, "done", { state: "paused", steps: [] }, { state: "done" }, { state: "done", steps: [{ status: "ok" }] }, { state: "done", steps: [{ status: "ok", text: "" }] },
    { state: "done", steps: Array.from({ length: 161 }, () => ({ status: "ok", text: "x" })) }]) {
    assert.equal(parseDemoLoad(bad), null, JSON.stringify(bad));
  }
});

test("the call sends the console header and the session token and maps the answer", async () => {
  const seen: { url: string; init: RequestInit }[] = [];
  const answer = (status: number, value: unknown) => (async (url: string, init: RequestInit) => {
    seen.push({ url, init });
    return new Response(JSON.stringify(value), { status });
  }) as unknown as typeof fetch;
  assert.deepEqual(await demoLoadCall("POST", "token-1", answer(202, running)), { kind: "view", view: running });
  assert.equal(seen[0].url, demoLoadPath);
  assert.equal(seen[0].init.method, "POST");
  assert.deepEqual(seen[0].init.headers, { "X-HB-Client": "console", "X-CSRF-Token": "token-1" });
  assert.deepEqual(await demoLoadCall("GET", "t", answer(404, { code: "unsupported_command" })), { kind: "absent" });
  assert.deepEqual(await demoLoadCall("GET", "t", answer(403, { code: "permission_denied" })), { kind: "failed" });
  assert.deepEqual(await demoLoadCall("GET", "t", answer(200, { state: "odd", steps: [] })), { kind: "failed" });
  assert.deepEqual(await demoLoadCall("GET", "t", (async () => { throw new Error("down"); }) as typeof fetch), { kind: "failed" });
});

test("the header action shows only when the first read answers with a job view", async () => {
  const demo = { workspace: "sample-workspace" };
  const reply = (status: number, value: unknown) => (async () => new Response(JSON.stringify(value), { status })) as typeof fetch;
  const member = await demoLoadCall("GET", "t", reply(403, { code: "permission_denied" }));
  assert.equal(demoActionAvailable(demo, "sample-workspace", member), false);
  for (const [status, value] of [[401, { code: "unauthenticated" }], [404, { code: "unsupported_command" }], [500, { code: "internal_error" }], [200, { state: "odd" }]] as const) {
    assert.equal(demoActionAvailable(demo, "sample-workspace", await demoLoadCall("GET", "t", reply(status, value))), false, String(status));
  }
  assert.equal(demoActionAvailable(demo, "sample-workspace", await demoLoadCall("GET", "t", (async () => { throw new Error("down"); }) as typeof fetch)), false);
  const idle = await demoLoadCall("GET", "t", reply(200, { state: "idle", steps: [] }));
  assert.equal(demoActionAvailable(demo, "sample-workspace", idle), true);
  assert.equal(demoActionAvailable(demo, "other", idle), false);
  assert.equal(demoActionAvailable(null, "sample-workspace", idle), false);
});

test("only complete sample loads expose scoped FOCUS rows", () => {
  const row = { provider: "AWS", month: "2024-09", service: "VPC", category: "Networking", charge: "Usage", currency: "USD",
    billed: "0.0000001", effective: "0", customer: "sample", contract: "contract-1", request: "charge-1",
    accounts: 1, units: 1, negatives: 0, rows: 5488359 };
  const payload = { state: "done", steps: [], period: "2027-01", replay: [row] };
  assert.equal(parseDemoLoad(payload)?.replay?.rows[0].billed, "0.0000001");
  assert.equal(parseDemoLoad({ ...payload, state: "failed" })?.replay, undefined);
  for (const change of [{ currency: "" }, { rows: 1 }, { request: "invalid#link" }, { billed: "NaN" }]) {
    assert.equal(parseDemoLoad({ ...payload, replay: [{ ...row, ...change }] })?.replay, undefined);
  }
});
