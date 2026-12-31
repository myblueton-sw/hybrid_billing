import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { loadTrace, views, type Trace } from "./api";
import { tabLabel } from "./copy";
import { application, contractBody, contracts, fakeReader } from "./fixtures";
import { formatMoney, roundTo, scopeRows, sumDecimals, totalsByCurrency } from "./model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { TraceBody } = await import("./Screen");

const empty = (contract: string) => ({
  [`/claims/holds?contract=${contract}`]: { schema: 1, read_only: true, contract, holds: [] },
  [`/claims/externals?contract=${contract}`]: { schema: 1, read_only: true, contract, applications: [] },
});
const list = contracts([
  { id: "demo-contract-retail", name: "Demo Retail Co. managed cloud (synthetic)", buyer: "demo-retail" },
  { id: "sample-contract-01", name: "North managed cloud (sample)", buyer: "sample-le-north" },
]);
const demo = () => loadTrace(fakeReader({ "/claims/contracts/sample-contract-01": contractBody, ...empty("sample-contract-01"), ...empty("demo-contract-retail") }, list), "2026-12-12");
const coverage = "/claims/coverage?contract=sample-contract-01&component=cloud-usage&instance=main";
const applied = () =>
  loadTrace(
    fakeReader(
      {
        "/claims/contracts/sample-contract-01": contractBody,
        ...empty("demo-contract-retail"),
        [coverage]: { schema: 1, read_only: true, scope: {}, applications: [application("app-1")] },
        "/claims/applications/app-1": { schema: 1, read_only: true, application: { ...application("app-1", {}, { reversed_amount: "10.005" }), reversals: [{ id: "rev-1", application: "app-1", quantity: "1", amount: "10.005", state: "effective", author: "sample-admin", approver: "sample-admin-2", digest: "d", written_at: "2026-12-02T00:00:00Z", approved_at: "2026-12-02T01:00:00Z" }] } },
        "/claims/sources/prepay-1": { schema: 1, read_only: true, source: { source: "prepay-1", quantity: "100", amount: "500", currency: "USD", used_quantity: "10", used_amount: "123.456", remaining: [{ application: "app-1", scope: { contract: "sample-contract-01", component: "cloud-usage", instance: "main" }, quantity: "0", amount: "0" }] } },
        "/claims/holds?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", holds: [{ id: "hold-1", kind: "claim_conflict", state: "held", scope: { contract: "sample-contract-01", component: "cloud-usage", instance: "main" }, start: "2026-11-01", end: "2026-12-01", applications: ["app-1"], reason: "already_claimed", count: 1 }] },
        "/claims/externals?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", applications: [application("ext-1", { origin: "external", reference: "ERP order 4711", source: "" })] },
      },
      list,
    ),
    "2026-12-12",
  );
const render = (trace: Trace, view: (typeof views)[number], l: "en" | "ko" | "ar" = "en", customer = "") =>
  renderToStaticMarkup(<TraceBody l={l} trace={trace} view={view} customer={customer} lang={l} onCustomer={() => undefined} />);
const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ");

test("money shows at currency precision with the exact source value kept, and sums are exact per currency", () => {
  assert.deepEqual(roundTo("123.456", 2), { value: "123.46", rounded: true });
  assert.deepEqual(roundTo("123.4", 2), { value: "123.40", rounded: false });
  assert.deepEqual(roundTo("-0.004", 2), { value: "0.00", rounded: true });
  assert.deepEqual(roundTo("1234.5", 0), { value: "1235", rounded: true });
  assert.deepEqual(formatMoney("1234.56789012", "USD", "en"), { text: "USD 1,234.57", exact: "USD 1234.56789012", rounded: true });
  assert.equal(formatMoney("1234", "KRW", "ko").text, "KRW 1,234");
  assert.equal(formatMoney("-5.5", "JPY", "ar").text, "−JPY 6");
  assert.equal(formatMoney("12.3456", "XYZ1", "en").text, "XYZ1 12.3456");
  assert.equal(sumDecimals(["0.1", "0.2", "-0.05"]), "0.25");
  assert.equal(sumDecimals(["1234.56789012", "0.00000001"]), "1234.56789013");
  assert.deepEqual(totalsByCurrency([{ amount: "1", currency: "USD" }, { amount: "2", currency: "EUR" }, { amount: "3.5", currency: "USD" }]), [{ currency: "EUR", amount: "2" }, { currency: "USD", amount: "4.5" }]);
});

test("with the demo data every tab reads real scopes and explains its empty state instead of saying not connected", async () => {
  const trace = await demo();
  const rows = scopeRows(trace.contracts, trace.today);
  assert.deepEqual(rows.map((r) => [r.key, r.coverage]), [
    ["demo-contract-retail", "no-scope"],
    ["sample-contract-01/cloud-usage/main", "none"],
    ["sample-contract-01/managed-service/main", "not-applicable"],
    ["sample-contract-01/support-plus/main", "not-applicable"],
  ]);
  for (const l of ["en", "ko", "ar"] as const) {
    for (const view of views) {
      const text = visible(render(trace, view, l));
      assert.doesNotMatch(text, /not connected|미연결|غير متصلة|Synthetic review|합성 검토/i, `${l} ${view}`);
      assert.doesNotMatch(text, /undefined|NaN|\{|\}/, `${l} ${view}`);
    }
  }
  const ledger = visible(render(trace, "ledger"));
  assert.match(ledger, /North managed cloud \(sample\) ID sample-contract-01/);
  assert.match(ledger, /Cloud usage ID cloud-usage Billed in Hybrid Billing/);
  assert.match(ledger, /Managed service ID managed-service Not billed/);
  assert.match(ledger, /No billing scope recorded/);
  assert.match(ledger, /None applied yet/);
  assert.match(ledger, /No charge has applied coverage yet/);
  assert.match(ledger, /charges in the bill runs have not applied any yet/);
  assert.match(ledger, /2 contracts, 3 components shown; end of list/);
  assert.match(visible(render(trace, "partial")), /Open Bill runs/);
  assert.match(visible(render(trace, "reversals")), /Open Bill runs/);
  assert.match(visible(render(trace, "references")), /Open Contracts/);
  assert.match(visible(render(trace, "partial")), /No charge draws on a prepaid or committed balance yet/);
  assert.match(visible(render(trace, "reversals")), /Nothing has been reversed/);
  const refs = visible(render(trace, "references"));
  assert.match(refs, /No coverage is billed by external order/);
  assert.match(refs, /No charge is on hold/);
  assert.match(visible(render(trace, "ledger", "ko")), /이 서비스에서 청구/);
  assert.match(visible(render(trace, "ledger", "ar")), /تُفوتَر في هذه الخدمة/);
});

test("applied coverage, sources, reversals, external orders and holds render with names first and money at currency precision", async () => {
  const trace = await applied();
  const ledger = render(trace, "ledger");
  assert.match(visible(ledger), /1 charge/);
  assert.match(ledger, /<bdi dir="ltr" class="b10-figure" title="USD 123.456">USD 123.46<\/bdi>/);
  assert.match(ledger, /<details class="b10-exact"><summary>Exact<\/summary><bdi dir="ltr">USD 123.456<\/bdi><\/details>/);
  assert.match(visible(ledger), /Charges that applied coverage/);
  assert.match(visible(ledger), /reversed USD 10.01/);
  const partial = visible(render(trace, "partial"));
  assert.match(partial, /prepay-1 North managed cloud \(sample\)/);
  assert.match(partial, /North Trading \(sample\) ID app-1 2026-11-01 to 2026-12-01 USD 0.00/);
  assert.match(partial, /Limit/);
  assert.match(partial, /USD 500.00/);
  assert.match(partial, /USD 123.46/);
  const reversals = visible(render(trace, "reversals"));
  assert.match(reversals, /rev-1/);
  assert.match(reversals, /In effect/);
  assert.match(reversals, /USD 10.01/);
  const refs = visible(render(trace, "references"));
  assert.match(refs, /ERP order 4711/);
  assert.match(refs, /Overlapping coverage ID hold-1/);
  assert.match(refs, /On hold/);
  const north = visible(render(trace, "ledger", "en", "sample-le-north"));
  assert.doesNotMatch(north.slice(north.indexOf("Billing scope")), /Demo Retail Co\./);
  assert.match(render(trace, "ledger"), /<select id="b10-customer"/);
});

test("tab labels name what each tab shows, and the screen keeps to shared controls and tokens", () => {
  assert.deepEqual(views.map((v) => tabLabel("en", v)), ["Coverage by contract", "Prepaid and committed balances", "Reversals", "External orders and holds"]);
  for (const l of ["ko", "ar"] as const) for (const v of views) assert.ok(tabLabel(l, v) && tabLabel(l, v) !== tabLabel("en", v));
  const dir = new URL("./", import.meta.url);
  const css = readFileSync(new URL("screen.css", dir), "utf8");
  assert.doesNotMatch(css, /#[0-9a-f]{3,8}\b|rgb\(|border-(left|right|inline-start|inline-end)\s*:|max-(width|inline-size):\s*\d+(px|rem);/i);
  for (const file of ["Screen.tsx", "Panels.tsx", "Parts.tsx", "api.ts", "model.ts", "copy.ts", "contract.ts"]) {
    const src = readFileSync(new URL(file, dir), "utf8");
    assert.doesNotMatch(src, /\/\/ |\/\*/, file);
    assert.doesNotMatch(src, /\/api\/claim-history/, file);
    assert.ok(src.split("\n").length < 1500, file);
  }
});
