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

const visible = (html: string) => html.replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const session = (profile: unknown): Session => ({ user: "u", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) => renderToStaticMarkup(<ServiceContext.Provider value={{ session: session(profile), signOut: noop }}>{node}</ServiceContext.Provider>);
const loaded = () => ({ ...reportOf(body()), partial: false });
const amounts = (html: string) => [...html.matchAll(/class="amount-value">([^<]*)</g)].map((m) => m[1]).join("|");

test("final and provisional stay apart, absent figures are words, and amounts go through the shared component", () => {
  const html = within("msp", <ReportView l="en" report={loaded()} by="month" params={new URLSearchParams("lang=en")} selected="" onClose={noop} />);
  const text = visible(html);
  assert.match(text, /Final totals 3 calculations/);
  assert.match(text, /Provisional totals 1 calculations/);
  assert.match(html, /class="amount"/);
  assert.match(text, /Show exact value 12\.005/);
  assert.match(text, /Not applicable Internal chargeback is not a sale\./);
  assert.match(text, /Charged back \(rated\)/);
  assert.match(text, /No percentage: the charge is zero or negative\./);
  assert.match(text, /The recorded conversion does not add up\. Check the bill run for this month\./);
  assert.match(amounts(html), /20,250\|20,100\|120\|30\|1/);
  assert.match(text, /USD, not converted/);
  assert.match(text, /No bill run for 2026-09\. Not calculated; this is not a zero\./);
  assert.match(text, /Figures for 2026-11 cannot be rebuilt/);
  assert.match(text, /2026-10 Final 2 customers 1 waived/);
  assert.match(text, /2026-12 Provisional 1 customers 1 waived Waived \(live\)/);
  assert.doesNotMatch(text, /2026-10 Final 2 customers 1 waived Waived \(live\)/);
  assert.match(html, /href="#\/reports\?lang=en&amp;row=final%3A2026-10"/);
});

test("the three modes give identical amounts and change only the party nouns", () => {
  const view = (profile: string) => within(profile, <ReportView l="en" report={withRows(loaded(), "customer", [customerRow("le-1", "North (sample)", loaded().rows[0].figures)])} by="customer" params={new URLSearchParams()} selected="" onClose={noop} />);
  const msp = view("msp"), enterprise = view("single_enterprise"), group = view("group");
  assert.equal(amounts(msp), amounts(enterprise));
  assert.equal(amounts(msp), amounts(group));
  assert.match(visible(msp), /Customer Basis Currency Cost Charge \(rated\) Margin Margin %/);
  assert.match(visible(enterprise), /Department Basis Currency Cost Charge \(rated\) Margin Margin %/);
  assert.match(visible(group), /Group company Basis/);
  assert.match(visible(msp), /North \(sample\) le-1/);
});

test("Korean and Arabic render the same figures, with Arabic amounts isolated left to right", () => {
  const ko = within("msp", <ReportView l="ko" report={loaded()} by="month" params={new URLSearchParams()} selected="" onClose={noop} />);
  const ar = within("msp", <ReportView l="ar" report={loaded()} by="month" params={new URLSearchParams()} selected="" onClose={noop} />);
  assert.match(visible(ko), /확정 합계/);
  assert.match(visible(ko), /잠정 합계/);
  assert.match(visible(ar), /الإجماليات النهائية/);
  assert.match(ar, /<bdi dir="ltr" class="amount-value">20,250<\/bdi>/);
  assert.equal(amounts(ko), amounts(ar));
});

test("margin columns hide when no group in scope has a margin, and an empty filter says so", () => {
  const report = loaded();
  const chargeback = { ...report.rows[0].figures, margin: [report.rows[0].figures.margin[1]] };
  const hidden = visible(within("single_enterprise", <ReportView l="en" report={{ ...withRows(report, "month", [{ ...report.rows[0], figures: chargeback }]), totals: { final: chargeback, provisional: emptyFigures() } }} by="month" params={new URLSearchParams()} selected="" onClose={noop} />));
  assert.doesNotMatch(hidden, /Margin %/);
  assert.match(hidden, /Margin applies only to resale sales, and none are in this scope\./);
  assert.doesNotMatch(hidden, /Provisional totals/);
  const empty = visible(within("msp", <ReportView l="en" report={{ ...withRows(report, "provider", []), totals: { final: emptyFigures(), provisional: emptyFigures() } }} by="provider" params={new URLSearchParams()} selected="" onClose={noop} />));
  assert.match(empty, /No calculated charges match these filters\./);
  assert.doesNotMatch(empty, /0\.00/);
});

test("the detail pane drills into the other dimensions, links the bill-run month and sets out the FX equation", () => {
  const html = within("msp", <ReportView l="en" report={loaded()} by="month" params={new URLSearchParams("lang=en")} selected="final:2026-10" onClose={noop} />);
  const text = visible(html);
  assert.match(text, /Back to the report/);
  assert.match(text, /Details for 2026-10 · Final/);
  assert.match(html, /href="#\/reports\?lang=en&amp;view=customer&amp;from=2026-10&amp;to=2026-10"/);
  assert.match(html, /href="#\/reports\?lang=en&amp;view=provider&amp;from=2026-10&amp;to=2026-10"/);
  assert.match(text, /Converted at quoted rate \+ Spread \+ FX fee = Billed total/);
  assert.match(text, /Already inside the billed total; never added again\./);
  assert.match(text, /Evidence Rate snapshots snap-dec/);
  assert.match(html, /href="#\/billing-runs\/2026-10\?lang=en"/);
  assert.match(text, /Contract-level detail is on the bill run for that month\./);
  assert.match(html, /href="#\/exchange-rates\?lang=en&amp;view=charges"/);
  assert.match(html, /id="r01-open-final:2026-10"[^>]*aria-current="true"/);
  const enterprise = visible(within("single_enterprise", <ReportView l="en" report={loaded()} by="month" params={new URLSearchParams()} selected="final:2026-10" onClose={noop} />));
  assert.match(enterprise, /Open the 2026-10 chargeback run/);
});
