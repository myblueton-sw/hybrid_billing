import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { summaryOf } from "./summary-api";
import { historyBody, noRunBody, summaryBody } from "./home-fixtures";
import { pageOf } from "../../../history/pages/activity-history/api";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { HomeBody, ScopeBar, sectionOrder } = await import("./Screen");

const visible = (html: string) => html.replace(/[\u2066-\u2069]/g, "").replace(/\u2011/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
const query = new URLSearchParams("lang=en");
const recent = { kind: "loaded" as const, entries: pageOf(historyBody).entries };

test("the home page shows the month's money per currency with basis, change and exact value, and never a zero for unknown", () => {
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />);
  const text = visible(html);
  assert.ok(html.indexOf('data-u01-section="money"') < html.indexOf('data-u01-section="actions"'));
  assert.match(html, /<details class="u01-uncounted"><summary>/);
  assert.match(text, /Settlement for 2027-01/);
  assert.match(text, /As of 2027-01-20 09:00 UTC/);
  assert.match(text, /Cost \(billed cost\)/);
  assert.match(html, /title="1234\.505 USD"/);
  assert.match(text, /1,234\.50 USD/);
  assert.match(text, /\+234\.50 USD \( \+23\.45% \) vs 2026-12/);
  assert.match(text, /Margin % 19\.00%/);
  assert.match(text, /10\.00% in 2026-12/);
  assert.match(text, /No change shown: nothing was charged in EUR in 2026-12\./);
  assert.match(text, /Different currencies, no recorded conversion/);
  assert.match(text, /1 customer not calculated/);
  assert.match(text, /their charge is unknown, not zero/);
  assert.doesNotMatch(text, /\s0\.00 EUR/);
});

test("the bill run shows the stepper, approved-or-waived count, the previous month and a link to B08", () => {
  const text = visible(renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />));
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />);
  assert.match(text, /2 of 4 approved or waived/);
  assert.match(text, /1 approval pending/);
  assert.match(html, /aria-current="step"/);
  assert.match(text, /Previous month 2026-12 Closed Invoiced 4 of 4/);
  assert.match(html, /href="#\/billing-runs\/2027-01\?lang=en"/);
});

test("actions are ranked as served, link to their filtered targets, say who can act, and unavailable items show no count", () => {
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />);
  const text = visible(html);
  assert.match(html, /<a href="#\/approvals\?lang=en&amp;view=pending&amp;approval-kind=billing_result">2 approvals waiting for you<\/a>/);
  assert.doesNotMatch(text, /Who can act: charge approvers/);
  assert.match(text, /Not counted yet Accounts with data but no charge — This count is not built yet\. Who can act: pricing operators/);
  assert.match(text, /Open inquiries — This count is not built yet\. Who can act: not defined yet/);
  assert.match(html, /<a href="#\/credits-cases\?lang=en&amp;view=cases&amp;state=open">Open inquiries<\/a>/);
  assert.match(text, /Close deadline in 5 days Due 2027-01-25 00:00 UTC Who can act: closing operators, close approvers/);
  assert.doesNotMatch(text, /Not available yet/);
  assert.doesNotMatch(text, /Reconciliations to confirm|reconciliations to confirm/);
  assert.match(html, /href="#\/billing-findings\?lang=en">See all actions needed/);
  const order = [...html.matchAll(/data-kind="([a-z_]+)"/g)].map((m) => m[1]);
  assert.deepEqual(order, ["approvals_waiting", "customers_not_calculated", "close_deadline", "accounts_with_data_no_charge", "inquiries_open"]);
});

test("due dates keep payment unknown separate, recent changes link to R02, and the cost explorer has one link", () => {
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />);
  const text = visible(html);
  assert.match(text, /Not yet due Due today Overdue Payment unknown/);
  assert.match(text, /120\.50 USD 1 document 1–30 days: 120\.50 USD/);
  assert.match(text, /It is not counted as overdue\./);
  assert.match(html, /href="#\/history\?lang=en&amp;view=detail&amp;hist-entry=AAAAAAAAAAAAAAAAAAAAAA">Approved a charge<\/a>/);
  assert.match(text, /by Sample Admin/);
  assert.equal(html.match(/href="#\/source-data\?lang=en&amp;view=overview"/g)?.length, 1);
  assert.doesNotMatch(html, /focus-|Collected FOCUS|collected source/i);
});

test("a month without a bill run says so instead of zero, omits due dates when the server omits them, and states items that do not apply", () => {
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(noRunBody())} query={query} recent={{ kind: "denied" }} narrow={false} />);
  const text = visible(html);
  assert.match(text, /No bill run for 2027-01\. Amounts are not calculated; this is not a zero\./);
  assert.match(text, /Does not apply: 2027-01 has no bill run\./);
  assert.doesNotMatch(html, /data-u01-section="due-dates"/);
  assert.match(text, /You don't have the right to read the change history/);
  assert.doesNotMatch(text, /0\.00/);
});

test("a command without a history label reads as a change in its group, never its raw ID", () => {
  const entries = [{ ...recent.entries[0], command: "closing.unknown_thing", group: "closing" as const }];
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={{ kind: "loaded", entries }} narrow={false} />);
  assert.match(visible(html), /Change in Closing and invoices/);
  assert.doesNotMatch(html, /closing\.unknown_thing/);
});

test("one shared change reason is stated once per currency", () => {
  const body = summaryBody();
  const money = body.money as Record<string, unknown>;
  money.charge = [{ currency: "USD", charge: "10", change_absent_reason: "no_previous_bill_run" }];
  money.margin = [{ currency: "USD", cost_basis: "billed", current: { currency: "USD", cost_basis: "billed", charge: "10", cost: "8", margin: "2", margin_percent: "20" }, previous: null, change_absent_reason: "no_previous_bill_run" }];
  const text = visible(renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(body)} query={query} recent={recent} narrow={false} />));
  assert.equal(text.match(/No change shown: 2026-12 has no bill run\./g)?.length, 1);
});

test("on a narrow screen actions come first, then money, then bill run", () => {
  assert.deepEqual(sectionOrder(true, true), ["actions", "money", "bill-run", "due-dates", "changes"]);
  assert.deepEqual(sectionOrder(false, false), ["money", "actions", "bill-run", "changes"]);
  const html = renderToStaticMarkup(<HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow />);
  const at = (s: string) => html.indexOf(`data-u01-section="${s}"`);
  assert.ok(at("actions") < at("money") && at("money") < at("bill-run"));
});

test("the scope bar names why the month was chosen and offers the default", () => {
  const text = visible(renderToStaticMarkup(<ScopeBar l="en" summary={summaryOf(summaryBody())} periods={["2026-12"]} query={query} />));
  assert.match(text, /Default: 2027-01/);
  assert.match(text, /Showing 2027-01 ?: Oldest open month/);
  assert.match(text, /never added together/);
});

test("every locale renders all sections with its own words", () => {
  for (const l of locales) {
    const text = visible(renderToStaticMarkup(<HomeBody l={l} summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />));
    for (const word of l === "ko" ? ["2027-01 정산", "처리 필요 항목", "결제 기한·연체", "최근 변경", "아직 집계하지 않음"] : l === "ar" ? ["التسوية لشهر 2027-01", "الإجراءات المطلوبة", "مواعيد الاستحقاق والمتأخرات", "التغييرات الأخيرة", "لم تُحصَ بعد"] : ["Settlement for 2027-01", "Actions needed", "Due dates and overdue", "Recent changes", "Not counted yet"]) {
      assert.ok(text.includes(word), `${l}: ${word}`);
    }
  }
});
