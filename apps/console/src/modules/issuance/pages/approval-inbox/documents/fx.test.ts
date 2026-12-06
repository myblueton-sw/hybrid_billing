import test from "node:test";
import assert from "node:assert/strict";
import { headerOf, lineOf, loadContext } from "./reads";
import type { ReadEnvelope } from "./contract";

const hash = "a".repeat(64), fxHash = "d".repeat(64);
const base = () => ({ candidate: "candidate", candidate_digest: hash, profile: "synthetic_individual_net_v1", currency: "KRW", total: "1215045", customer: "acme", period: "2026-11",
  organization: { WorkspaceID: "workspace", IssuerLegalEntityID: "seller", BuyerLegalEntityID: "buyer", PayerID: "payer", Currency: "KRW", Path: "external_invoice" }, erp: { connection: "erp", product: "product", tax_code: "tax-code", scale: 0 } });
const fx = () => ({ snapshot: "snap-1", snapshot_digest: fxHash, content_digest: fxHash, use: "billing", source_currency: "USD", source_total: "900.00", amounts: "1215000", amount_once: "1214999",
  amount_difference: "1", fees: "45", fee_once: "45", fee_difference: "0", total: "1215045" });
const row = (over: Record<string, unknown> = {}) => JSON.stringify({ line: "charge-1", rule: "rule", kind: "rated", amount: "1215045", source_amount: "900.00", converted_amount: "1215000", fee: "45", ...over });

test("a converted header keeps its fx member exactly and an unconverted one is unchanged", () => {
  const h = headerOf(JSON.stringify({ ...base(), fx: fx() }), "workspace");
  assert.deepEqual({ ...h.fx }, fx());
  assert.equal(headerOf(JSON.stringify(base()), "workspace").fx, undefined);
});

for (const [name, change] of [
  ["same currency", { source_currency: "KRW" }], ["another total", { total: "1215044" }], ["bad digest", { snapshot_digest: "x" }], ["unknown use", { use: "accounting" }],
  ["float amount", { amounts: 1215000 }], ["exponent", { fees: "4.5e1" }], ["negative zero", { amount_difference: "-0" }], ["extra member", { rate: "1350" }],
] as const) {
  test(`a converted header with ${name} is refused`, () => {
    assert.throws(() => headerOf(JSON.stringify({ ...base(), fx: { ...fx(), ...change } }), "workspace"));
  });
}

test("a missing fx member is refused", () => {
  const { fees: _, ...partial } = fx();
  assert.throws(() => headerOf(JSON.stringify({ ...base(), fx: partial }), "workspace"));
});

test("converted lines need their three members and unconverted lines may not carry them", () => {
  assert.equal(lineOf(row(), 0, true).source_amount, "900.00");
  assert.equal(lineOf(row({ amount_difference: undefined }), 0, true).fee, "45");
  assert.throws(() => lineOf(JSON.stringify({ line: "charge-1", rule: "rule", kind: "rated", amount: "1" }), 0, true));
  assert.throws(() => lineOf(row(), 0, false));
  assert.throws(() => lineOf(row({ fee: "x" }), 0, true));
  assert.equal(lineOf(row({ amount_difference: undefined, source_amount: "-1.5" }), 0, true).source_amount, "-1.5");
});

test("a converted context loads its lines with source, converted and fee amounts", async () => {
  const page: ReadEnvelope = { revision: "r3", at: "2026-12-01T00:00:00Z", fields: { mode: "synthetic", request: "request", request_digest: hash, snapshot: "r3", next: "",
    header: JSON.stringify({ ...base(), fx: fx() }), proposal_permission: JSON.stringify({ state: "allowed", code: "" }), row_00: row() } };
  const c = await loadContext(async () => page, { request: "request", digest: hash, workspace: "workspace" });
  assert.equal(c.header.fx?.source_currency, "USD");
  assert.deepEqual([c.lines[0].source_amount, c.lines[0].converted_amount, c.lines[0].fee], ["900.00", "1215000", "45"]);
});

const rate = () => ({ level: "customer", policy: "usd-krw", version: 4, method: "dated", date: "2026-11-30", date_used: "2026-11-28", month: "", quoted_rate: "1350.50", unit: 1,
  sales_rate: "1364.0050", fee: "0.001", quantum: "1", amount_mode: "half_up" });

test("a converted header may carry the applied rate exactly as the server states it", () => {
  const h = headerOf(JSON.stringify({ ...base(), fx: { ...fx(), rate: rate() } }), "workspace");
  assert.equal(h.fx?.rate?.sales_rate, "1364.0050");
  assert.equal(h.fx?.rate?.version, 4);
});

for (const [name, change] of [
  ["float rate", { sales_rate: 1364.005 }], ["text version", { version: "4" }], ["zero unit", { unit: 0 }], ["extra member", { spread: "0.01" }], ["exponent rate", { quoted_rate: "1.35e3" }],
] as const) {
  test(`an applied rate with ${name} is refused`, () => {
    assert.throws(() => headerOf(JSON.stringify({ ...base(), fx: { ...fx(), rate: { ...rate(), ...change } } }), "workspace"));
  });
}
