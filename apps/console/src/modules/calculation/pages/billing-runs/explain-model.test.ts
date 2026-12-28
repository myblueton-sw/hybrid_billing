import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Malformed } from "./runs-api";
import { explainPath, explanationOf, loadExplanation } from "./explain-api";
import { chargeDifference, groupDigits, paramOf, recordedMoney, stepValue, unitCostOf, appendLines, chargeHref, chargeOf, hintHref, numberText, percentOf, rateOf, sourceHref, unitCost } from "./explain-model";

const source = JSON.parse(readFileSync(new URL("./explain-fixture.json", import.meta.url), "utf8")) as Record<string, unknown>;
const body = () => structuredClone(source) as Record<string, any>;
const contract = "demo-contract-retail";

test("the explanation parses with layers, lines, groups, fees, accounts and bounds", () => {
  const x = explanationOf(body(), "2027-01", contract);
  assert.equal(x.withheld, false);
  assert.equal(x.top.contract, contract);
  assert.equal(x.layers[0].traces[0].steps.map((s) => s.name).join(","), "costs_above_zero,costs_below_zero,base,base_amount,passed,passed_amount,total");
  assert.equal(x.lines!.items.length, 3);
  assert.equal(x.lines!.totals.count, 117);
  assert.equal(x.lines!.next, "EYiB3GC9zUwAAABk");
  assert.deepEqual(x.excluded.map((g) => [g.reason, g.count]), [["credit", 1]]);
  assert.equal(x.unattached[0].amount, "50");
  assert.deepEqual(x.notCharged.map((n) => n.action), [{ command: "charge_binding.propose", target: "" }, null]);
  assert.equal(x.bounds.truncated, false);
  assert.equal(x.evidence[0].input.find(([k]) => k === "confirmed_by")?.[1], "sample-admin-2");
});

test("withheld drops line detail and keeps top, layers and accounts", () => {
  const b = body();
  for (const k of ["lines", "excluded", "unattached_charges", "evidence"]) delete b[k];
  b.withheld = "permission";
  const x = explanationOf(b, "2027-01", contract);
  assert.equal(x.withheld, true);
  assert.equal(x.lines, null);
  assert.equal(x.layers.length, 1);
  assert.equal(x.notCharged.length, 2);
  const half = body();
  half.withheld = "permission";
  assert.throws(() => explanationOf(half, "2027-01", contract), Malformed);
  const missing = body();
  delete missing.evidence;
  assert.throws(() => explanationOf(missing, "2027-01", contract), Malformed);
});

test("malformed bodies are refused", () => {
  const cases: ((b: Record<string, any>) => void)[] = [
    (b) => { b.schema = 2; },
    (b) => { b.period = "2027-02"; },
    (b) => { b.top.contract = "other"; },
    (b) => { b.withheld = "other"; },
    (b) => { b.lines.totals.listed = 1000; },
    (b) => { b.lines.items[0].cost = "1e3"; },
    (b) => { b.accounts_not_charged[0].reason = "invented"; },
    (b) => { b.accounts_not_charged[0].action = { command: "bad command" }; },
    (b) => { b.lines.totals.cost.push({ currency: "USD", amount: "1" }); },
    (b) => { b.evidence[0].recorded_input = { "Bad-Key": "x" }; },
  ];
  for (const [i, change] of cases.entries()) {
    const b = body();
    change(b);
    assert.throws(() => explanationOf(b, "2027-01", contract), Malformed, `case ${i}`);
  }
});

test("the read path pages with after and the loader validates", async () => {
  assert.equal(explainPath("2027-01", contract), "/bill-runs/2027-01/customers/demo-contract-retail");
  assert.equal(explainPath("2027-01", contract, "a/b"), "/bill-runs/2027-01/customers/demo-contract-retail?after=a%2Fb");
  const seen: string[] = [];
  const x = await loadExplanation({ read: async (p) => { seen.push(p); return body(); } }, "2027-01", contract, "EYiB");
  assert.deepEqual(seen, ["/bill-runs/2027-01/customers/demo-contract-retail?after=EYiB"]);
  assert.equal(x.top.contract, contract);
});

test("unit cost is exact cost over quantity and blank without a quantity", () => {
  assert.equal(unitCost("329.91", "1"), "329.91");
  assert.equal(unitCost("10", "3"), "3.333333");
  assert.equal(unitCost("10", "4"), "2.5");
  assert.equal(unitCost("0.000005", "2"), "0.000002");
  assert.equal(unitCost("0.000015", "2"), "0.000008");
  assert.equal(unitCost("-10", "4"), "-2.5");
  assert.equal(unitCost("10", "0"), "");
  assert.equal(unitCost("10", "0.000"), "");
  assert.equal(unitCost("10", ""), "");
  assert.equal(unitCost("", "2"), "");
});

test("rational outcomes read as decimals with an exactness flag", () => {
  assert.deepEqual(numberText("2061157021/250000"), { text: "8244.628084", exact: true });
  assert.deepEqual(numberText("1/3"), { text: "0.333333", exact: false });
  assert.deepEqual(numberText("8904.2"), { text: "8904.2", exact: true });
  assert.equal(percentOf("0.08"), "8%");
  assert.equal(percentOf("0.125"), "12.5%");
});

test("the rate comes from the base step of the matching rule", () => {
  const x = explanationOf(body(), "2027-01", contract);
  assert.equal(rateOf(x.layers, "demo-2027-01-retail-gcp-candidate", "markup"), "0.08");
  assert.equal(rateOf(x.layers, "demo-2027-01-retail-gcp-candidate", "other"), "");
  assert.equal(rateOf(x.layers, "missing", "markup"), "");
});

test("links: detail route, source rows, server hints and paging append", () => {
  assert.equal(chargeHref("2027-01", contract, new URLSearchParams("lang=ko&row=x&view=charges")), "#/billing-runs/2027-01/demo-contract-retail?lang=ko");
  assert.equal(chargeOf(new URLSearchParams("charge=demo-contract-retail")), contract);
  assert.equal(chargeOf(new URLSearchParams("charge=bad%20value")), "");
  const x = explanationOf(body(), "2027-01", contract);
  assert.equal(sourceHref(x.lines!.items[0], "2027-01", "ar"), "#/source-data?lang=ar&view=rows&source=collected&focus-period=2027-01&focus-provider=sample-provider-03&focus-account=0SYNTH-RETAIL-000001");
  assert.equal(hintHref("charge_binding.propose", "en"), "#/rates?lang=en&view=setup");
  assert.equal(hintHref("pricing_policy.capture", ""), "#/billing-runs?view=charges");
  assert.equal(hintHref("unknown.command", "en"), "");
  const items = x.lines!.items;
  assert.equal(appendLines(items.slice(0, 2), items.slice(1)).length, 3);
});

test("unit cost keeps its exactness flag, and step values group digits in the layer currency", () => {
  assert.deepEqual(unitCostOf("10", "3"), { text: "3.333333", exact: false });
  assert.deepEqual(unitCostOf("10", "4"), { text: "2.5", exact: true });
  assert.equal(unitCostOf("10", "0"), null);
  assert.equal(groupDigits("-1234567.891"), "-1,234,567.891");
  assert.equal(groupDigits("12"), "12");
  assert.deepEqual(stepValue("55651239567/6250000", "base", "USD"), { text: "8,904.198331 USD", exact: false, raw: "55651239567/6250000" });
  assert.equal(stepValue("1200", "quantity", "USD").text, "1,200");
  assert.equal(stepValue("8904.2", "base", "USD").text, "8,904.20 USD");
  assert.equal(stepValue("1500", "base", "JPY").text, "1,500 JPY");
  assert.equal(stepValue("8244.628084", "base", "USD").text, "8,244.628084 USD");
  assert.equal(recordedMoney("8904.2", "USD"), "8,904.20 USD");
  assert.equal(recordedMoney("12.5", "KWD"), "12.500 KWD");
  assert.deepEqual(paramOf("base", "0.08"), { kind: "rate", text: "8%" });
  assert.deepEqual(paramOf("base_amount", "0.01"), { kind: "unit", text: "0.01" });
  assert.equal(paramOf("total", ""), null);
});

test("supplier and customer differences preserve exact amounts without posting", () => {
  assert.equal(chargeDifference("1031","1030.77422247492"),"0.22577752508");
  assert.equal(chargeDifference("1000","1048.63"),"-48.63");
  assert.equal(chargeDifference("-48.63","1048.63",true),"1000");
  assert.equal(chargeDifference("0.01","9007199254740993.99",true),"9007199254740994");
  assert.equal(chargeDifference("-1","-1"),"0");
  for (const v of ["", "1e5", "NaN", "2,000", "1."]) assert.equal(chargeDifference(v,"1"),null);
});
