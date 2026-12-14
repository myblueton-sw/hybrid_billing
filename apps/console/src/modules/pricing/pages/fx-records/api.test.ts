import { test } from "node:test";
import assert from "node:assert/strict";
import { fxReads } from "./api";
import { conversionReads, chargeListOf, explainedOf, periodOf } from "./conversion-api";
import { rawCandidate, rawFx, rawPosting, rawSnapshot } from "./fixtures";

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

test("converted charges read the candidate list and the bill-run explanation without a workspace parameter", async () => {
  const { paths, api } = reader({
    "/charge-candidates": { schema: 1, count: 2, records: [rawCandidate(), rawCandidate({ id: "cand-2", converted_total: undefined, converted_currency: undefined, fx_snapshot: undefined })] },
    "/bill-runs/2026-11/customers/c%201": { layers: [{ candidate: "cand-1", account: "a", provider: "aws", currency: "USD", has_held_rule: false, traces: [], fx: rawFx() }] },
  });
  const r = conversionReads(api);
  const list = await r.charges();
  assert.equal(list.converted.length, 1);
  assert.equal(list.unconverted, 1);
  assert.deepEqual(list.converted[0], { id: "cand-1", customer: "acme", from: "2026-11-01", to: "2026-12-01", rated: "900.00", ratedCurrency: "USD", billed: "1215045", billedCurrency: "KRW", snapshot: "snap-1" });
  const explained = await r.explained("2026-11", "c 1", "cand-1");
  assert.equal(explained.state, "recorded");
  assert.deepEqual(paths, ["/charge-candidates", "/bill-runs/2026-11/customers/c%201"]);
  assert.ok(paths.every((p) => !p.includes("workspace")));
});

test("a FOCUS v10 candidate that the server converted is listed, not refused (S6.4a D6)", () => {
  const v10 = rawCandidate({ id: "cand-v10", currency: "USD", rating_total: "12.34", converted_total: "16834", converted_currency: "KRW", fx_snapshot: "snap-9" });
  const list = chargeListOf({ records: [v10] });
  assert.deepEqual(list.converted.map((c) => [c.id, c.rated, c.ratedCurrency, c.billed, c.billedCurrency]), [["cand-v10", "12.34", "USD", "16834", "KRW"]]);
  assert.equal(list.unconverted, 0);
});

test("the recorded conversion keeps spread inputs, fee and rounding as separate exact strings", () => {
  const got = explainedOf({ layers: [{ candidate: "cand-1", fx: rawFx() }] }, "cand-1");
  assert.equal(got.state, "recorded");
  if (got.state !== "recorded") return;
  assert.deepEqual([got.fx.sourceCurrency, got.fx.sourceTotal, got.fx.currency, got.fx.total], ["USD", "900.00", "KRW", "1215045"]);
  assert.deepEqual([got.fx.fees, got.fx.amountDifference, got.fx.feeDifference], ["45", "1", "0"]);
  assert.deepEqual([got.fx.rate?.quotedRate, got.fx.rate?.salesRate, got.fx.rate?.fee, got.fx.rate?.dateUsed], ["1350.50", "1364.0050", "0.001", "2026-11-28"]);
  assert.deepEqual(explainedOf({ layers: [{ candidate: "cand-1" }] }, "cand-1"), { state: "not_converted" });
  assert.deepEqual(explainedOf({ layers: [{ candidate: "other", fx: rawFx() }] }, "cand-1"), { state: "not_listed" });
  assert.deepEqual(explainedOf({ layers: "no" }, "cand-1"), { state: "not_listed" });
});

test("malformed converted members are dropped rather than invented", () => {
  const list = chargeListOf({ records: [rawCandidate({ converted_total: 1215045 }), rawCandidate({ converted_total: "12,000" }), rawCandidate({ fx_snapshot: "" }), "x"] });
  assert.deepEqual(list, { converted: [], unconverted: 4 });
  assert.deepEqual(chargeListOf({ records: null }), { converted: [], unconverted: 0 });
  assert.deepEqual(explainedOf({ layers: [{ candidate: "cand-1", fx: rawFx({ total: "" }) }] }, "cand-1"), { state: "not_converted" });
  assert.equal(periodOf("2026-11-30"), "2026-11");
  assert.equal(periodOf("2026-11"), "");
});
