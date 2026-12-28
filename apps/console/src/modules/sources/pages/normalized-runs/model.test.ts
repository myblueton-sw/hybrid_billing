import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../../../service/admin";
import { adoptionsOf, effectiveOf, normalizeReads, rowsPageOf, runDetailOf, runRowOf, sourceRolesOf } from "./api";
import { nc } from "./copy";
import { countsAddUp, normalizeSectionOf, refusalKey, runActions, runStageCodes, sumsByModel, sumsText } from "./model";
import { describeFor } from "./parts";

const row = {
  run: "r1", evicted: false, state: "closed", standing: "candidate", model: "cost", provider: "p", source_version: "v", revision: 1, scope: "s", period: "2026-10", manifest: 1,
  rows: 2, checked: 2, normal: 2, errors: 0, quarantined: 0, format: "conformant", billing: "ready", opener: "u", opened: "2026-11-30T00:00:00Z", changed: "",
};

test("normalization reads parse rows, details, tombstones and refuse malformed bodies", () => {
  assert.equal(runRowOf(row).run, "r1");
  assert.throws(() => runRowOf({ ...row, run: "" }), AdminError);
  assert.throws(() => runRowOf({ ...row, checked: "2" }), AdminError);
  const detail = runDetailOf({ ...row, target: "t", sums: { billed: { USD: "15" } }, format: { result: "conformant", reasons: [] }, billing: { result: "not_ready", reasons: ["records_not_covered"] } });
  assert.deepEqual(detail.billing?.reasons, ["records_not_covered"]);
  const stone = runDetailOf({ run: "gone", evicted: true, tombstone: { state: "closed", format: "conformant", billing: "ready", checked: 2, normal: 2, counted: true, evicted_at: "x" } });
  assert.equal(stone.evicted, true);
  assert.equal(stone.standing, "counted");
  const rows = rowsPageOf({ rows: [{ chunk: 1, position: 0, key: "k", cells: { billed: { state: "value", text: "0" }, note: { state: "not_provided", text: "" } } }] });
  assert.equal(rows.rows[0].cells.billed.text, "0");
  assert.equal(rows.rows[0].cells.note.state, "not_provided");
  assert.throws(() => rowsPageOf({}), AdminError);
  assert.deepEqual(effectiveOf({ run: "r1", standing: "originals_unavailable", usable: false, replacement: { run: "r2", proposer: "a" } }).replacement, { run: "r2", proposer: "a" });
  assert.equal(adoptionsOf({ declared: 2, adopted: null, pending: { revision: 2, proposer: "a" } }).pending?.revision, 2);
  const roles = sourceRolesOf({ roles: [], reading: false, guidance: { storage_cost: { state: "synthetic_placeholder", value: "0" }, query_cost: {}, expected_period: { state: "unknown" } } });
  assert.equal(roles.guidance.query_cost.state, "unknown");
  for (const state of ["synthetic_placeholder", "unknown"]) assert.notEqual(nc.guidanceState("en", state), state);
  assert.throws(() => sourceRolesOf({}), AdminError);
});

test("reads ask the workspace endpoints", async () => {
  const asked: string[] = [];
  const reads = normalizeReads({ read: async (path: string) => { asked.push(path); return { runs: [], page: { total: 0, after: 0, limit: 1 }, revision: "r9", sync: { rows: 50000, mib: 64 } }; } });
  const list = await reads.runs({ provider: "a b", scope: "s", period: "2026-10" }, 0, 25);
  await reads.runs(null, 0, 1);
  assert.deepEqual(asked, ["/normalization/runs?provider=a%20b&scope=s&period=2026-10&after=0&limit=25", "/normalization/runs?after=0&limit=1"]);
  assert.deepEqual(list.sync, { rows: 50000, mib: 64 });
});

test("run actions follow state and standing", () => {
  assert.deepEqual(runActions({ state: "open", standing: "none", evicted: false }), { close: true, abandon: true, discard: false, replace: false });
  assert.deepEqual(runActions({ state: "closed", standing: "candidate", evicted: false }), { close: false, abandon: false, discard: true, replace: true });
  assert.deepEqual(runActions({ state: "closed", standing: "counted", evicted: false }), { close: false, abandon: false, discard: false, replace: false });
  assert.deepEqual(runActions({ state: "closed", standing: "candidate", evicted: true }), { close: false, abandon: false, discard: false, replace: false });
  assert.equal(countsAddUp({ checked: 3, normal: 1, errors: 1, quarantined: 1 }), true);
  assert.equal(countsAddUp({ checked: 3, normal: 1, errors: 1, quarantined: 0 }), false);
  assert.deepEqual(sumsByModel("sale", { sale_amount: { USD: "1" } }), { cost: [], sale: [["sale_amount", "USD", "1"]] });
  assert.deepEqual(sumsByModel("cost", { billed: { USD: "1", EUR: "2" } }).cost, [["billed", "EUR", "2"], ["billed", "USD", "1"]]);
  assert.deepEqual(["rows", "fields", "usage", "history", "x"].map(normalizeSectionOf), ["rows", "fields", "usage", "history", "rows"]);
  assert.equal(sumsText(""), true);
  assert.equal(sumsText("USD=15;EUR=2"), true);
  for (const bad of ["USD", "USD=1;USD=2", "usd=1", "USD=1=2"]) assert.equal(sumsText(bad), false, bad);
});

test("refusals name only what the wire code allows, and the run refusal lists every possible cause with its code", () => {
  const e = (failure: string, fields: string[] = []) => ({ failure, fields });
  assert.equal(refusalKey("normalization.normalized_run_replace_approve", e("self")), "self_replace");
  assert.equal(refusalKey("normalization.mapping_adopt_approve", e("self")), "self_approve");
  assert.equal(refusalKey("normalization.mapping_adopt_approve", e("approval_stale")), "stale_proposal");
  assert.equal(refusalKey("normalization.mapping_declare", e("invalid", ["source_version"])), "declare_blocked");
  assert.equal(refusalKey("normalization.source_role_grant", e("busy")), "roles_stopped");
  assert.equal(refusalKey("normalization.normalization_run", e("stage")), "run_stage");
  assert.equal(refusalKey("normalization.normalization_run", e("busy")), "");
  for (const key of ["self_replace", "self_approve", "stale_proposal", "declare_blocked", "roles_stopped", "run_stage", "close_stage", "grant_stage", "limit"]) {
    for (const l of ["en", "ko", "ar"] as const) assert.notEqual(nc.refusal(l, key), "", key + l);
  }
  const html = renderToStaticMarkup(createElement("div", null, describeFor("en", "normalization.normalization_run")(new AdminError("stage"))));
  for (const code of runStageCodes) assert.match(html, new RegExp(`<bdi dir="ltr"[^>]*>${code}</bdi>`));
  assert.match(html, /record_mismatch/);
  assert.match(html, /run_too_large_for_sync/);
});

test("refusal text loses its duplicate prefix and counts are labelled per value", async () => {
  const { withoutRefusedPrefix } = await import("../../../../shared/preservation/model");
  assert.equal(withoutRefusedPrefix("Refused: the holder already holds a role."), "The holder already holds a role.");
  assert.equal(withoutRefusedPrefix("거부됨: 다시 시도"), "다시 시도");
  assert.equal(withoutRefusedPrefix("You proposed this."), "You proposed this.");
  const { SplitCounts } = await import("./parts");
  const en = renderToStaticMarkup(createElement(SplitCounts, { l: "en", normal: 2, errors: 0, quarantined: 1 }));
  assert.match(en, /<bdi dir="ltr">2<\/bdi> normal.*<bdi dir="ltr">0<\/bdi> in error.*<bdi dir="ltr">1<\/bdi> quarantined/);
  const ar = renderToStaticMarkup(createElement(SplitCounts, { l: "ar", normal: 2, errors: 0, quarantined: 1 }));
  assert.match(ar, /سليم <bdi dir="ltr">2<\/bdi>/);
});

test("sample usage adoptions reject mismatched targets before showing decisions", async () => {
  const reads = (target: string) => normalizeReads({ read: async () => ({ target, declared: 1, pending: { revision: 1, proposer: "a" } }) });
  const sample = reads("focus-1.5-subset");
  assert.equal((await sample.adoptions("p", "focus-1.5-usage")).pending?.revision, 1);
  await assert.rejects(sample.adoptions("p", "synthetic-cloud"), AdminError);
  await assert.rejects(reads("focus-1.2-subset").adoptions("p", "focus-1.5-usage"), AdminError);
});
