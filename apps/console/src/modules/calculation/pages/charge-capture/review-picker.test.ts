import { test } from "node:test";
import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { candidateDetailOf, chargeReads, reviewListBound, reviewListOf } from "./api";
import { c } from "./copy";
import { bindingFacts, pickerState, reviewOption } from "./model";

const row = (review: string, over: Record<string, unknown> = {}) => ({
  review, mode: "counted", recorded_state: "eligible", digest: "a".repeat(64), provider: "sample-provider-01", account: "synthetic-account-a", period: "2027-01", run: "focus-jan",
  document: "provider-invoice-1", document_revision: 1, prepared_by: "admin", compared_at: "2026-12-06T10:00:00Z", decided_by: "admin2", decided_at: "2026-12-06T10:05:00Z", recorded_scope_revision: "1", ...over,
});
const body = (records: unknown[], over: Record<string, unknown> = {}) => ({ schema: 1, read_only: true, state: "eligible", limit: 100, total: records.length, count: records.length, truncated: false, records, ...over });

test("the review list parses rows and keeps the server order", () => {
  const got = reviewListOf(body([row("r2"), row("r1", { decided_by: undefined, decided_at: undefined })]), "eligible");
  assert.deepEqual(got.rows.map((r) => r.review), ["r2", "r1"]);
  assert.deepEqual([got.rows[0].run, got.rows[0].account, got.rows[0].period, got.rows[0].decidedBy, got.rows[0].decidedAt], ["focus-jan", "synthetic-account-a", "2027-01", "admin2", "2026-12-06T10:05:00Z"]);
  assert.equal(got.rows[1].decidedBy, "");
  assert.equal(got.truncated, false);
  assert.deepEqual(reviewListOf(body([]), "eligible").rows, []);
});

test("the review list enforces the declared bound and the truncated flag", () => {
  assert.equal(reviewListBound, 100);
  const cut = reviewListOf(body([row("r3"), row("r2")], { limit: 2, total: 5, truncated: true }), "eligible");
  assert.deepEqual([cut.total, cut.truncated, cut.rows.length], [5, true, 2]);
  const bad = [
    body([row("r1")], { limit: 101 }), body([row("r1")], { limit: 0 }), body([row("r1"), row("r2")], { limit: 1, count: 2, total: 2 }),
    body([row("r1")], { total: 3, truncated: false }), body([row("r1")], { truncated: true }), body([row("r1")], { count: 2, total: 2 }),
    body([row("r1")], { total: 0 }), body([row("r1"), row("r1")]), body([row("r1")], { schema: 2 }), body([row("r1")], { read_only: false }),
    body([row("r1")], { state: "" }), body([row("r1", { recorded_state: "awaiting_confirmation" })]), body([row("r1", { recorded_state: "confirmed" })]),
    body([row("")]), body([row("r1", { compared_at: "" })]), body([row("r1")], { records: null }), body([row("r1")], { truncated: "no" }), body([row("r1")], { total: 1.5 }),
  ];
  for (const b of bad) assert.throws(() => reviewListOf(b, "eligible"), JSON.stringify(b).slice(0, 120));
});

test("the picker reads eligible reviews only and maps its states", async () => {
  const seen: string[] = [];
  await chargeReads({ read: async (p) => { seen.push(p); return body([row("r1")]); } }).reviews("eligible")();
  assert.deepEqual(seen, ["/input-reviews?state=eligible"]);
  const denied = new AdminError("denied", [], 403, "", "permission_denied", "r");
  assert.equal(pickerState("idle", null, 0), "loading");
  assert.equal(pickerState("loading", null, 0), "loading");
  assert.equal(pickerState("error", denied, 0), "denied");
  assert.equal(pickerState("error", new Error("invalid_read"), 0), "failed");
  assert.equal(pickerState("ready", null, 0), "empty");
  assert.equal(pickerState("ready", null, 3), "list");
  const listed = reviewListOf(body([row("r1"), row("r0", { decided_by: undefined, decided_at: undefined })]), "eligible").rows;
  assert.equal(reviewOption(listed[0]), "2027-01 · synthetic-account-a · focus-jan · admin2 · 2026-12-06T10:05:00Z · r1");
  assert.equal(reviewOption(listed[1]), "2027-01 · synthetic-account-a · focus-jan · — · — · r0");
  assert.equal(c.reviewPickHint("en"), "Confirmed reviews, newest first: period · account · run · confirmed by · when (UTC) · review ID.");
  for (const l of ["en", "ko", "ar"] as const) assert.ok(c.reviewReading(l).length > 5 && c.previewBinding(l).length > 5);
  for (const k of [c.reviewPickHint("ko"), c.reviewsTruncated("ko", 100, 140), c.reviewByIdHint("ko", 100)]) assert.ok(k.includes("확정된 입력 데이터 확인"), k);
  assert.ok(c.reviewsEmpty("ar").includes("المطابقة") && c.openReconciliation("ar").includes("المطابقة"));
  for (const l of ["en", "ko", "ar"] as const) {
    assert.ok(c.reviewsEmpty(l).includes("S06"));
    assert.ok(c.reviewByIdHint(l, reviewListBound).includes("100"));
    assert.ok(c.reviewsTruncated(l, 100, 140).includes("140"));
    assert.ok(!c.reviewMissing(l).includes("S06"));
  }
  assert.equal(c.reviewsEmpty("en"), "No confirmed input review yet. Confirm one in Reconciliation (S06).");
});

test("the typed fallback stays available and says why, using the declared bound", () => {
  assert.equal(c.reviewByIdHint("en", reviewListBound), "The list holds at most the newest 100 confirmed reviews and has no further pages, so an older review can only be read by its ID.");
  for (const l of ["en", "ko", "ar"] as const) assert.ok(c.reviewById(l).length > 5 && c.review(l).length > 3);
});

const detail = (provenance: Record<string, unknown>) => ({ record: { id: "cand-1", digest: "b".repeat(64), rating_total: "0.20", converted_total: "", provenance: { normalization_run: "focus-jan", recorded_input: { review: "focus-review" }, ...provenance } } });

test("the candidate detail shows the recorded binding, or says it was not recorded", () => {
  const bound = candidateDetailOf(detail({ recorded_binding: { binding: "focus-bm", binding_version: 1, binding_digest: "c".repeat(64), run: "focus-jan", account: "synthetic-account-a", from: "2027-01-01", to_exclusive: "2027-02-01" } }));
  assert.deepEqual(bound.binding, { binding: "focus-bm", version: 1, digest: "c".repeat(64), run: "focus-jan", account: "synthetic-account-a", from: "2027-01-01", to: "2027-02-01" });
  assert.deepEqual(bindingFacts(bound.binding), { ref: "focus-bm · v1 · focus-jan · synthetic-account-a", period: "2027-01-01 → 2027-02-01" });
  const legacy = candidateDetailOf(detail({}));
  assert.equal(legacy.binding, null);
  assert.equal(bindingFacts(legacy.binding), null);
  assert.equal(c.bindingNone("en"), "Not recorded for this candidate.");
  for (const l of ["en", "ko", "ar"] as const) assert.ok(c.bindingNone(l).length > 5);
  assert.throws(() => candidateDetailOf(detail({ recorded_binding: { binding: "", binding_version: 1, binding_digest: "c" } })));
  assert.throws(() => candidateDetailOf(detail({ recorded_binding: { binding: "x", binding_version: 0, binding_digest: "c" } })));
});

test("the older-review section keeps its own open state and the picker waits for a running read", () => {
  const src = readFileSync(new URL("./Capture.tsx", import.meta.url), "utf8");
  assert.match(src, /const \[older, setOlder\] = useState\(false\)/);
  assert.match(src, /<details className="cc-older" open=\{older\} onToggle=\{\(e\) => setOlder\(e\.currentTarget\.open\)\}>/);
  assert.doesNotMatch(src, /open=\{[^}]*typed/);
  assert.match(src, /if \(busy\) return;\n    setReview\(id\);/);
  const picker = src.slice(src.indexOf("function ReviewPicker("));
  assert.match(picker, /value=\{picked\} aria-busy=\{busy\}/);
  assert.doesNotMatch(picker, /disabled=\{busy\}/);
  assert.match(src, /onClick=\{onOlder\}>\{c\.reviewById\(l\)\}/);
});
