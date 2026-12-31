import assert from "node:assert/strict";
import test from "node:test";
import { reportOf, reportPath, providerNone } from "./api";
import { billRunHref, amountInput, chargeKey, drillHref, fxLines, fxRecordsHref, totalsLines, legacyOf, marginShown, monthLines, scopeOf, shiftMonth, tabOf } from "./model";
import { body } from "./fixtures";
import { copyKeys, modeKeys, reportCopy } from "./copy";

test("the visible tab follows view and every legacy key lands on By month with its pointer", () => {
  assert.equal(tabOf("customer"), "customer");
  assert.equal(tabOf("provider"), "provider");
  for (const key of ["", "summary", "comparison", "rows", "views", "exports", "payment-terms", "recognition", "junk"]) assert.equal(tabOf(key), "month", key);
  assert.equal(legacyOf("payment-terms"), "terms");
  assert.equal(legacyOf("recognition"), "recognition");
  for (const key of ["comparison", "views", "exports"]) assert.equal(legacyOf(key), "later");
  for (const key of ["summary", "rows", "month", "customer"]) assert.equal(legacyOf(key), "");
});

test("the scope defaults to six months ending at the newest bill run and never exceeds twelve", () => {
  assert.deepEqual(scopeOf(new URLSearchParams(), "2026-03").query, { from: "2025-10", to: "2026-03", by: "month", customer: "", provider: "", after: "" });
  const long = scopeOf(new URLSearchParams("from=2024-01&to=2026-12&view=provider&provider=~none&customer=bad id"), "2026-12");
  assert.deepEqual(long.query, { from: "2026-01", to: "2026-12", by: "provider", customer: "", provider: providerNone, after: "" });
  assert.equal(long.shortened, true);
  assert.equal(scopeOf(new URLSearchParams("from=2027-01&to=2026-12"), "2026-12").query.from, "2026-07");
  assert.equal(shiftMonth("2026-01", -1), "2025-12");
  assert.equal(reportPath({ from: "2026-01", to: "2026-02", by: "customer", customer: "c1", provider: "~none", after: "" }), "/reports/margin?from=2026-01&to=2026-02&by=customer&customer=c1&provider=%7Enone");
});

test("the response parses without arithmetic: amounts stay the exact server text", () => {
  const report = reportOf(body());
  assert.equal(report.rows[0].figures.margin[0].cost, "12.005");
  assert.equal(report.rows[0].figures.fx[0].spread, "120");
  assert.equal(report.months[0].customers, 0);
  assert.equal(report.months[1].waivedLive, null);
  assert.deepEqual(report.months[3].waivedLive, [{ currency: "USD", amount: "4.5" }]);
  const input = amountInput("12.005", "USD", "final", "cost", "billed");
  assert.deepEqual(input, { meaning: "provider-final", costBasis: "billed", currency: "USD", value: { kind: "decimal", display: "12.00", rounded: true }, exactPermitted: true, exact: "12.005" });
  assert.equal(amountInput("0", "KRW", "provisional", "sale").value.kind, "verified-zero");
  assert.equal(amountInput("5", "USD", "provisional", "sale").meaning, undefined, "provisional never reads as planned");
  assert.equal(amountInput("5", "USD", "final", "cost", "mystery").costBasis, undefined);
  assert.throws(() => reportOf({ ...body(), rows: [{ cursor: "x", basis: "final", month: "2026-10", figures: { candidates: 1, margin: [{ currency: "USD", charge: "1e3" }] } }] }));
  assert.throws(() => reportOf({ ...body(), months: [{ period: "2026-10", state: "zero" }] }));
});

test("sub-rows group per block and the charge label follows kind, not the mode", () => {
  const report = reportOf(body());
  const lines = fxLines(report.rows[0].figures);
  assert.deepEqual(lines.map((x) => x.kind), ["pair", "unconverted"]);
  assert.deepEqual(fxLines(report.rows[1].figures).map((x) => x.kind), ["pair", "billed-absent"]);
  assert.equal(chargeKey("sale"), "colChargeSale");
  assert.equal(chargeKey("chargeback"), "colChargeBack");
  assert.equal(chargeKey("unknown"), "colChargeSale");
  assert.equal(marginShown([report.totals.final]), true);
  assert.equal(marginShown([{ candidates: 1, margin: [{ ...report.rows[0].figures.margin[1] }], billed: [], fx: [] }]), false);
  assert.deepEqual(monthLines(report).map((m) => [m.month.period, !!m.final, !!m.provisional]), [["2026-09", false, false], ["2026-10", true, false], ["2026-11", false, false], ["2026-12", false, true]]);
});

test("the totals strip gives one line per currency and the FX link opens B05 converted charges", () => {
  const report = reportOf(body());
  assert.deepEqual(totalsLines(report.rows[0].figures).map((x) => [x.currency, x.margin?.kind ?? "", x.billed?.currency ?? ""]), [["USD", "sale", "USD"], ["USD", "chargeback", ""], ["KRW", "", "KRW"]]);
  assert.equal(fxRecordsHref(new URLSearchParams("lang=ar&view=month")), "#/exchange-rates?lang=ar&view=records&fx=charges");
});

test("the drill opens the other dimensions with the selected row as the filter", () => {
  const report = reportOf(body());
  const params = new URLSearchParams("lang=ko&view=month&row=final:2026-10");
  assert.equal(drillHref(params, report.rows[0], "month", "customer"), "#/reports?lang=ko&view=customer&from=2026-10&to=2026-10");
  assert.equal(drillHref(params, { ...report.rows[0], key: "", recorded: false }, "provider", "month"), "#/reports?lang=ko&view=month&provider=%7Enone");
});

test("every mode override names an existing key and only party nouns or run nouns change", () => {
  for (const mode of ["single_enterprise", "group"] as const) {
    for (const key of modeKeys(mode)) {
      assert.ok(copyKeys.includes(key), key);
      assert.doesNotMatch(key, /^(col(Margin|Percent|Charge|ChargeSale|ChargeBack|Cost|Billed|Spread|Fee|Quoted|Rounding))$/, key);
    }
  }
  const msp = reportCopy("msp"), enterprise = reportCopy("single_enterprise");
  assert.equal(enterprise.t("en", "colChargeSale"), msp.t("en", "colChargeSale"));
  assert.equal(enterprise.t("en", "tabCustomer"), "By department");
  assert.equal(reportCopy("group").t("ko", "tabCustomer"), "계열사별");
  for (const key of copyKeys) for (const l of ["en", "ko", "ar"] as const) assert.ok(msp.t(l, key).length > 0, `${l} ${key}`);
});

test("monthly billing retains only the report customer and navigation context", () => {
  const params = new URLSearchParams("lang=ko&customer=demo-fintech&provider=azure&view=month&after=x");
  assert.equal(billRunHref("2027-01", params), "#/billing-runs/2027-01?lang=ko&customer=demo-fintech");
  params.set("customer", "invalid id");
  assert.equal(billRunHref("2027-01", params), "#/billing-runs/2027-01?lang=ko");
});
