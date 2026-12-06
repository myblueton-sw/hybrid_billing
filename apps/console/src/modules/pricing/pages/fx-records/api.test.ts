import { test } from "node:test";
import assert from "node:assert/strict";
import { fxReads } from "./api";
import { rawPosting, rawSnapshot } from "./fixtures";

function reader(bodies: Record<string, unknown>) {
  const paths: string[] = [];
  return { paths, api: { read: async (path: string) => { paths.push(path); const b = bodies[path.split("?")[0]]; if (!b) throw new Error("unexpected " + path); return b as Record<string, unknown>; } } };
}

test("reads call the session-scoped FX paths without a workspace parameter", async () => {
  const { paths, api } = reader({
    "/fx/status": {}, "/fx/observations": { observations: [], next: "" }, "/fx/fetches": { fetches: [], next: "" }, "/fx/policies": { policies: [], next: "" },
    "/fx/snapshots": { snapshots: [], next: "" }, "/fx/snapshots/s%2F1": rawSnapshot(), "/fx/postings": { postings: [], next: "" },
    "/fx/observations/ecb/daily/USD/KRW/2026-11-30": { revisions: [], attempts: [] }, "/fx/policies/p%201": { id: "p 1", versions: [] },
  });
  const r = fxReads(api);
  await r.status();
  await r.observations("");
  await r.observations("ecb/daily/USD/KRW/2026-11-30");
  await r.fetches("");
  await r.policies("");
  await r.policy("p 1");
  await r.snapshots("");
  await r.snapshot("s/1");
  await r.postings("final-1");
  await r.observation({ source: "ecb", series: "daily", base: "USD", quote: "KRW", date: "2026-11-30" });
  assert.deepEqual(paths, [
    "/fx/status", "/fx/observations", "/fx/observations?after=ecb%2Fdaily%2FUSD%2FKRW%2F2026-11-30", "/fx/fetches", "/fx/policies", "/fx/policies/p%201",
    "/fx/snapshots", "/fx/snapshots/s%2F1", "/fx/postings?after=final-1", "/fx/observations/ecb/daily/USD/KRW/2026-11-30",
  ]);
  assert.ok(paths.every((p) => !p.includes("workspace")));
});

test("amounts and rates stay the server's decimal strings", async () => {
  const { api } = reader({ "/fx/postings": { postings: [rawPosting()], next: "final-1" }, "/fx/snapshots/snap-1": rawSnapshot() });
  const r = fxReads(api);
  const page = await r.postings("");
  assert.equal(page.next, "final-1");
  const p = page.rows[0];
  assert.deepEqual([p.billingTotal, p.accountingTotal, p.accountingOnce, p.accountingDifference], ["1215000", "840.12", "840.13", "-0.01"]);
  assert.deepEqual(p.lines[0], { line: "erp-1", source: "900.00", billing: "1215000", accounting: "840.12" });
  const s = await r.snapshot("snap-1");
  assert.deepEqual([s.entries[0].quotedRate, s.entries[0].salesRate, s.entries[0].spread], ["1350.50", "1364.0050", "0.0100"]);
  assert.deepEqual(s.candidates, [{ id: "cand-1", state: "current" }]);
  assert.equal(s.recheck, null);
});

test("malformed members read as empty, never as invented values", async () => {
  const { api } = reader({ "/fx/status": { state: 3, workspace: { keys: "9" }, currency_quanta: ["KRW:1", 7] }, "/fx/snapshots/x": { entries: "no", recheck: { hold: "recheck_not_running" } } });
  const r = fxReads(api);
  const st = await r.status();
  assert.equal(st.state, "");
  assert.equal(st.counts.keys, 0);
  assert.deepEqual(st.quanta, ["KRW:1"]);
  const s = await r.snapshot("x");
  assert.deepEqual(s.entries, []);
  assert.deepEqual(s.recheck, { job: "", task: "", hold: "recheck_not_running" });
});
