import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { cycleDetailOf, cyclePageOf } from "./api";
import { closedCycle, cycle, detailBody, listBody, policyChanged } from "./fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { CycleTable } = await import("./CycleList");
const { CycleBody } = await import("./CycleView");
const { PolicyPanel } = await import("./Parts");

const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
const noop = () => undefined;
const noNames = { parties: new Map(), customers: new Map() };
const someNames = {
  parties: new Map([["sample-contract-01", { customer: "sample-le-north", name: "North managed cloud (sample)" }]]),
  customers: new Map([["sample-le-north", "North Holdings (sample)"]]),
};

test("the month list links each month to its closing steps and to its bill run, and states the close in words", () => {
  const page = cyclePageOf(listBody([cycle(), closedCycle]));
  const html = renderToStaticMarkup(<CycleTable l="en" cycles={page.cycles} next="" query={new URLSearchParams("lang=en")} more={false} moreFailed={false} onMore={noop} />);
  const text = visible(html);
  assert.match(html, /href="#\/closing\?cycle=bill-run-2027-01&amp;lang=en"/);
  assert.match(html, /href="#\/billing-runs\/2026-12\?lang=en"/);
  assert.match(text, /Month close/);
  assert.match(text, /Not proposed/);
  assert.match(text, /Closed/);
  assert.match(text, /demo-calendar , revision 1/);
  assert.match(text, /2 shown; end of list/);
  assert.doesNotMatch(html, /<button[^>]*>.*Propose close/);
  const more = visible(renderToStaticMarkup(<CycleTable l="en" cycles={page.cycles.slice(0, 1)} next="bill-run-2027-01" query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
  assert.match(more, /1 shown; more may exist/);
  assert.match(more, /Show more months/);
  const empty = visible(renderToStaticMarkup(<CycleTable l="en" cycles={[]} next="" query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
  assert.match(empty, /No bill-run months yet/);
  assert.doesNotMatch(empty, /0 shown/);
});

test("the policy names who last changed it, or says it is the unchanged default", () => {
  const changed = visible(renderToStaticMarkup(<PolicyPanel l="en" policy={cyclePageOf(listBody([], policyChanged)).policy} />));
  assert.match(changed, /may approve it alone/);
  assert.match(changed, /Last changed by sample-admin at 2027-01-03 09:00 UTC/);
  const fresh = visible(renderToStaticMarkup(<PolicyPanel l="en" policy={cyclePageOf(listBody([])).policy} />));
  assert.match(fresh, /A second person approves each closing calendar\./);
  assert.match(fresh, /Default setting; it has not been changed\./);
});

test("the cycle page shows stage progress with dues, past-due counts and each customer's step state, and links to the bill run without close actions", () => {
  const d = cycleDetailOf(detailBody(), "bill-run-2027-01");
  const html = renderToStaticMarkup(<CycleBody l="en" detail={d} names={someNames} query={new URLSearchParams("lang=en")} more={false} moreFailed={false} onMore={noop} />);
  const text = visible(html);
  assert.match(text, /Closing steps for 2027-01/);
  assert.match(text, /No close is proposed\. Propose it in Bill runs once every customer is ready\. Open 2027-01 in Bill runs/);
  assert.match(html, /href="#\/billing-runs\/2027-01\?lang=en"/);
  assert.ok(text.indexOf("Charge approval") < text.indexOf("Invoice issue"));
  assert.match(text, /2027-02-04 18:00 UTC 3 business days after month end moved from 2027-02-03 18:00 UTC/);
  assert.match(text, /1 of 2/);
  assert.match(text, /North Holdings \(sample\) North managed cloud \(sample\) · sample-contract-01/);
  assert.match(html, /href="#\/closing\?cycle=bill-run-2027-01&amp;past=approve&amp;lang=en"><bdi dir="ltr" class="u02-ltr">1<\/bdi> past due<\/a>/);
  assert.match(text, /Past due since 2027-02-04 18:00 UTC/);
  assert.equal((html.match(/class="status-badge"/g) ?? []).length, 1);
  assert.match(text, /Not done/);
  assert.match(text, /Completed by sample-admin ?, 2027-02-02 09:00 UTC/);
  const filtered = visible(renderToStaticMarkup(<CycleBody l="en" detail={d} names={someNames} past="approve" query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
  assert.match(filtered, /Showing only customers past due on Charge approval\. Show all customers/);
  assert.match(filtered, /demo-contract-retail/);
  assert.doesNotMatch(filtered, /North Holdings/);
  assert.match(filtered, /1 shown; end of list/);
  const none = visible(renderToStaticMarkup(<CycleBody l="en" detail={d} names={someNames} past="issue" query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
  assert.match(none, /No customer shown here is past due on Invoice issue\./);
  assert.match(text, /Waiver waiting for approval/);
  assert.doesNotMatch(text, /Added by/);
  assert.doesNotMatch(html, /<button/);
  const closed = cycleDetailOf(detailBody({ ...closedCycle, stages: [], items: [] }), "bill-run-2026-12");
  const c2 = visible(renderToStaticMarkup(<CycleBody l="en" detail={closed} names={noNames} query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
  assert.match(c2, /approved by sample-admin2 at 2027-01-05 10:00 UTC ?\. 2 customers in the close\./);
});

test("every language renders the list and the cycle page without falling back to another language's words", () => {
  const d = cycleDetailOf(detailBody({}, policyChanged, "sample-contract-01"), "bill-run-2027-01");
  const page = cyclePageOf(listBody([cycle(), closedCycle]));
  const want = { en: [/Closing steps for/, /Show more customers/], ko: [/마감 단계/, /고객 더 보기/, /청구 승인/], ar: [/خطوات إقفال/, /عرض المزيد من العملاء/, /اعتماد الرسوم/] };
  for (const l of locales) {
    const body = visible(renderToStaticMarkup(<CycleBody l={l} detail={d} names={noNames} query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
    const list = visible(renderToStaticMarkup(<CycleTable l={l} cycles={page.cycles} next="" query={new URLSearchParams()} more={false} moreFailed={false} onMore={noop} />));
    for (const re of want[l]) assert.match(body, re, `${l} ${re}`);
    assert.doesNotMatch(body + list, /\{\w+\}/, l);
    if (l !== "en") assert.doesNotMatch(body + list, /Closing steps|Not proposed|Charge approval/, l);
  }
});
