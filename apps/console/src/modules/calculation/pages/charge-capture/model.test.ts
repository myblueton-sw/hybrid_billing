import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { candidateDetailOf, chargeReads, previewOf } from "./api";
import { c, fxLabel } from "./copy";
import { captureReasons, reasonText } from "./reasons";
import { captureRefusal, captureValues, fxFacts, inboxHref, requestParam, newId, previewHref, previewRefusal, readProblem, reviewFacts } from "./model";

const pinnedCaptureReasons = [
  "alias_not_effective", "billing_period", "binding_fields", "binding_not_in_force", "class_not_eligible", "cost_not_known", "credit_without_usage",
  "flat_without_lines", "formula_not_effective", "formula_unavailable", "formula_with_v10", "fx_correction_unconverted", "fx_correction_unknown",
  "fx_correction_voided", "fx_currency_quanta", "fx_line_held", "fx_not_converted", "fx_snapshot_ambiguous", "fx_unavailable", "fx_with_formula",
  "fx_with_v10", "input_review_mismatch", "input_review_not_eligible", "link_missing", "no_rule", "price_not_effective", "quantity_not_known",
  "quarterly_cycle", "rule_held", "sellable_missing", "several_runs", "source_currency_mixed", "template_revoked", "unapproved_feed_rate",
];
const pinnedPreviewReasons = ["candidate_not_sealable", "charge_evidence_changed", "charge_not_current", "document_shape", "seal_missing"];
const langs = ["en", "ko", "ar"] as const;
const err = (code: string, fields: string[] = []) => new AdminError("invalid", fields, 0, "", code, "req-1");
const digest = "a".repeat(64);

test("every pinned capture reason has its own next action in en, ko and ar", () => {
  assert.equal(pinnedCaptureReasons.length, 34);
  assert.deepEqual(Object.keys(captureReasons).sort(), pinnedCaptureReasons);
  for (const r of pinnedCaptureReasons) {
    const texts = langs.map((l) => reasonText(l, r));
    assert.equal(new Set(texts).size, 3, r);
    assert.ok(texts.every((x) => x.length > 20), r);
  }
  assert.equal(new Set(pinnedCaptureReasons.map((r) => reasonText("en", r))).size, 34);
  assert.equal(reasonText("en", "unknown_reason"), "");
});

test("the mixed-currency capture refusal names the cause and the next step", () => {
  assert.match(reasonText("en", "source_currency_mixed"), /more than one currency/);
  assert.match(reasonText("en", "source_currency_mixed"), /Next: give each source currency its own pricing scope/);
  assert.deepEqual(captureRefusal(err("prerequisite_failed", ["source_currency_mixed"])).reasons, ["source_currency_mixed"]);
});

test("an unusable input review is called not usable, never not confirmed (5c R4)", () => {
  const en = reasonText("en", "input_review_not_eligible");
  assert.match(en, /not usable/);
  assert.doesNotMatch(en, /not confirmed/);
});

test("capture refusals read reasons from fields and fall back to the code", () => {
  assert.deepEqual(captureRefusal(err("prerequisite_failed", ["link_missing", "several_runs"])), { reasons: ["link_missing", "several_runs"], code: "prerequisite_failed" });
  assert.deepEqual(captureRefusal(err("prerequisite_failed")), { reasons: [], code: "prerequisite_failed" });
  assert.deepEqual(captureRefusal(err("invalid_request", ["scope_revision"])), { reasons: [], code: "invalid_request" });
  assert.deepEqual(captureRefusal(err("prerequisite_failed", ["Bad Value"])).reasons, []);
  assert.deepEqual(captureRefusal(new Error("x")), { reasons: [], code: "" });
  for (const code of ["invalid_request", "evidence_stale", "permission_denied", "prerequisite_failed", "revision_conflict", "dependency_unavailable", "unsupported_capability"]) {
    for (const keys of [c.captureCodes, c.requestCodes]) assert.ok(keys.includes(code), code);
    assert.equal(new Set(langs.map((l) => c.captureCode(l, code))).size, 3, code);
    assert.equal(new Set(langs.map((l) => c.requestCode(l, code))).size, 3, code);
  }
});

test("every preview reason has a next action and is read from fields", () => {
  assert.deepEqual([...c.previewReasons].sort(), pinnedPreviewReasons);
  for (const r of pinnedPreviewReasons) assert.equal(new Set(langs.map((l) => c.previewReason(l, r))).size, 3, r);
  assert.equal(previewRefusal(err("evidence_stale", ["charge_evidence_changed"])), "charge_evidence_changed");
  assert.equal(previewRefusal(err("permission_denied")), "");
  assert.equal(readProblem(err("permission_denied")), "denied");
  assert.equal(readProblem(err("unsupported_command")), "missing");
  assert.equal(readProblem(new AdminError("unauthenticated")), "signed_out");
});

test("a review is usable only when recorded and current eligibility agree", () => {
  const f = { review: "r1", digest, recorded_state: "eligible", current_eligibility: "eligible", recorded_scope_revision: "7" };
  assert.deepEqual(reviewFacts(f, "r1"), { digest, scopeRevision: "7", state: "eligible", usable: true });
  assert.equal(reviewFacts({ ...f, current_eligibility: "stale" }, "r1")?.usable, false);
  assert.equal(reviewFacts(f, "r2"), null);
  assert.equal(reviewFacts({ ...f, digest: "x" }, "r1"), null);
  assert.deepEqual(captureValues({ id: "p1", digest }, "b1", "r1", reviewFacts(f, "r1")!), { policy: "p1", policy_digest: digest, binding: "b1", input_review: "r1", input_digest: digest, scope_revision: "7" });
});

test("links lead to the approver's inbox and the preview", () => {
  assert.equal(inboxHref("charge-1", "ko"), "#/approvals?view=pending&approval-q=charge-1&lang=ko");
  assert.equal(previewHref("charge-1", ""), "#/billing-runs?view=charges&request=charge-1");
  assert.match(newId("charge", new Date("2026-12-06T00:00:00Z"), () => 0), /^charge-20261206-0000$/);
  assert.deepEqual(fxFacts({ snapshot: "s1", total: "10.00", rate: { sales_rate: "1364.0050", deep: { x: "y" } }, list: ["a"] }), [["rate.sales_rate", "1364.0050"], ["snapshot", "s1"], ["total", "10.00"]]);
  assert.deepEqual(fxFacts(null), []);
});

test("candidate reads keep exact decimal strings and refuse other numbers", async () => {
  const rec = { id: "cand-1", digest, customer: "cu", legal_entity: "le", from: "2026-12-01", to: "2027-01-01", rating_total: "1234567890123456.0100", currency: "USD", cost_basis: "billed", lines: 2, excluded: 0, has_held_rule: false,
    input_lines: [{ id: "l1", class: "csp_usage", sku: "s", service: "v", cost: "-0.10", quantity: "-1", currency: "USD" }], charges: [{ rule: "pass", kind: "line", line: "l1", amount: "0.10" }],
    exclusions: [], not_sold: [], claimable: [{ row: "usage:l1", rule: "", mode: "usage", start: "2026-12-01", end: "2027-01-01", quantity: "-1", amount: "-0.10", currency: "USD", credit: true, state: "unmapped" }],
    provenance: { normalization_run: "run-1", recorded_input: { review: "rev-1" } } };
  const d = candidateDetailOf({ record: rec });
  assert.equal(d.total, "1234567890123456.0100");
  assert.deepEqual([d.inputs[0].cost, d.claims[0].credit, d.run, d.review], ["-0.10", true, "run-1", "rev-1"]);
  assert.throws(() => candidateDetailOf({ record: { ...rec, rating_total: "1e3" } }));
  assert.throws(() => candidateDetailOf({ record: { ...rec, digest: "x" } }));
  const seen: string[] = [];
  const reads = chargeReads({ read: async (p) => { seen.push(p); return p.endsWith("/preview") ? { state: "preview_not_issued", net: "1.00", tax: "not_computed", lines: [], parties: {}, billing: { binding: "b1", binding_version: 2, claims: [] } } : { records: null }; } });
  assert.deepEqual(await reads.candidates(), []);
  const p = await reads.preview("charge 1")();
  assert.deepEqual([seen[1], p.tax, p.billing?.binding, p.billing?.version], ["/financial-charges/charge%201/preview", "not_computed", "b1", 2]);
  assert.throws(() => previewOf({ state: "issued" }));
});

test("the preview follows the request in the link and refuses malformed IDs", () => {
  assert.equal(requestParam(new URLSearchParams("view=charges&request=charge-20261206-ab12")), "charge-20261206-ab12");
  assert.equal(requestParam(new URLSearchParams("request=bad id")), "");
  assert.equal(requestParam(new URLSearchParams("view=charges")), "");
});

test("every FX header member of the preview has a reviewed label in en, ko and ar", () => {
  const keys = ["snapshot", "snapshot_digest", "content_digest", "use", "source_currency", "source_total", "amounts", "amount_once", "amount_difference", "fees", "fee_once", "fee_difference", "total",
    "rate.quoted_rate", "rate.sales_rate", "rate.date_used", "rate.policy", "rate.version", "rate.amount_mode", "rate.fee"];
  for (const k of keys) assert.equal(new Set(langs.map((l) => fxLabel(l, k))).size, 3, k);
  assert.equal(fxLabel("en", "rate.unit"), "");
});

test("review findings: capture, review and tax wording", () => {
  assert.match(c.captureCode("en", "invalid_request"), /^The binding's columns or the policy's amount profile do not fit this run \(for FOCUS, use pricing_quantity\)\./);
  for (const l of langs) assert.match(c.captureCode(l, "invalid_request"), /pricing_quantity/);
  assert.match(c.reviewsEmpty("en"), /Reconciliation \(S06\)/);
  assert.equal(new Set(langs.map((l) => c.reviewMissing(l))).size, 3);
  assert.equal(c.taxNot("en"), "Not computed — set by the ERP at issuance");
  assert.equal(c.readReview("ko"), "입력 데이터 확인 조회");
  assert.match(c.reasonsLead("ko"), /:$/);
  assert.equal(c.captureAction("en"), "Check and capture");
});

import { detailOf } from "../../../pricing/pages/billing-setup/api";
import { costShortfall, matchingLinks, serviceTotals } from "./model";

test("capture matches approved parties, exact binding version, digest and effective interval", () => {
  const scope = {customer:"a",contract:"c",entity:"e",billing_profile:"p"};
  const base = {state:"approved", scope, version:1, from:"2027-01-01",to:"2027-02-01"};
  const policy = detailOf({record:{...base,id:"rate",kind:"policy",digest:"p",target:{current:"matched"}}});
  const binding = detailOf({record:{...base,id:"binding",kind:"binding",digest:"d",mapping:{...base,...scope,accounts:["a1"]},
    links:[{...base,run:"r",account:"a1",binding_version:1,binding_digest:"d"}]}});
  assert.equal(matchingLinks(policy,binding).length,1);
  for (const changed of [{digest:"wrong"},{version:2},{state:"pending"},{mapping:{...binding.mapping!,customer:"other"}}])
    assert.deepEqual(matchingLinks(policy,{...binding,...changed}),[]);
  assert.deepEqual(matchingLinks({...policy,to:"2027-01-31"},binding),[]);
});

test("service groups reconcile credits exactly and fall back to detail if totals differ", () => {
  const p = previewOf({state:"preview_not_issued",currency:"USD",net:"0.2",lines:[
    {product_name:"Storage",amount:"0.30"},{product_name:"Storage",amount:"-0.1"}]});
  assert.deepEqual(serviceTotals(p),[["Storage","0.2"]]);
  assert.deepEqual(serviceTotals({...p,net:"0.19"}),[]);
});

test("the operator sees the full commitment cost gap only with complete comparable inputs", () => {
  const d = candidateDetailOf({record:{id:"candidate",digest:"b".repeat(64),cost_basis:"billed",lines:3,currency:"USD",rating_total:"93.50",
    input_lines:["60","25","15"].map((cost,i)=>({id:"line"+i,cost,currency:"USD"}))}});
  assert.deepEqual(costShortfall(d),{cost:"100",difference:"-6.5"});
  assert.equal(costShortfall({...d,currency:"EUR"}),null);
  assert.equal(costShortfall({...d,lines:4}),null);
  assert.equal(costShortfall({...d,total:"100"}),null);
});
