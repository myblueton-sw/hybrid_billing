import { test } from "node:test";
import assert from "node:assert/strict";
import { bundleDetailOf, bundleRowOf, downloadPath, itemRowOf, pagingOf, preservationReads } from "./api";
import { pc, rationaleLabelOf } from "./copy";
import {
  blockReasons, bundleActions, canDecide, downloadable, idProblem, lossReasonOf, mutating, nextAfter, previousAfter, rationaleProblem, recordableGapReasons, refusalOf,
  destructive, noticeAfter, sectionOf, storeVerification, twoPerson, untilProblem, untilValue, verificationOf,
} from "./model";
import { AdminError } from "../../service/admin";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Copies, Pair } from "./parts";

const row = { bundle_id: "b1", state: "confirmed", target: "t", customer: "c", period: "2026-10", current: true, retained_until: "2036-10-01T00:00:00Z", confirmed_at: "", verdict: "held", rerun: "operational", protected: true, holds: 0 };
const instance = { custody: "remote", store: "fs", store_kind: "local_fs", lost: false, loss_reason: "", verified_until: "2030-01-01T00:00:00Z", verification: "declared, not enforced" };

test("preservation reads: parses a bundle row and rejects a row without an identifier", () => {
  assert.equal(bundleRowOf(row).bundle_id, "b1");
  assert.throws(() => bundleRowOf({ ...row, bundle_id: "" }), AdminError);
  assert.throws(() => bundleRowOf({ ...row, holds: "1" }), AdminError);
});
test("preservation reads: parses a detail with lists and counts", () => {
  const d = bundleDetailOf({ ...row, counts: { result: 1 }, hold_ids: ["ph-1"], broken: [{ role: "result", artifact: "a", cause: "lost", loss_reason: "corrupted" }], open_gaps: { total: 2, items: ["pg-1"] } });
  assert.equal(d.counts.result, 1);
  assert.equal(d.broken[0].loss_reason, "corrupted");
  assert.deepEqual(d.open_gaps, { total: 2, items: ["pg-1"] });
});
test("preservation reads: reads paging, with no next on the last page", () => {
  assert.deepEqual(pagingOf({ total: 3, after: 0, limit: 25 }), { total: 3, after: 0, limit: 25, next: null });
  assert.equal(nextAfter(pagingOf({ total: 60, after: 25, limit: 25, next: 50 })), 50);
  assert.equal(previousAfter(pagingOf({ total: 60, after: 25, limit: 25, next: 50 })), 0);
  assert.equal(previousAfter(pagingOf({ total: 60, after: 0, limit: 25, next: 25 })), null);
});
test("preservation reads: asks only for the workspace-free paths with after and limit", async () => {
  const asked: string[] = [];
  const reads = preservationReads({ read: async (path: string) => { asked.push(path); return { page: { total: 0, after: 0, limit: 25 }, bundles: [], holds: [], gaps: [], proposals: [], items: [] }; } });
  await reads.bundles(0, 25);
  await reads.items("b 1", 25, 25);
  await reads.holds(0, 25);
  assert.deepEqual(asked, ["/preservation/bundles?after=0&limit=25", "/preservation/bundles/b%201/items?after=25&limit=25", "/preservation/holds?after=0&limit=25"]);
  assert.equal(asked.some((p) => p.includes("workspace")), false);
});
test("preservation reads: refuses a list body without its rows", async () => {
  const reads = preservationReads({ read: async () => ({ page: { total: 0 } }) });
  await assert.rejects(reads.gaps(0, 25), AdminError);
});
test("preservation reads: builds the download path with the role", () => {
  assert.equal(downloadPath("b1", "result", "a/1"), "/api/v1/preservation/bundles/b1/items/a%2F1/download?role=result");
});

test("verification labels: shows a local_fs copy as declared, not enforced", () => {
  assert.equal(verificationOf(instance), "declared");
  assert.equal(verificationOf({ ...instance, verification: "something" }), "declared");
  assert.equal(pc.verification("en", verificationOf(instance)), "Declared, not enforced");
  assert.equal(storeVerification({ kind: "local_fs", verification: "" }, "declared, not enforced"), "declared");
});
test("verification labels: keeps a product copy and an unverified remote copy distinct", () => {
  assert.equal(verificationOf({ ...instance, custody: "product", store_kind: "memory", verification: "product_copy" }), "product_copy");
  assert.equal(verificationOf({ ...instance, verification: "unverified", verified_until: "" }), "unverified");
  assert.equal(storeVerification({ kind: "product", verification: "product_copy" }, "x"), "product_copy");
});
test("verification labels: never names an unlisted loss reason", () => {
  assert.equal(lossReasonOf("corrupted"), "corrupted");
  assert.equal(lossReasonOf("key_" + "unavailable"), "other");
  assert.equal(lossReasonOf(""), "");
  assert.ok(!(recordableGapReasons as readonly string[]).includes("copy_failed"));
});

test("purge blocking reasons: names an evidence hold without the detail", () => {
  assert.deepEqual(blockReasons({ ...row, holds: 2 }, null), ["evidence_hold"]);
});
test("purge blocking reasons: waits for the detail when no hold explains the protection", () => {
  assert.equal(blockReasons(row, null), null);
});
test("purge blocking reasons: names a retention hold and an unknown retention hold", () => {
  assert.deepEqual(blockReasons(row, { retention_holds: "held" }), ["retention_hold"]);
  assert.deepEqual(blockReasons(row, { retention_holds: "unknown" }), ["retention_hold_unknown"]);
});
test("purge blocking reasons: falls back to the retention period only when nothing else protects it", () => {
  assert.deepEqual(blockReasons(row, { retention_holds: "none" }), ["retention_period"]);
  assert.deepEqual(blockReasons({ ...row, holds: 1 }, { retention_holds: "none" }), ["evidence_hold"]);
});
test("purge blocking reasons: lists nothing for an unprotected or purged bundle", () => {
  assert.deepEqual(blockReasons({ ...row, protected: false }, null), []);
  assert.deepEqual(blockReasons({ ...row, state: "purged" }, null), []);
});

test("offered actions: offers purge only when not protected and shortening only for a bundle confirmed in error", () => {
  assert.deepEqual(bundleActions(row), { hold: true, extend: true, purge: false, shorten: false, reproduce: true });
  assert.equal(bundleActions({ ...row, protected: false }).purge, true);
  assert.equal(bundleActions({ ...row, superseded_reason: "confirmed_in_error" }).shorten, true);
  assert.equal(bundleActions({ ...row, holds: 1, superseded_reason: "confirmed_in_error" }).shorten, false);
  assert.deepEqual(bundleActions({ ...row, state: "purged" }), { hold: false, extend: false, purge: false, shorten: false, reproduce: false });
});
test("offered actions: offers a download only for a held item", () => {
  const item = itemRowOf({ role: "result", artifact: "a", state: "registered", instances: [instance] });
  assert.equal(downloadable(item), true);
  assert.equal(downloadable({ ...item, instances: [{ ...instance, lost: true }] }), false);
  assert.equal(downloadable({ ...item, instances: [{ ...instance, verified_until: "" }] }), false);
  assert.equal(downloadable({ ...item, state: "deleted" }), false);
});
test("offered actions: lets only another administrator approve and only the proposer withdraw", () => {
  assert.deepEqual(canDecide({ state: "pending", proposer: "u1" }, "u2"), { approve: true, withdraw: false });
  assert.deepEqual(canDecide({ state: "pending", proposer: "u1" }, "u1"), { approve: false, withdraw: true });
  assert.deepEqual(canDecide({ state: "approved", proposer: "u1" }, "u2"), { approve: false, withdraw: false });
});
test("offered actions: marks the two-person proposals and the read-only reproduction", () => {
  assert.deepEqual([...twoPerson].sort(), ["preservation.delete_artifact", "preservation.propose_release", "preservation.propose_shorten", "preservation.purge"]);
  assert.equal(mutating("preservation.reproduce"), false);
  assert.equal(mutating("preservation.place_hold"), true);
});
test("offered actions: marks permanent removals as destructive so their confirmation is not the primary fill", () => {
  assert.deepEqual([...destructive].sort(), ["fx.policy_withdraw", "fx.snapshot_withdraw", "intake.source_abandon", "normalization.normalization_abandon", "normalization.normalization_discard", "preservation.delete_artifact", "preservation.purge"]);
  assert.equal(destructive.has("preservation.place_hold"), false);
  assert.equal(destructive.has("normalization.normalization_close"), false);
});

test("form checks: requires a rationale within 256 bytes", () => {
  assert.equal(rationaleProblem("  "), "missing");
  assert.equal(rationaleProblem("가".repeat(86)), "long");
  assert.equal(rationaleProblem("ok"), "");
});
test("form checks: accepts identifiers only", () => {
  assert.equal(idProblem("ph:1-a.b_c"), "");
  assert.equal(idProblem("two words"), "invalid");
  assert.equal(idProblem("", false), "");
  assert.equal(idProblem(""), "missing");
});
test("form checks: requires a future time and sends it in UTC", () => {
  const now = new Date("2026-11-30T00:00:00Z");
  assert.equal(untilProblem("", now), "missing");
  assert.equal(untilProblem("2026-11-29T00:00", now), "past");
  assert.equal(untilProblem("2027-01-01T00:00", now), "");
  assert.equal(untilValue("2027-01-01T00:00"), new Date("2027-01-01T00:00").toISOString().replace(".000Z", "Z"));
  assert.equal(untilValue("nonsense"), "");
});
test("form checks: maps refusals to their messages", () => {
  assert.equal(refusalOf("self"), "self");
  assert.equal(refusalOf("approval_stale"), "stale");
  assert.equal(refusalOf("unavailable"), "other");
  for (const code of ["self", "stale", "refused", "stage", "invalid", "denied", "conflict", "busy", "other"]) for (const l of ["en", "ko", "ar"] as const) assert.notEqual(pc.refusal(l, code), "");
});

test("rendered copies: a local_fs copy reads declared, not enforced in every language and no unlisted loss reason is shown", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(createElement(Copies, { l, instances: [instance, { ...instance, lost: true, loss_reason: "key_" + "unavailable" }] }));
    assert.ok(html.includes(pc.verification(l, "declared")), l);
    assert.ok(!html.includes("key_"), l);
    assert.ok(html.includes(pc.loss(l, "other")), l);
  }
});

test("S05 sections: evidence lists bundles, documents lists source originals, validation lists gaps, retention lists stores", () => {
  assert.deepEqual(["evidence", "documents", "validation", "retention", "x"].map(sectionOf), ["bundles", "originals", "gaps", "stores", "bundles"]);
});

test("copy: every visible term exists in English, Korean and Arabic", () => {
  const fns = Object.entries(pc).filter(([, v]) => typeof v === "function") as [string, (l: "en" | "ko" | "ar", ...a: never[]) => string][];
  for (const [name, f] of fns) {
    if (f.length !== 1) continue;
    const words = (["en", "ko", "ar"] as const).map((l) => f(l));
    assert.ok(words.every((w) => typeof w === "string" && w.length > 0), name);
    assert.equal(new Set(words).size, 3, name);
  }
});

test("notice: opening a command panel or a refusal clears an earlier result, and a result replaces it", () => {
  assert.equal(noticeAfter("Done: Record a gap.", { kind: "open" }), "");
  assert.equal(noticeAfter("Done: Record a gap.", { kind: "refused" }), "");
  assert.equal(noticeAfter("", { kind: "done", text: "Done: Close the gap." }), "Done: Close the gap.");
});

test("approval: the rationale field names the approver's own rationale, distinct from the proposer's", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    assert.notEqual(pc.field.proposerRationale(l), pc.field.approvalRationale(l));
    assert.equal(rationaleLabelOf(l, pc.field.approvalRationale(l)), pc.field.approvalRationale(l));
    assert.equal(rationaleLabelOf(l), pc.field.rationale(l));
  }
});

test("pairs: customer and period keep their left-to-right order inside one isolate in Arabic", () => {
  const html = renderToStaticMarkup(createElement("div", { dir: "rtl" }, createElement(Pair, { a: "customer-2", b: "2026-10" })));
  assert.match(html, /^<div dir="rtl"><bdi dir="ltr" class="pv-pair-values"><bdi dir="ltr"[^>]*>customer-2<\/bdi> · <bdi dir="ltr"[^>]*>2026-10<\/bdi><\/bdi><\/div>$/);
});
