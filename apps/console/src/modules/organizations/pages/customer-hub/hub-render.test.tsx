import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { detailOf, listOf } from "./hub-api";
import { detailBody, listBody } from "./hub-fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { ListTable, ScopeBar } = await import("./List");
const { CustomerHeader, SummaryBody } = await import("./Summary");
const { AccountsTab, ApprovalsTab, ChargesTab, InterimTab } = await import("./DetailTabs");

const visible = (html: string) => html.replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
const query = new URLSearchParams("lang=en");
const noop = () => undefined;

function table(l: (typeof locales)[number], page = listOf(listBody()), opts: { wide?: boolean; narrow?: boolean; selected?: string; next?: string } = {}) {
  return renderToStaticMarkup(
    <ListTable l={l} page={page} rows={page.rows} next={opts.next ?? ""} query={new URLSearchParams("lang=" + l)} wide={!!opts.wide} narrow={!!opts.narrow} selected={opts.selected ?? ""} more="idle" onMore={noop} />,
  );
}

test("the list shows accounts, charge per currency, status, inquiries as not available and a deep-linked next action", () => {
  const html = table("en");
  const text = visible(html);
  assert.match(text, /Name Accounts Charge, 2027-01 Change from last month Status in the bill run Open inquiries Next action/);
  assert.doesNotMatch(text, /\bType\b/);
  assert.match(text, /North Holdings \(sample\) 1 of 4 charged 6,970\.11 USD No previous bill run to compare In review Not available yet Decide the approval/);
  assert.match(html, /href="#\/approvals\?lang=en&amp;view=pending&amp;approval-q=focus-2027-01-charge"/);
  assert.match(text, /Demo Customer No accounts found Not in this month's bill run/);
  assert.match(html, /href="#\/contracts\?lang=en&amp;buyer=demo-customer"/);
  assert.match(text, /Add to the 2027-01 bill run/);
  assert.match(html, /href="#\/closing\?lang=en"/);
  assert.match(text, /6 shown; end of list/);
  assert.doesNotMatch(text, /\b0\.00 USD/);
  assert.match(html, /href="#\/customers\/sample-le-north\?lang=en"/);
});

test("on wide screens a row opens the summary pane, and a mixed workspace shows the Type column", () => {
  const wide = table("en", undefined, { wide: true, selected: "sample-le-north" });
  assert.match(wide, /href="#\/customers\?lang=en&amp;row=sample-le-north"/);
  assert.match(wide, /aria-current="true"/);
  assert.doesNotMatch(visible(wide), /Open inquiries/);
  const body = listBody();
  body.types = ["external_customer", "group_entity", "internal_unit"];
  (body.customers as Record<string, unknown>[])[0].type = "internal_unit";
  const text = visible(table("en", listOf(body)));
  assert.match(text, /Name Type Accounts/);
  assert.match(text, /Internal unit/);
});

test("withheld money, unknown accounts, partial charges, waived amounts and change reasons are stated in words", () => {
  const body = listBody();
  const rows = body.customers as Record<string, unknown>[];
  delete rows[1].charge;
  delete rows[1].accounts;
  rows[2].charge = [{ currency: "USD", amount: "10", previous: "8", change: "2" }, { currency: "EUR", amount: "5", change_absent: "not_in_previous_period" }];
  rows[2].charge_partial = ["held"];
  rows[2].waived = [{ currency: "USD", amount: "3" }];
  rows[3].accounts = { charged: 1, total: 3, unknown: 2, truncated: true };
  body.omitted_sections = ["money"];
  body.next = "cursor";
  const text = visible(table("en", listOf(body), { next: "cursor" }));
  assert.match(text, /Demo Fintech Ltd\. \(synthetic\) Not shown: needs the bill-run read right Not shown: needs the bill-run read right/);
  assert.match(text, /10\.00 USD 5\.00 EUR Waived 3\.00 USD Not final: includes a charge on hold \+2\.00 USD EUR New this month in this currency/);
  assert.match(text, /1 of 3 charged 2 unknown more may exist/);
  assert.match(text, /6 of 6 shown/);
  assert.match(text, /Show more customers/);
});

test("narrow screens use a stacked list with name, status, charge and next action", () => {
  const html = table("en", undefined, { narrow: true });
  assert.match(html, /<ul class="o04-stack"/);
  assert.doesNotMatch(html, /<table/);
  assert.match(visible(html), /North Holdings \(sample\) In review 6,970\.11 USD Decide the approval/);
});

test("the scope bar shows the month source, search and the type filter in every language", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<ScopeBar l={l} query={new URLSearchParams("lang=" + l)} page={listOf(listBody())} periods={["2026-12"]} busy={false} onRefresh={noop} />);
    assert.match(html, /role="search"/);
    assert.match(html, /<option value="2026-12">2026-12<\/option>/);
    assert.match(html, /value="internal_unit"/);
  }
  const en = visible(renderToStaticMarkup(<ScopeBar l="en" query={query} page={listOf(listBody())} periods={[]} busy={false} onRefresh={noop} />));
  assert.match(en, /Showing 2027-01 ?: Oldest open month/);
  assert.match(en, /Default list \(External customer\)/);
});

test("the header names the legal entity and the billing profile from issuer to buyer to payer with currency", () => {
  const d = detailOf(detailBody());
  const text = visible(renderToStaticMarkup(<CustomerHeader l="en" header={d.header} titleId="t" />));
  assert.match(text, /North Holdings \(sample\) External customer/);
  assert.match(text, /Legal entity North Holdings \(sample\)/);
  assert.match(text, /Issuer → buyer → payer/);
  assert.match(text, /Sample Seller Ltd \(sample\) → North Holdings \(sample\) → North Holdings \(sample\) · Invoice · USD/);
  assert.match(text, /Currency USD/);
  const body = detailBody();
  ((body.customer as Record<string, unknown>).billing_profiles as Record<string, unknown>[])[0].payer = null;
  assert.match(visible(renderToStaticMarkup(<CustomerHeader l="en" header={detailOf(body).header} titleId="t" />)), /→ payer not set/);
});

test("the summary states money with basis, run status, next action and the contract and pricing panels with links", () => {
  const html = renderToStaticMarkup(<SummaryBody l="en" detail={detailOf(detailBody())} query={query} />);
  const text = visible(html);
  assert.match(text, /Money for 2027-01/);
  assert.match(text, /No previous bill run to compare/);
  assert.match(text, /Charge 6,970\.11 USD Cost \(billed cost\) 6,970\.11 USD Margin 0\.00 USD Margin % 0\.00%/);
  assert.match(text, /Decide the approval/);
  assert.match(text, /Status in the 2027-01 bill run In review This customer In review/);
  assert.match(text, /North managed cloud \(sample\) In review None/);
  assert.match(html, /href="#\/billing-runs\/2027-01\?lang=en"/);
  assert.match(html, /id="o04-panel-contract"/);
  assert.match(html, /id="o04-panel-pricing"/);
  assert.match(text, /North managed cloud \(sample\) Active Start 2026-01-01 End No end date Currency USD Billing cycle Monthly/);
  assert.match(text, /Payment terms Not available yet Payment terms come with invoices, which are not connected yet\./);
  assert.match(html, /href="#\/contracts\?lang=en&amp;contract=sample-contract-01"/);
  assert.match(text, /Applied rule focus-2027-01-policy ?, version 1 Rounding Half to even Cost basis billed cost/);
  assert.match(html, /href="#\/rates\?lang=en&amp;view=rates"/);
});

test("a withheld pricing or money section says why instead of showing zero", () => {
  const body = detailBody();
  delete body.pricing;
  delete body.summary;
  body.omitted_sections = ["money", "pricing"];
  const text = visible(renderToStaticMarkup(<SummaryBody l="en" detail={detailOf(body)} query={query} />));
  assert.match(text, /Pricing is not shown: it needs the cost-view right\./);
  assert.match(text, /Not shown: needs the bill-run read right/);
  assert.doesNotMatch(text, /0\.00 USD/);
  const waived = detailBody();
  const s = waived.summary as Record<string, unknown>;
  delete s.charge;
  s.margin = [];
  s.charge_absent = "waived";
  s.waived = [{ currency: "USD", amount: "12.5" }];
  s.charge_partial = ["not_calculated"];
  const wt = visible(renderToStaticMarkup(<SummaryBody l="en" detail={detailOf(waived)} query={query} />));
  assert.match(wt, /Waived Waived 12\.50 USD Not final: some charges are not calculated yet/);
});

test("accounts show provider, attribution, data per month and charged with its reason, keeping unknown distinct", () => {
  const body = detailBody();
  const rows = (body.accounts as Record<string, unknown>).rows as Record<string, unknown>[];
  rows[3].charged = "unknown";
  rows[3].charged_reason = "charge_links_unavailable";
  rows[3].data = [{ period: "2027-01", state: "unknown" }];
  const text = visible(renderToStaticMarkup(<AccountsTab l="en" detail={detailOf(body)} />));
  assert.match(text, /Provider Account Assigned Data per month Charged/);
  assert.match(text, /sample-provider-01 111122223333 No assignment; found in a charge link or calculation 2027-01 Received Yes In the current calculation/);
  assert.match(text, /Account 01 \(sample\) sample-acct-01 2026-01-01 to now, via sample-unit-north-ops 2027-01 Not received No Not set up for charging/);
  assert.match(text, /2026-01-01 to 2026-10-01, via sample-unit-north-ops 2026-10-01 to now, via sample-unit-north-data/);
  assert.match(text, /2027-01 Unknown Unknown Charge links could not be read/);
  const withheld = detailBody();
  withheld.omitted_sections = ["account_data"];
  assert.match(visible(renderToStaticMarkup(<AccountsTab l="en" detail={detailOf(withheld)} />)), /Not shown: needs the data read right/);
});

test("charges list one row per month linking the B08 charge explanation, and approvals link B09", () => {
  const d = detailOf(detailBody());
  const html = renderToStaticMarkup(<ChargesTab l="en" detail={d} query={query} names={new Map([["sample-contract-01", "North managed cloud (sample)"]])} />);
  assert.match(visible(html), /2027-01 In review 6,970\.11 USD Cost \(billed cost\) 6,970\.11 USD Margin 0\.00 USD · 0\.00% Explain North managed cloud \(sample\)/);
  assert.match(html, /href="#\/billing-runs\/2027-01\/sample-contract-01\?lang=en"/);
  const ap = renderToStaticMarkup(<ApprovalsTab l="en" detail={d} query={query} />);
  assert.match(visible(ap), /focus-2027-01-charge Charge Waiting for a decision 6,970\.11 USD/);
  assert.match(ap, /href="#\/approvals\?lang=en&amp;view=pending&amp;approval-q=focus-2027-01-charge"/);
});

test("invoices and inquiries show the interim panel with the server's reason in every language", () => {
  const d = detailOf(detailBody());
  for (const l of locales) {
    for (const which of ["invoices", "inquiries"] as const) {
      const html = renderToStaticMarkup(<InterimTab l={l} which={which} state={d[which]} query={new URLSearchParams("lang=" + l)} />);
      assert.match(html, new RegExp(`data-interim="O04:${which}"`));
      assert.doesNotMatch(visible(html), /S7\.|HYB-|_not_wired/);
    }
  }
  const en = visible(renderToStaticMarkup(<InterimTab l="en" which="invoices" state={d.invoices} query={query} />));
  assert.match(en, /This page isn't available yet\. This tab will show this customer's invoices and corrections\./);
  assert.match(en, /Reason: Invoices are not connected in this build yet\./);
});

test("Korean and Arabic render every section without English fallbacks for the main labels", () => {
  const d = detailOf(detailBody());
  const ko = visible(renderToStaticMarkup(<SummaryBody l="ko" detail={d} query={new URLSearchParams("lang=ko")} />));
  assert.match(ko, /2027-01 금액/);
  assert.match(ko, /승인 결정/);
  assert.match(ko, /계약에서 열기/);
  const ar = visible(table("ar"));
  assert.match(ar, /البتّ في الاعتماد/);
  assert.match(ar, /غير متاح بعد/);
  assert.doesNotMatch(ar, /Not available yet|Decide the approval/);
});
