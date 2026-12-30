import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Session } from "../../../../service/api";
import { ServiceContext } from "../../../../service/context";
import { reportOf } from "./api";
import { body, customerRow, emptyFigures, withRows } from "./fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { ReportView } = await import("./Live");

const visible = (html: string) => html.replace(/<span class="amount-meaning[^"]*">[^<]*<\/span>/g, "").replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const session = (profile: unknown): Session => ({ user: "u", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) => renderToStaticMarkup(<ServiceContext.Provider value={{ session: session(profile), signOut: noop }}>{node}</ServiceContext.Provider>);
const loaded = () => ({ ...reportOf(body()), partial: false });
const amounts = (html: string) => [...html.matchAll(/class="amount-value">([^<]*)</g)].map((m) => m[1]).join("|");

test("final and provisional stay apart, absent figures are words, and amounts go through the shared component", () => {
  const html = within("msp", <ReportView l="en" report={loaded()} by="month" params={new URLSearchParams("lang=en")} selected="" onClose={noop} />);
  const text = visible(html);
  assert.match(text, /Final 3 calculations Currency USD Cost \(billed\) BilledCost USD 12\.00/);
  assert.match(text, /Provisional · can still change 1 calculations/);
  assert.match(text, /Waived \(live\) USD 4\.50/);
  assert.match(html, /class="amount"/);
  assert.match(text, /Show exact value 12\.005/);
  assert.doesNotMatch(html, /planned/i);
  assert.match(text, /Not applicable Internal cost allocation is not a sale\./);
  assert.match(text, /Calculated internal share/);
  assert.match(text, /No percentage: the charge is zero or negative\./);
  assert.match(text, /The recorded conversion does not add up\. Check the bill run for this month\./);
  assert.match(text, /Month Currencies Converted at quoted rate Spread FX fee Billed before adjustments/);
  assert.match(amounts(html), /20,100\|120\|30\|20,250/);
  assert.doesNotMatch(text, /Basis Currency/);
  assert.match(text, /USD, not converted/);
  assert.match(text, /Cost FX: Not applicable\. Cost is not converted\./);
  assert.match(text, /Months 2026-09 No bill run No bill run for 2026-09\. Not calculated; this is not a zero\. 2026-10 Final · 2 customers · 1 waived 2026-11 Unavailable Figures for 2026-11 cannot be rebuilt/);
  assert.match(html, /2026-12<\/bdi><span>Provisional · 1 customers · 1 waived<\/span>/);
  assert.match(html, /<tr class="r01-group"><th scope="colgroup" colSpan="6">Final<\/th><\/tr>/i);
  assert.match(html, /href="#\/reports\?lang=en&amp;row=final%3A2026-10"/);
  assert.match(html, /2026-10<\/bdi><span class="r01-sr">, details, Final<\/span>/);
});

test("the three modes give identical amounts and change only the party nouns", () => {
  const view = (profile: string) => within(profile, <ReportView l="en" report={withRows(loaded(), "customer", [customerRow("le-1", "North (sample)", loaded().rows[0].figures)])} by="customer" params={new URLSearchParams()} selected="" onClose={noop} />);
  const msp = view("msp"), enterprise = view("single_enterprise"), group = view("group");
  assert.equal(amounts(msp), amounts(enterprise));
  assert.equal(amounts(msp), amounts(group));
  assert.match(visible(msp), /Customer Currency Cost Rated charges Margin before adjustments Margin %/);
  assert.match(visible(enterprise), /Department Currency Cost Rated charges Margin before adjustments Margin %/);
  assert.match(visible(group), /Group company Currency/);
  assert.match(visible(msp), /North \(sample\) , details, Provisional le-1/);
});

test("Korean and Arabic render the same figures, with Arabic amounts isolated left to right", () => {
  const ko = within("msp", <ReportView l="ko" report={loaded()} by="month" params={new URLSearchParams()} selected="" onClose={noop} />);
  const ar = within("msp", <ReportView l="ar" report={loaded()} by="month" params={new URLSearchParams()} selected="" onClose={noop} />);
  assert.match(visible(ko), /확정 계산 3건/);
  assert.match(visible(ko), /잠정 · 바뀔 수 있음/);
  assert.match(visible(ar), /نهائي/);
  assert.match(ar, /<bdi dir="ltr" class="amount-value">20,250<\/bdi>/);
  assert.equal(amounts(ko), amounts(ar));
});

test("margin columns hide when no group in scope has a margin, and an empty filter says so", () => {
  const report = loaded();
  const chargeback = { ...report.rows[0].figures, margin: [report.rows[0].figures.margin[1]] };
  const hidden = visible(within("single_enterprise", <ReportView l="en" report={{ ...withRows(report, "month", [{ ...report.rows[0], figures: chargeback }]), totals: { final: chargeback, provisional: emptyFigures() } }} by="month" params={new URLSearchParams()} selected="" onClose={noop} />));
  assert.doesNotMatch(hidden, /Margin %/);
  assert.match(hidden, /Margin: Not applicable\. Margin applies only to resale sales, and none are in this scope\./);
  assert.doesNotMatch(hidden, /Provisional totals/);
  const empty = visible(within("msp", <ReportView l="en" report={{ ...withRows(report, "provider", []), totals: { final: emptyFigures(), provisional: emptyFigures() } }} by="provider" params={new URLSearchParams()} selected="" onClose={noop} />));
  assert.match(empty, /No calculated charges match these filters\./);
  assert.doesNotMatch(empty, /0\.00/);
});

test("the detail pane drills into the other dimensions, links the bill-run month and sets out the FX equation on the row's basis", () => {
  const html = within("msp", <ReportView l="en" report={loaded()} by="month" params={new URLSearchParams("lang=en")} selected="final:2026-10" onClose={noop} />);
  const text = visible(html);
  assert.match(text, /Close details/);
  assert.match(html, /<h3 id="r01-detail-title" tabindex="-1">/i);
  assert.match(text, /Details for 2026-10 · Final/);
  assert.match(html, /href="#\/reports\?lang=en&amp;view=customer&amp;from=2026-10&amp;to=2026-10"/);
  assert.match(html, /href="#\/reports\?lang=en&amp;view=provider&amp;from=2026-10&amp;to=2026-10"/);
  assert.match(text, /Converted at quoted rate \+ Spread \+ FX fee = Billed total/);
  assert.match(text, /Line rounding \(included\): KRW 1 .*Already inside the billed total; never added again\./);
  assert.match(text, /Evidence Rate snapshots snap-dec/);
  assert.match(html, /href="#\/billing-runs\/2026-10\?lang=en"/);
  assert.match(text, /Contract-level detail is on the bill run for that month\./);
  assert.match(html, /href="#\/exchange-rates\?lang=en&amp;view=records&amp;fx=charges"/);
  assert.match(text, /FX records › Converted charges Opening it needs the installation-administrator right\./);
  assert.match(html, /id="r01-open-final:2026-10"[^>]*aria-current="true"/);
  const report = loaded();
  const provisional = { ...report.rows[1], figures: report.rows[0].figures };
  const open = within("msp", <ReportView l="en" report={withRows(report, "month", [provisional])} by="month" params={new URLSearchParams()} selected="provisional:2026-12" onClose={noop} />);
  const equation = open.slice(open.indexOf('class="r01-equation"'));
  assert.doesNotMatch(equation, /Sales, final|Sales, planned/);
  assert.match(visible(open), /Details for 2026-12 · Provisional · can still change/);
  const enterprise = visible(within("single_enterprise", <ReportView l="en" report={loaded()} by="month" params={new URLSearchParams()} selected="final:2026-10" onClose={noop} />));
  assert.match(enterprise, /Open the 2026-10 internal cost run/);
  const ko = visible(within("msp", <ReportView l="ko" report={loaded()} by="month" params={new URLSearchParams()} selected="final:2026-10" onClose={noop} />));
  assert.match(ko, /요율 적용액/);
  assert.match(ko, /환율 스냅샷/);
  assert.match(ko, /환율 운영 기록 › 환산된 청구 후보/);
  assert.match(ko, /청구 항목 금액 처리 차이\(포함됨\)/);
  const ar = visible(within("group", <ReportView l="ar" report={withRows(report, "customer", [customerRow("le-1", "North", report.rows[0].figures)])} by="customer" params={new URLSearchParams()} selected="" onClose={noop} />));
  assert.match(ar, /إجمالي الفوترة قبل التسويات/);
  assert.match(ar, /شركة المجموعة/);
});
