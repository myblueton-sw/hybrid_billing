import test from "node:test";
import assert from "node:assert/strict";
import type { Session } from "../service/api";
import { recoverPortfolio } from "./portfolio-session";

const old: Session = {
  user: "sample-admin", workspace: "sample-workspace", role: "administrator",
  login: "admin@example.invalid", csrf: "A".repeat(43), profile: "msp",
};
const fresh = { ...old, csrf: "B".repeat(43) };
const query = "profile=msp&month=2026-02&slice=1&provider=oci%7Credis";
const refused = (code = "csrf_refused", status = 403) => Response.json({ code }, { status });

test("the same administrator must pass the original scoped GET before recovery", async () => {
  const controller = new AbortController();
  const calls: string[] = [];
  const probe: typeof fetch = async (url, init) => {
    calls.push(String(url));
    assert.equal(init?.method ?? "GET", "GET");
    assert.equal(init?.redirect, "error");
    assert.equal(init?.cache, "no-store");
    assert.equal(init?.signal, controller.signal);
    assert.equal(new Headers(init?.headers).get("X-CSRF-Token"), fresh.csrf);
    return Response.json({});
  };
  const result = await recoverPortfolio(refused(), query, controller.signal, old, async () => fresh, false, probe);
  assert.equal(result, fresh);
  assert.deepEqual(calls, ["/api/v1/demo/focus-schedule/query?" + query]);
});

test("actual denials stay denied, missing sessions and repeated CSRF refusals stop locally", async () => {
  let checks = 0;
  const check = async () => { checks++; return fresh; };
  const signal = new AbortController().signal;
  for (const response of [refused("permission_denied"), refused("origin_refused"), new Response("", { status: 403 })]) {
    assert.equal(await recoverPortfolio(response, query, signal, old, check, false), undefined);
  }
  assert.equal(await recoverPortfolio(refused("unauthenticated", 401), query, signal, old, check, false), null);
  assert.equal(await recoverPortfolio(refused(), query, signal, old, check, true), null);
  assert.equal(checks, 0);
});

test("identity, workspace, role, profile, private and obsolete session changes fail closed", async () => {
  let probes = 0;
  const probe = async () => { probes++; return Response.json({}); };
  const signal = new AbortController().signal;
  for (const diff of [{ user: "sample-admin2" }, { workspace: "other" }, { login: "other" },
    { role: "member" }, { profile: "group" }, { loginKind: "private" }, { csrf: old.csrf }, { csrf: "undefined" }] as Partial<Session>[]) {
    assert.equal(await recoverPortfolio(refused(), query, signal, old, async () => ({...fresh, ...diff}), false, probe), null);
  }
  assert.equal(await recoverPortfolio(refused(), query, signal, old, async () => null, false, probe), null);
  assert.equal(await recoverPortfolio(refused(), query, signal, old, async () => { throw Error(); }, false, probe), null);
  assert.equal(probes, 0);
});

test("an unlabelled paired cookie cannot restore a demo without direct access", async () => {
  const signal = new AbortController().signal;
  for (const status of [202, 401, 403, 503]) {
    const probe = async () => new Response(null, { status });
    assert.equal(await recoverPortfolio(refused(), query, signal, old, async () => fresh, false, probe), null);
  }
});

test("discard a session check after navigation", async () => {
  const controller = new AbortController();
  const current = async () => { controller.abort(); return fresh; };
  let probes = 0;
  const probe = async () => { probes++; return Response.json({}); };
  assert.equal(await recoverPortfolio(refused(), query, controller.signal, old, current, false, probe), undefined);
  assert.equal(probes, 0);
});
