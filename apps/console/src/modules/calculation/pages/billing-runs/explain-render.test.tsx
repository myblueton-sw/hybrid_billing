import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { readFileSync } from "node:fs";
import { renderToStaticMarkup } from "react-dom/server";
import { explanationOf, type Explanation } from "./explain-api";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { ExplanationBody } = await import("./ChargeExplanation");

const source = JSON.parse(readFileSync(new URL("./explain-fixture.json", import.meta.url), "utf8")) as Record<string, unknown>;
const body = () => structuredClone(source) as Record<string, any>;
const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
const render = (data: Explanation, l: (typeof locales)[number] = "en") =>
  renderToStaticMarkup(<ExplanationBody l={l} data={data} items={data.lines?.items ?? []} next={data.lines?.next ?? ""} exact={false} lang={l} more={false} moreFailed={false} onMore={() => undefined} />);
const parsed = (b = body()) => explanationOf(b, "2027-01", "demo-contract-retail");

test("the charge explanation shows top, lines, layer order, excluded groups, fees, accounts and evidence in order", () => {
  const html = render(parsed());
  const text = visible(html);
  const order = ["Cost, charge and margin", "Lines", "Pricing layer order", "Excluded lines", "Fees not tied to a line", "Accounts not charged", "Evidence"].map((h) => html.search(new RegExp(`<(h3|span class="b08r-summary-title")[^>]*>${h}</(h3|span)>`)));
  assert.ok(order.every((i, k) => i >= 0 && (k === 0 || i > order[k - 1])), String(order));
  assert.match(html, /<ol class="b08x-steps">/);
  for (const h of ["Service", "Quantity", "Unit cost", "Cost", "Rule and rate", "Charge", "Source"]) assert.match(html, new RegExp(`data-label="${h}"`));
  assert.doesNotMatch(html, /data-label="Account"/);
  assert.match(text, /Account 0SYNTH-RETAIL-000001 · sample-provider-03/);
  assert.match(html, /<nav class="b08x-jump"/);
  assert.match(html, /Source review record[^]*<details class="audit-fold"><summary>Audit details<\/summary>[^]*Calculation digest/);
  assert.match(text, /Unit cost is cost divided by quantity/);
  assert.match(text, /Totals come from the server/);
  assert.match(text, /3 of 117 lines shown/);
  assert.match(text, /Show more lines/);
  assert.match(text, /8%/);
  assert.match(html, /href="#\/source-data\?lang=en&amp;view=rows&amp;source=collected&amp;focus-period=2027-01&amp;focus-provider=sample-provider-03&amp;focus-account=0SYNTH-RETAIL-000001"/);
  assert.match(text, /Row 1 of invoice-2027-01-retail-gcp/);
  assert.match(html, /<details class="[^"]*b08x-evidence[^"]*"/);
  assert.doesNotMatch(text, /cost-view permission/);
});

test("an account with a server hint links to it, and one without shows no link", () => {
  const html = render(parsed());
  const text = visible(html);
  assert.match(text, /no charge binding names it/);
  assert.match(html, /href="#\/rates\?lang=en&amp;view=setup"/);
  assert.match(text, /Suggested by the server/);
  assert.match(text, /no usage run exists for it in this month/);
  assert.match(text, /No action is offered to you for this account/);
});

test("withheld states the permission plainly and keeps top, layers and accounts", () => {
  const b = body();
  for (const k of ["lines", "excluded", "unattached_charges", "evidence"]) delete b[k];
  b.withheld = "permission";
  for (const l of locales) {
    const html = render(parsed(b), l);
    assert.match(html, /class="b08x-withheld"/);
    assert.doesNotMatch(html, /b08x-lines-table|b08x-evidence/);
    assert.match(html, /b08x-steps/);
  }
  assert.match(visible(render(parsed(b))), /Line detail needs the cost-view permission/);
});

test("truncation from bounds is stated, and nothing is said when complete", () => {
  assert.doesNotMatch(render(parsed()), /b08x-bounds/);
  const b = body();
  b.bounds = { ...b.bounds, candidates: 25, candidates_listed: 20, truncated: true, accounts_truncated: true, lines_truncated: [{ candidate: "demo-2027-01-retail-gcp-candidate", listed: 2000, total: 2400 }] };
  const text = visible(render(parsed(b)));
  assert.match(text, /Only 20 of 25 calculations are listed/);
  assert.match(text, /stop at 2,?000 of 2,?400/);
  assert.match(text, /listed up to 200; more exist/);
});

test("every locale renders its own headings with no English fallthrough", () => {
  const en = visible(render(parsed()));
  for (const l of ["ko", "ar"] as const) {
    const text = visible(render(parsed(), l));
    for (const h of ["Pricing layer order", "Accounts not charged", "Unit cost is cost divided"]) {
      assert.ok(en.includes(h));
      assert.ok(!text.includes(h), `${l} ${h}`);
    }
  }
});

test("layer steps read as grouped amounts in the layer currency with step-specific parameters", () => {
  const text = visible(render(parsed()));
  assert.match(text, /Source cost of the lines above zero 8,244\.628084 USD/);
  assert.match(text, /≈ 8,904\.198331 USD from 8,244\.628084 USD · rate 8%/);
  assert.match(text, /rounding unit 0\.01/);
  assert.match(text, /total 8,904\.20 USD/);
  assert.match(text, /Rounded to the rule's unit 8,904\.20 USD/);
  assert.match(text, /Credits passed through at cost 0\.00 USD/);
  assert.match(text, /Total for this rule 8,904\.20 USD/);
  assert.doesNotMatch(text, /parameter/);
  assert.match(render(parsed()), /title="55651239567\/6250000"/);
});

test("the three figures are peers: charge, cost with its basis, margin with its percentage", () => {
  const text = visible(render(parsed()));
  assert.match(text, /Charge 8,904\.20 USD Cost \(billed cost\) 8,244\.63 USD Margin 659\.57 USD · 7\.41%/);
});

test("several accounts get subheadings and keep the Account column", () => {
  const b = body();
  b.lines.items[1].account = "0SYNTH-RETAIL-000002";
  const html = render(parsed(b));
  assert.match(html, /data-label="Account"/);
  assert.match(visible(html), /Account 0SYNTH-RETAIL-000001 .*Account 0SYNTH-RETAIL-000002/);
});

test("the pane variant keeps figures, layers and totals and never renders lines, exclusions, fees or evidence", () => {
  const data = parsed();
  const html = renderToStaticMarkup(<ExplanationBody l="en" data={data} items={data.lines!.items} next="" exact={false} lang="en" more={false} moreFailed={false} onMore={() => undefined} variant="pane" />);
  assert.match(html, /b08x-steps/);
  assert.match(html, /b08x-totals/);
  assert.doesNotMatch(html, /b08x-lines-table|b08x-excluded|b08x-fees|b08x-evidence|b08x-nc|b08x-jump/);
});

test("only the first 50 lines show at first", () => {
  const b = body();
  b.lines.items = Array.from({ length: 60 }, (_, i) => ({ ...b.lines.items[0], id: `line-${i}` }));
  const data = parsed(b);
  const text = visible(render(data));
  assert.match(text, /50 of 117 lines shown/);
});

test("the recorded product and SKU precede rule details without replacing the service ID", () => {
  const b = body();
  Object.assign(b.lines.items[0], { product_name: "Azure SQL Database", service: "sql-service", sku: "sql-gp-gen5" });
  for (const l of locales) {
    const html = render(parsed(b), l);
    assert.match(visible(html), /Azure SQL Database sql-service SKU sql-gp-gen5/);
    assert.ok(html.indexOf("Azure SQL Database") < html.indexOf("b08x-steps"));
  }
});

test("account summary matches the recorded candidate and defers SKU and cost", () => {
  const b = body();
  Object.assign(b.layers[0], { provider_name: "Google Cloud", services: ["Compute Engine", "Cloud Storage", "Cloud SQL", "BigQuery"] });
  const html = render(parsed(b));
  const [summary, details] = html.split('<details class="b08x-calculation">');
  assert.match(visible(summary), /Google Cloud .*Compute Engine .*Cloud Storage .*Cloud SQL .*1 more .*8,904\.20 USD/);
  assert.doesNotMatch(summary, /SKU|b08x-lines-table|b08x-kpi/);
  assert.match(details, /b08x-lines-table/);
  b.layers[0].candidate = "different";
  assert.doesNotMatch(render(parsed(b)), /Google Cloud|Compute Engine/);
});

test("product charges show recorded amounts before calculation details without allocating cost", () => {
  const b = body();
  Object.assign(b.lines.items[0], { product_name: "Managed SQL", service: "Database", sku: "sql-abc" });
  const data = parsed(b);
  const html = render(data).split('<details class="b08x-calculation"')[0];
  assert.match(visible(html), /Product and service charges.*Managed SQL Database/);
  assert.doesNotMatch(html, /sql-abc|b08x-kpi/);
  assert.match(html, /product-charge-row/);
  assert.match(visible(html), /Managed SQL Database .*356\.30 USD/);
  const fees = render({ ...data, lines: { ...data.lines!, items: [], next: "" } }).split('<details class="b08x-calculation"')[0];
  assert.match(visible(fees), /Fees not tied to a line 50\.00 USD/);
  assert.doesNotMatch(fees, /product-charge-row/);
  assert.doesNotMatch(render({ ...data, withheld: true }), /product-charge-row/);
  assert.doesNotMatch(render({ ...data, lines: null }), /product-charge-row/);
});

test("service totals require complete reconciled source lines and keep fees separate", async () => {
  const { serviceCharges } = await import("./service-charges");
  const data = parsed();
  const lines = data.lines!;
  const first = lines.items[0];
  lines.items = ["20.010000000000000001", "-0.01", "2"].map((amount, index) => ({
    ...first, id: String(index), productName: index === 2 ? "Storage" : "Compute",
    charges: [{ ...first.charges[0], amount }],
  }));
  lines.next = "";
  Object.assign(lines.totals, { count: 3, listed: 3, excluded: 0, lineCharge: [{ currency: "USD", amount: "22.000000000000000001" }] });
  data.top.charge = [{ currency: "USD", amount: "72.000000000000000001" }];
  data.top.candidates[0].total = data.top.charge[0].amount;
  const groups = serviceCharges(data, lines.items, "");
  assert.deepEqual(groups?.[0].services.map((s) => [s.name, s.amount]), [["Compute", "20.000000000000000001"], ["Storage", "2"]]);
  assert.match(visible(render(data)), /Charges by service.*Calculated charge 72\.00 USD.*Fees not tied to a line 50\.00 USD.*Compute 20\.00 USD.*Storage 2\.00 USD/);
  const monthly = () => renderToStaticMarkup(<ExplanationBody l="ko" data={data} items={lines.items} next="" exact={false} lang="ko" more={false} moreFailed={false} onMore={()=>undefined}
    adjustment={{expanded:false,toggle:()=>undefined,panel:null,after:<span>inline-work</span>}}/>).split('<details class="b08x-calculation"')[0];
  assert.match(visible(monthly()), /계약 기준율.*8%.*조정 전 계산액 72\.00 USD.*inline-work/);
  assert.doesNotMatch(monthly(), /contract-settings|#\/rates/);
  const rule = lines.items[0].charges[0].rule;
  lines.items[0].charges[0].rule = "unrecorded";
  assert.match(visible(monthly()), /Compute 계약 기준율 — 20\.00 USD/);
  lines.items[0].charges[0].rule = rule;
  data.layers[0].providerName = "Oracle";
  lines.items[2].productName = "OKE_CONTROL_PLANE";
  lines.items[2].sku = "OKE-01";
  assert.match(visible(render(data)), /Calculated charge 72\.00 USD.*OKE Control Plane 2\.00 USD.*OKE_CONTROL_PLANE SKU OKE-01/);
  assert.equal(serviceCharges(data, lines.items, "next"), null);
  assert.equal(serviceCharges(data, lines.items.slice(0, 2), ""), null);
  assert.equal(serviceCharges({ ...data, withheld: true }, lines.items, ""), null);
  assert.equal(serviceCharges(data, [first, first, first], ""), null);
  assert.equal(serviceCharges(data, [{ ...lines.items[0], excluded: "excluded" }, ...lines.items.slice(1)], ""), null);
  lines.items[0].charges[0].currency = "EUR";
  assert.equal(serviceCharges(data, lines.items, ""), null);
  lines.items[0].charges[0].currency = "USD";
  data.top.charge.push({ currency: "USD", amount: "5" });
  assert.equal(serviceCharges(data, lines.items, ""), null);
  data.top.charge.pop();
  data.top.charge[0].amount = "72";
  assert.equal(serviceCharges(data, lines.items, ""), null);
});

test("separate fixed fee and discount only when their exact total reconciles", async () => {
  const { StatementFees } = await import("./ServiceCharges");
  const data = parsed();
  data.lines!.totals.complete = true;
  data.bounds.truncated = false;
  data.bounds.accountsTruncated = false;
  data.bounds.linesTruncated = [];
  data.lines!.totals.unattached = [{currency:"USD",amount:"-60.22"}];
  const row = data.unattached[0];
  data.unattached = [{...row,kind:"flat",amount:"25"}, {...row,kind:"discount",amount:"-85.22"}];
  const fees = () => visible(renderToStaticMarkup(<StatementFees l="en" data={data} exact={false}/>));
  assert.match(fees(), /Fixed fee 25\.00 USD.*Contract discount -85\.22 USD/);
  data.unattached[1].currency="EUR";
  assert.match(fees(), /Fees not tied to a line -60\.22 USD/);
  data.unattached[1].currency="USD";
  data.lines!.totals.complete=false;
  assert.doesNotMatch(fees(), /Fixed fee/);
});
