import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { AdminClient } from "../../../../service/admin";
import { runDetailOf, runOf, runPageOf } from "./runs-api";
import { closedRun, envelope, rows, run } from "./runs-fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { RunList } = await import("./RunList");
const { CustomerDetail } = await import("./CustomerDetail");
const { CloseActions } = await import("./CloseActions");
const { Summary } = await import("./MonthPage");
const { MarginInline } = await import("./RunParts");

const api = {} as AdminClient;
const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
const detail = (over: Record<string, unknown> = {}) => runDetailOf(envelope({ run: run(over), rows: rows() }), "2027-01");
const ctx = (l: (typeof locales)[number], r = detail().run) => ({ l, api, run: r, lang: l, exact: false, onChanged: () => undefined });
const pendingClose = { state: "pending", proposer: "sample-admin", proposed_at: "2027-02-02T09:00:00Z", digest: "a".repeat(64), customers: 3 };

test("the list shows one row per month, newest first, with readiness, money at currency precision and the invoiced count after close", () => {
  const page = runPageOf(envelope({ runs: [run(), closedRun()] }));
  const html = renderToStaticMarkup(<RunList l="en" runs={page.runs} next="" query={new URLSearchParams("lang=en")} exact={false} more={false} moreFailed={false} onMore={() => undefined} />);
  const text = visible(html);
  assert.ok(html.indexOf('href="#/billing-runs/2027-01?lang=en"') < html.indexOf('href="#/billing-runs/2026-12?lang=en"'));
  assert.match(text, /Approved or waived/);
  assert.match(text, /1 of 3/);
  assert.match(text, /3 of 3/);
  assert.match(text, /8,904\.42 USD/);
  assert.match(text, /659\.59 USD 7\.41%/);
  assert.match(text, /Invoiced 1 of 3/);
  assert.match(text, /2 shown; end of list/);
  assert.match(html, /href="#\/closing\?lang=en">Closing<\/a>/);
  assert.doesNotMatch(html, /Show older months/);
  const more = renderToStaticMarkup(<RunList l="en" runs={page.runs.slice(0, 1)} next="2027-01" query={new URLSearchParams()} exact={false} more={false} moreFailed={false} onMore={() => undefined} />);
  assert.match(visible(more), /1 shown; more may exist/);
  assert.match(more, /Show older months/);
  assert.doesNotMatch(visible(more), /Invoiced/);
  const empty = visible(renderToStaticMarkup(<RunList l="en" runs={[]} next="" query={new URLSearchParams()} exact={false} more={false} moreFailed={false} onMore={() => undefined} />));
  assert.match(empty, /No bill runs yet/);
  assert.match(empty, /This is not a zero amount\./);
  assert.doesNotMatch(empty, /0 shown/);
});

test("a customer row states its blockers in plain words with the next action, and the approved row offers to record its approval in closing", () => {
  const [retail, north, south] = detail().rows;
  const n = visible(renderToStaticMarkup(<CustomerDetail ctx={ctx("en")} row={north} title="North (sample)" />));
  assert.match(n, /The charge is approved, but the approval is not yet recorded in closing\./);
  assert.match(n, /Record approval in closing/);
  assert.match(n, /0\.22 USD/);
  assert.match(n, /Cost \(billed cost\) 0\.20 USD/);
  const s = renderToStaticMarkup(<CustomerDetail ctx={ctx("en")} row={south} title="South" />);
  assert.match(visible(s), /On hold at Invoice issue ?\. Reason: dispute/);
  assert.match(s, /href="#\/closing\?lang=en">Release or waive this customer in Closing<\/a>/);
  assert.match(visible(s), /No current calculation for this month\./);
  assert.match(visible(s), /Margin Not available|Not available/);
  const r = renderToStaticMarkup(<CustomerDetail ctx={ctx("en")} row={retail} title="Retail" />);
  assert.match(r, /href="#\/approvals\?view=pending&amp;approval-q=demo-2027-01-retail-gcp-charge&amp;lang=en">Decide the request in Approvals<\/a>/);
  for (const l of locales) {
    const text = visible(renderToStaticMarkup(<CustomerDetail ctx={ctx(l)} row={north} title="North" />));
    assert.doesNotMatch(text, /\{\w+\}|S2\.3|HYB-|undefined/, l);
  }
});

test("close actions show the four-eyes line, block the proposer from approving with the reason beside the action, and refuse with the read's close_refusal", () => {
  const none = renderToStaticMarkup(<CloseActions l="en" api={api} run={detail().run} viewer="sample-admin" lang="en" onChanged={() => undefined} />);
  assert.match(visible(none), /Closing needs two people: one proposes, a different person approves\. The proposer cannot approve\./);
  assert.match(none, /id="b08r-propose"[^>]*aria-disabled="true"[^>]*aria-describedby="b08r-propose-why"/);
  assert.match(visible(none), /a customer is on hold\. Release or waive that customer in Closing first\./);
  const pending = runOf(run({ close: pendingClose, close_ready: true, close_refusal: undefined }));
  const own = renderToStaticMarkup(<CloseActions l="en" api={api} run={pending} viewer="sample-admin" lang="en" onChanged={() => undefined} />);
  assert.match(own, /id="b08r-approve"[^>]*aria-disabled="true"/);
  assert.match(visible(own), /You proposed this close\. A different person with the close-approval right must approve it\./);
  assert.doesNotMatch(own, /id="b08r-withdraw"[^>]*aria-disabled/);
  assert.match(visible(own), /Close proposed by sample-admin at 2027-02-02 09:00 UTC for 3 customers\./);
  const other = renderToStaticMarkup(<CloseActions l="en" api={api} run={pending} viewer="sample-admin-2" lang="en" onChanged={() => undefined} />);
  assert.doesNotMatch(other, /id="b08r-approve"[^>]*aria-disabled/);
  assert.match(other, /id="b08r-withdraw"[^>]*aria-disabled="true"/);
  assert.match(visible(other), /Only the person who proposed the close can withdraw it\./);
  const closed = renderToStaticMarkup(<CloseActions l="en" api={api} run={runOf(closedRun())} viewer="sample-admin-2" lang="en" onChanged={() => undefined} />);
  assert.match(visible(closed), /Closed months cannot be reopened\. Correct with a credit or reissue\./);
  assert.match(closed, /href="#\/invoices\?lang=en">Invoices<\/a>/);
  assert.match(closed, /href="#\/credits-cases\?lang=en">Credits and inquiries<\/a>/);
  assert.doesNotMatch(closed, /<button/);
  assert.doesNotMatch(visible(closed), /\bReopen\b/);
  for (const l of locales) {
    for (const r of [detail().run, pending, runOf(closedRun())]) {
      const text = visible(renderToStaticMarkup(<CloseActions l={l} api={api} run={r} viewer="sample-admin" lang={l} onChanged={() => undefined} />));
      assert.doesNotMatch(text, /\{\w+\}|undefined/, l);
    }
  }
});

test("the summary shows charge, cost and margin per currency and basis, waived apart, every status count and the absent-margin reason", () => {
  const html = renderToStaticMarkup(<Summary l="en" detail={detail()} exact={false} lang="en" />);
  const text = visible(html);
  assert.match(text, /Charge 8,904\.42 USD/);
  assert.match(text, /Cost \(billed cost\) 8,244\.83 USD/);
  assert.match(text, /Margin 659\.59 USD 7\.41%/);
  assert.match(text, /No customer is waived\./);
  for (const label of ["Not calculated 0", "On hold 1", "Calculated 0", "In review 1", "Approved 1", "Waived 0", "Invoiced 0"]) assert.ok(text.includes(label), label);
  assert.match(text, /1 waiting for a decision/);
  const exact = visible(renderToStaticMarkup(<Summary l="en" detail={detail()} exact lang="en" />));
  assert.match(exact, /8,244\.828084 USD/);
  const absent = detail({ margin: [{ currency: "USD", cost_basis: "billed", charge: "5", absent_reason: "different_currencies_no_recorded_conversion" }], waived: [{ currency: "EUR", amount: "12.5" }],
    blockers: [{ code: "late_usage_after_close", period: "2026-12" }] });
  const a = visible(renderToStaticMarkup(<Summary l="en" detail={absent} exact={false} lang="en" />));
  assert.match(a, /Not available Different currencies, no recorded conversion/);
  assert.match(a, /12\.50 EUR Waived customers are left out of the charge and margin above\./);
  assert.match(a, /Usage for 2026-12 arrived after that month closed\./);
  for (const l of locales) assert.doesNotMatch(visible(renderToStaticMarkup(<Summary l={l} detail={absent} exact={false} lang={l} />)), /\{\w+\}|undefined/, l);
});

test("the close refusal names the held customer with a link to its row, and not ready names the customers that are not ready", () => {
  const blocking = [
    { contract: "sample-contract-03", title: "South Trading (sample)", href: "#/billing-runs/2027-01?row=sample-contract-03", held: true },
    { contract: "demo-contract-retail", title: "Demo Retail Co.", href: "#/billing-runs/2027-01?row=demo-contract-retail", held: false },
  ];
  const held = renderToStaticMarkup(<CloseActions l="en" api={api} run={detail().run} viewer="sample-admin" lang="en" onChanged={() => undefined} blocking={blocking} />);
  assert.match(visible(held), /Release or waive before closing: South Trading \(sample\)/);
  assert.match(held, /<a href="#\/billing-runs\/2027-01\?row=sample-contract-03" dir="auto">South Trading \(sample\)<\/a>/);
  assert.doesNotMatch(visible(held), /Demo Retail/);
  const many = Array.from({ length: 7 }, (_, i) => ({ contract: `c${i}`, title: `Customer ${i}`, href: `#/billing-runs/2027-01?row=c${i}`, held: false }));
  const notReady = visible(renderToStaticMarkup(<CloseActions l="en" api={api} run={runOf(run({ close_refusal: "not_ready" }))} viewer="sample-admin" lang="en" onChanged={() => undefined} blocking={many} partial />));
  assert.match(notReady, /Not ready yet: Customer 0 ?, Customer 1 ?, Customer 2 ?, Customer 3 ?, Customer 4 and 2 more More customers may be on the next page of the table\./);
});

test("the margin line in the charge cell is labelled and keeps amount and percent together", () => {
  const html = renderToStaticMarkup(<MarginInline l="en" margins={detail().rows[0].margin} exact={false} />);
  assert.match(visible(html), /Margin 659\.57 USD · 7\.41%/);
  assert.match(html, /class="b08r-margin-line"/);
});
