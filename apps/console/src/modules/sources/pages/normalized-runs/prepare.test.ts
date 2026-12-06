import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { ip } from "./prepare-copy";
import { costChoices, documentRevisionProblem, prepareFieldOf, prepareFields, prepareRefusal, receiptOf, reviewHref, reviewIdFor, totalProblem } from "./prepare-model";

const refused = (code: string, fields: string[] = []) => new AdminError("invalid", fields, 0, "", code, "req-1");
test("the billed cost column and a single currency are preselected; other columns stay choosable", () => {
  assert.deepEqual(costChoices({ effective_cost: { USD: "0.2" }, billed_cost: { USD: "0.200000000000000001" } }),
    { fields: ["billed_cost", "effective_cost"], currencies: ["USD"], field: "billed_cost", currency: "USD" });
  assert.deepEqual(costChoices({ billed: { USD: "15.0000", EUR: "1" } }), { fields: ["billed"], currencies: ["EUR", "USD"], field: "billed", currency: "" });
  assert.deepEqual(costChoices({ list_cost: { KRW: "10" }, other: { KRW: "1" } }), { fields: ["list_cost", "other"], currencies: ["KRW"], field: "", currency: "KRW" });
  assert.deepEqual(costChoices({}), { fields: [], currencies: [], field: "", currency: "" });
});

test("review IDs are valid server IDs and differ between attempts", () => {
  const at = new Date("2026-12-06T08:09:10.123Z");
  assert.equal(reviewIdFor(at, () => 0), "review-20261206080910-0000");
  for (let n = 0; n < 50; n++) assert.match(reviewIdFor(new Date()), /^review-\d{14}-[a-z0-9]{4}$/);
  assert.notEqual(reviewIdFor(at, () => 0.1), reviewIdFor(at, () => 0.9));
});

test("totals are exact decimal strings and are never reformatted", () => {
  for (const ok of ["0.2", "0.200000000000000001", "-0.100001", "123456789012345678901234567890.5", "15"]) assert.equal(totalProblem(ok), false, ok);
  for (const bad of ["", "1,234.56", "1 234", "1e3", "0x10", ".5", "01.5", "NaN", "1.", "١٢"]) assert.equal(totalProblem(bad), true, bad);
  for (const ok of ["1", "999999"]) assert.equal(documentRevisionProblem(ok), false);
  for (const bad of ["0", "01", "1000000", "1.0", ""]) assert.equal(documentRevisionProblem(bad), true);
});

test("every input.prepare refusal code maps to a next action in every locale", () => {
  const codes: Record<string, string> = { invalid_request: "entry", evidence_stale: "stale", prerequisite_failed: "limit", permission_denied: "denied", dependency_unavailable: "busy", revision_conflict: "conflict", unsupported_capability: "unsupported" };
  for (const [code, key] of Object.entries(codes)) {
    assert.equal(prepareRefusal(refused(code)), key, code);
    for (const l of ["en", "ko", "ar"] as Locale[]) assert.ok(ip.refusal[key as keyof typeof ip.refusal](l).length > 20, code + l);
  }
  assert.equal(prepareRefusal(refused("rate_limited")), "");
  assert.equal(prepareRefusal(new Error("x")), "");
});

test("an invalid_request naming a form field is placed on that field with its own next action", () => {
  for (const f of prepareFields) {
    assert.equal(prepareFieldOf(refused("invalid_request", [f])), f);
    for (const l of ["en", "ko", "ar"] as Locale[]) assert.ok(ip.fieldRefused[f](l));
  }
  assert.equal(prepareFieldOf(refused("invalid_request", ["run"])), "");
  assert.equal(prepareFieldOf(refused("invalid_request")), "");
  assert.equal(prepareFieldOf(refused("evidence_stale", ["total"])), "");
});

test("only a receipt for the prepared review with a known state and verdict is shown", () => {
  const fields = { review: "review-1", recorded_state: "awaiting_confirmation", recorded_verdict: "match", document_total: "0.200000000000000001", document: "INV-1", run: "focus-oct" };
  assert.deepEqual(receiptOf(fields, "review-1"), { review: "review-1", state: "awaiting_confirmation", verdict: "match", total: "0.200000000000000001", document: "INV-1" });
  assert.equal(receiptOf({ ...fields, recorded_state: "blocked", recorded_verdict: "difference" }, "review-1")?.state, "blocked");
  assert.equal(receiptOf(fields, "review-2"), null);
  assert.equal(receiptOf({ ...fields, recorded_state: "eligible" }, "review-1"), null);
  assert.equal(receiptOf({ ...fields, recorded_verdict: "maybe" }, "review-1"), null);
});

test("the review link opens S06 for the review and keeps the language", () => {
  assert.equal(reviewHref("review-1", "ar"), "#/reconciliation/review-1?lang=ar");
  assert.equal(reviewHref("a:b", ""), "#/reconciliation/a%3Ab");
});

test("entry and stale refusals list short checks, and the hand-off names the second person", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    for (const key of ["entry", "stale"] as const) assert.equal(ip.checks[key](l).length, 3, key + l);
  }
  assert.match(ip.preparedMatch("en"), /Send this review link or review ID to a second person who holds Confirm input data\.$/);
  assert.equal(ip.openReview("en"), "Review link for the confirmer");
});
