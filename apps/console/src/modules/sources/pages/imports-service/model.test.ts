import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { uploadQuery } from "../../../../service/intake";
import { artifactDetailOf, artifactRowOf, intakeReads, refusalsOf, sheetOf, statusOf } from "./api";
import { ic } from "./copy";
import {
  checksOf, entriesOf, entryProblems, fileActions, intakeSectionOf, outcomeCode, refusalFor, safeText, subjectOf, totalsProblem, validSubject,
} from "./model";

const row = {
  id: "upload-1", provider: "p", scope: "s", period: "2026-10", document: "d", revision: 1, role: "original", kind: "locator_keys", state: "sealed", reasons: [],
  scan: "passed", syntax: "passed", bodies: "passed", size: 10, bytes: "ab", rows: 2, unavailable: false, verified: false, uploader: "u1", uploader_kind: "human",
  original: "", method: "", collection: "", registered: "2026-11-30T00:00:00Z", changed: "",
};

test("intake reads: parse rows and refuse malformed ones", () => {
  assert.equal(artifactRowOf(row).id, "upload-1");
  assert.throws(() => artifactRowOf({ ...row, id: "" }), AdminError);
  assert.throws(() => artifactRowOf({ ...row, rows: "2" }), AdminError);
  const detail = artifactDetailOf({ ...row, verification: { verifier: "v", evidence: "e", confirmed: 2, at: "" }, link: { collection: "c", effective: true, countable: false } });
  assert.equal(detail.verification?.verifier, "v");
  assert.equal(detail.link?.countable, false);
  assert.equal(artifactDetailOf(row).verification, null);
  assert.throws(() => statusOf({ provider: "p" }), AdminError);
  assert.equal(statusOf({ would_refuse: "blocked", blocking_off: ["behind"], behind: { total: 1, items: ["d"] } }).behind.items[0], "d");
  assert.deepEqual(refusalsOf({ refusals: [], scanning: false, max_bytes: 5 }), { refusals: [], scanning: false, max_bytes: 5 });
  assert.throws(() => refusalsOf({}), AdminError);
});

test("the verification sheet is refused when it carries values", () => {
  assert.deepEqual(sheetOf({ artifact: "x", original: "o", method: "m", rows: [{ key: "k", locator: "p1" }] }).rows, [{ key: "k", locator: "p1" }]);
  assert.throws(() => sheetOf({ rows: [{ key: "k", locator: "p1", amount: "1" }] }), AdminError);
  assert.throws(() => sheetOf({ rows: [{ key: "k", locator: "p1", currency: "USD" }] }), AdminError);
});

test("reads ask the workspace endpoints with an encoded subject", async () => {
  const asked: string[] = [];
  const reads = intakeReads({ read: async (path: string) => { asked.push(path); return { artifacts: [], page: { total: 0, after: 0, limit: 25 }, revision: "r1" }; } });
  await reads.artifacts({ provider: "a b", scope: "s", period: "2026-10" }, 25, 25);
  await reads.artifacts(null, 0, 25);
  assert.deepEqual(asked, ["/intake/artifacts?provider=a%20b&scope=s&period=2026-10&after=25&limit=25", "/intake/artifacts?after=0&limit=25"]);
});

test("subjects come from the address only when complete and well formed", () => {
  assert.deepEqual(subjectOf(new URLSearchParams("provider=p&scope=s&period=2026-10")), { provider: "p", scope: "s", period: "2026-10" });
  assert.equal(subjectOf(new URLSearchParams("provider=p&scope=s")), null);
  assert.equal(validSubject({ provider: "p", scope: "s", period: "2026-13" }), false);
  assert.equal(validSubject({ provider: "p q", scope: "s", period: "2026-10" }), false);
  assert.deepEqual(["imports", "quarantine", "completeness", "extraction", "x"].map(intakeSectionOf), ["imports", "quarantine", "completeness", "extraction", "imports"]);
});

test("file actions follow role, state and the held mark", () => {
  assert.deepEqual(fileActions({ role: "original", state: "sealed", unavailable: false, verified: false }), { abandon: false, retire: true, reattach: false, verify: false, download: true });
  assert.deepEqual(fileActions({ role: "original", state: "sealed", unavailable: true, verified: false }), { abandon: false, retire: true, reattach: true, verify: false, download: false });
  assert.deepEqual(fileActions({ role: "derived", state: "staging", unavailable: false, verified: false }), { abandon: true, retire: false, reattach: false, verify: true, download: false });
  assert.equal(fileActions({ role: "derived", state: "staging", unavailable: false, verified: true }).verify, false);
  assert.deepEqual(checksOf({ scan: "not_run", syntax: "passed", bodies: "found" }), ["not_run", "passed", "found"]);
});

test("blind entries are composed per key and checked before sending", () => {
  const rows = [{ key: "k1", locator: "p1" }, { key: "k2", locator: "p2" }];
  const entered = { k1: { amount: " 12.50 ", currency: "USD" }, k2: { amount: "7", currency: "usd" } };
  assert.deepEqual(entryProblems(rows, entered), [{ key: "k2", field: "currency" }]);
  assert.deepEqual(entryProblems(rows, {}).length, 4);
  assert.equal(entriesOf(rows, { ...entered, k2: { amount: "7", currency: "USD" } }), "k1=12.50:USD;k2=7:USD");
});

test("stated totals need distinct currency=amount pairs", () => {
  assert.equal(totalsProblem("USD=15.00"), false);
  assert.equal(totalsProblem("USD=15, EUR=2"), false);
  for (const bad of ["", "USD", "USD=1,USD=2", "usd=1", "USD=1,", "USD=1=2", "USD=1.2.3"]) assert.equal(totalsProblem(bad), true, bad);
});

test("a refused upload is matched by its digest, newest first", () => {
  const refusals = [
    { digest: "aa", size: 1, format: "csv", reasons: ["formula_cell"], at: "2026-11-30T00:00:00Z" },
    { digest: "aa", size: 1, format: "csv", reasons: ["scan_not_run"], at: "2026-11-30T01:00:00Z" },
    { digest: "bb", size: 1, format: "csv", reasons: ["x"], at: "2026-11-30T02:00:00Z" },
  ];
  assert.deepEqual(refusalFor(refusals, "aa")?.reasons, ["scan_not_run"]);
  assert.equal(refusalFor(refusals, "cc"), null);
});

test("refusal texts name only causes the wire code allows", () => {
  const e = (failure: string, fields: string[] = []) => ({ failure, fields, code: "" });
  assert.equal(outcomeCode("intake.source_publish", e("self")), "self_publish");
  assert.equal(outcomeCode("intake.extraction_verify", e("self")), "self_verify");
  assert.equal(outcomeCode("intake.source_retire_approve", e("self")), "self_approve");
  assert.equal(outcomeCode("intake.source_publish", e("stage")), "publish_stage");
  assert.equal(outcomeCode("intake.source_publish", e("approval_stale")), "manifest_changed");
  assert.equal(outcomeCode("intake.source_retire_approve", e("approval_stale")), "stale_proposal");
  assert.equal(outcomeCode("intake.extraction_verify", e("stage")), "verify_stage");
  assert.equal(outcomeCode("intake.extraction_verify", e("refused")), "verify_refused");
  assert.equal(outcomeCode("intake.source_upload", e("invalid", ["upload"])), "upload");
  assert.equal(outcomeCode("intake.source_upload", e("busy")), "");
  assert.equal(outcomeCode("intake.source_abandon", e("approval_stale")), "");
  for (const code of ["publish_stage", "manifest_changed", "verify_stage", "verify_refused", "reattach_stage", "upload_stage", "upload_limit", "abandon_stage", "retire_stage",
    "withdraw_stage", "approve_stage", "upload", "self_publish", "self_verify", "self_approve", "stale_proposal", "too_large", "mapping"]) {
    for (const l of ["en", "ko", "ar"] as const) assert.notEqual(ic.outcome(l, code), "", code + l);
  }
  for (const reason of ["fields_not_checked", "scan_not_run", "formula_cell"]) assert.notEqual(ic.reason("en", reason), reason);
});

test("safe text escapes formula prefixes and direction controls like the service", () => {
  assert.equal(safeText("=SUM(A1)"), "'=SUM(A1)");
  assert.equal(safeText("-5"), "'-5");
  assert.equal(safeText("\tx"), "'\tx");
  assert.equal(safeText("a‮b"), "a\\u202Eb");
  assert.equal(safeText("12.50"), "12.50");
});

test("an upload query carries the fields and the call identity", () => {
  const q = new URLSearchParams(uploadQuery({ provider: "p", key_field: "" }, { request: "r", key: "k", expected: "r7", rationale: "why" }));
  assert.equal(q.get("provider"), "p");
  assert.equal(q.has("key_field"), false);
  assert.equal(q.get("expected_revision"), "r7");
  assert.equal(q.get("idempotency_key"), "k");
});
