import assert from "node:assert/strict";
import test from "node:test";
import { detailOf, detailPath, listOf, listPath, loadList } from "./hub-api";
import { accountsLine, addCustomerHref, approvalHref, chargeHref, detailHref, landingOf, listColumns, listHref, listScope, mergeRows, needsActionOrder, nextHref, periodOptions, showType } from "./hub-model";
import { detailBody, listBody } from "./hub-fixtures";
import { Malformed } from "../../../calculation/pages/billing-runs/runs-api";

const q = (s: string) => new URLSearchParams(s);

test("the list read keeps absent money absent, never zero, and reads the next action target", () => {
  const page = listOf(listBody());
  assert.equal(page.period, "2027-01");
  assert.equal(page.source, "oldest_open_run");
  assert.deepEqual(page.types, ["external_customer"]);
  const demo = page.rows.find((r) => r.id === "demo-customer")!;
  assert.equal(demo.charge, null);
  assert.equal(demo.chargeAbsent, "not_in_run");
  assert.deepEqual(demo.next, { code: "start_contract", kind: "customer", id: "demo-customer", period: "" });
  const north = page.rows.find((r) => r.id === "sample-le-north")!;
  assert.deepEqual(north.charge, [{ currency: "USD", amount: "6970.11", previous: "", change: "", changeAbsent: "" }]);
  assert.deepEqual(north.accounts, { charged: 1, total: 4, unknown: 0, truncated: false });
  assert.equal(north.inquiries.state, "unavailable");
  assert.equal(north.next?.code, "decide_approval");
});

test("a malformed body is refused rather than shown", () => {
  const bad = listBody();
  (bad.customers as Record<string, unknown>[])[0].charge = [{ currency: "usd", amount: "1" }];
  assert.throws(() => listOf(bad), Malformed);
  const wrongAmount = listBody();
  (wrongAmount.customers as Record<string, unknown>[])[1].charge = [{ currency: "USD", amount: "1e3" }];
  assert.throws(() => listOf(wrongAmount), Malformed);
  assert.throws(() => listOf({ ...listBody(), schema: 2 }), Malformed);
  const badId = detailBody();
  (badId.approvals as Record<string, unknown>[])[0].id = "a/b";
  assert.throws(() => detailOf(badId), Malformed);
});

test("the detail read keeps sections the server omitted as null and states unavailable sections", () => {
  const d = detailOf(detailBody());
  assert.equal(d.header.profiles[0].issuer.id, "sample-le-seller");
  assert.equal(d.header.profiles[0].payer?.id, "sample-le-north");
  assert.equal(d.summary?.margin?.[0].basis, "billed");
  assert.equal(d.accounts?.rows.length, 4);
  assert.equal(d.accounts?.rows[0].charged, "yes");
  assert.equal(d.accounts?.rows[1].reason, "no_charge_link");
  assert.equal(d.charges?.rows[0].contracts[0], "sample-contract-01");
  assert.equal(d.invoices.reason, "issuance_not_wired");
  const body = detailBody();
  delete body.summary;
  delete body.pricing;
  delete body.approvals;
  body.omitted_sections = ["money", "pricing", "approvals"];
  const narrow = detailOf(body);
  assert.equal(narrow.summary, null);
  assert.equal(narrow.pricing, null);
  assert.equal(narrow.approvals, null);
  assert.deepEqual(narrow.omitted, ["money", "pricing", "approvals"]);
});

test("read paths carry only the scope the server binds", async () => {
  assert.equal(listPath({ period: "", q: "", type: "", after: "" }), "/customers");
  assert.equal(listPath({ period: "2027-01", q: "north co", type: "all", after: "c/1" }), "/customers?period=2027-01&q=north+co&type=all&after=c%2F1");
  assert.equal(detailPath("sample-le-north", ""), "/customers/sample-le-north");
  assert.equal(detailPath("sample-le-north", "2026-12"), "/customers/sample-le-north?period=2026-12");
  const seen: string[] = [];
  await loadList({ read: async (p) => { seen.push(p); return listBody(); } }, { period: "", q: "x", type: "", after: "" });
  assert.deepEqual(seen, ["/customers?q=x"]);
});

test("the scope ignores invalid values and links keep the list scope and language", () => {
  assert.deepEqual(listScope(q("period=2027-13&type=bogus&q=%20north%20")), { period: "", q: "north", type: "" });
  const query = q("lang=ko&period=2027-01&q=north&type=all&row=x&view=accounts&foo=1");
  assert.equal(listHref(query, { row: null }), "#/customers?lang=ko&period=2027-01&q=north&type=all");
  assert.equal(listHref(query, { row: "a" }), "#/customers?lang=ko&period=2027-01&q=north&type=all&row=a");
  assert.equal(detailHref("sample-le-north", query), "#/customers/sample-le-north?lang=ko&period=2027-01&q=north&type=all");
  assert.equal(detailHref("sample-le-north", query, "accounts"), "#/customers/sample-le-north?lang=ko&period=2027-01&q=north&type=all&view=accounts");
  assert.equal(chargeHref("2027-01", "sample-contract-01", query), "#/billing-runs/2027-01/sample-contract-01?lang=ko");
  assert.equal(approvalHref("focus-2027-01-charge", "pending", query), "#/approvals?lang=ko&view=pending&approval-q=focus-2027-01-charge");
  assert.equal(approvalHref("x", "approved", q("")), "#/approvals?view=decisions&approval-q=x");
  assert.equal(addCustomerHref(query), "#/organizations?lang=ko&view=customer-setup");
});

test("tabs and the contract and pricing keys land on the documented place", () => {
  assert.deepEqual(landingOf(null), { tab: "summary", panel: null });
  assert.deepEqual(landingOf("charges"), { tab: "charges", panel: null });
  assert.deepEqual(landingOf("contract"), { tab: "summary", panel: "contract" });
  assert.deepEqual(landingOf("pricing"), { tab: "summary", panel: "pricing" });
  assert.deepEqual(landingOf("unknown"), { tab: "summary", panel: null });
});

test("every next action code links to the screen where it is done", () => {
  const query = q("lang=en");
  const next = (code: string, kind: string, id: string, period = "2027-01") => nextHref({ code, kind, id, period }, "cust-1", query);
  assert.equal(next("start_contract", "customer", "cust-1", ""), "#/contracts?lang=en&buyer=cust-1");
  assert.equal(next("add_to_bill_run", "bill_run", "2027-01"), "#/closing?lang=en");
  assert.equal(next("decide_approval", "approval", "ap-1"), "#/approvals?lang=en&view=pending&approval-q=ap-1");
  assert.equal(next("release_hold", "contract", "c-1"), "#/billing-runs/2027-01?lang=en&row=c-1");
  assert.equal(next("calculate_charge", "contract", "c-1"), "#/billing-runs/2027-01?lang=en&row=c-1");
  assert.equal(next("record_closing_approval", "contract", "c-1"), "#/billing-runs/2027-01?lang=en&row=c-1");
  assert.equal(next("request_approval", "candidate", "cand-1"), "#/billing-runs/2027-01?lang=en");
  assert.equal(next("something_new", "x", "y"), "");
});

test("the type column appears only when the list mixes types, and account counts keep unknown apart", () => {
  const page = listOf(listBody());
  assert.equal(showType(page), false);
  assert.equal(showType({ types: ["external_customer", "group_entity", "internal_unit"], rows: page.rows }), true);
  assert.equal(showType({ types: ["external_customer"], rows: [...page.rows, { ...page.rows[0], id: "u", type: "internal_unit" }] }), true);
  assert.deepEqual(accountsLine(null), { kind: "withheld" });
  assert.deepEqual(accountsLine({ charged: 0, total: 0, unknown: 0, truncated: false }), { kind: "none" });
  assert.deepEqual(accountsLine({ charged: 1, total: 3, unknown: 1, truncated: true }), { kind: "counted", charged: 1, total: 3, unknown: 1, truncated: true });
});

test("month options merge the served month and bill-run months newest first, and paging keeps rows unique", () => {
  assert.deepEqual(periodOptions("2027-01", ["2026-12", "bad", "2027-01"]), ["2027-01", "2026-12"]);
  assert.deepEqual(mergeRows([{ id: "a" }, { id: "b" }], [{ id: "b" }, { id: "c" }]).map((r) => r.id), ["a", "b", "c"]);
});

test("rows that need action come first in action order, then by name, and columns follow the width", () => {
  const row = (id: string, name: string, code: string | null) => ({ id, name, next: code ? { code, kind: "contract", id: "c", period: "2027-01" } : null });
  const ordered = needsActionOrder([row("a", "Zed", null), row("b", "Beta", "decide_approval"), row("c", "Alpha", "decide_approval"), row("d", "Delta", "release_hold"), row("e", "Echo", "start_contract")]);
  assert.deepEqual(ordered.map((r) => r.id), ["d", "c", "b", "e", "a"]);
  assert.deepEqual(listColumns("wide", false, false), ["name", "status", "charge", "accounts", "change", "next"]);
  assert.deepEqual(listColumns("mid", false, true), ["name", "type", "status", "charge", "accounts", "next"]);
  assert.deepEqual(listColumns("wide", true, false), ["name", "status", "charge", "accounts", "next"]);
});

test("operations search, detail and reset keep only validated return context", () => {
  const query = new URLSearchParams("lang=ko&practice=1&portfolio=msp&returnMonth=2026-02&after=old&row=other");
  const search = listHref(query, { q: "Demo Retail", row: null });
  const params = new URLSearchParams(search.split("?")[1]);
  assert.equal(params.get("q"), "Demo Retail");
  assert.equal(params.has("row"), false);
  assert.equal(params.has("after"), false);
  for (const url of [search, detailHref("retail", params, "accounts"), listHref(params, { q: null })]) {
    const next = new URLSearchParams(url.split("?")[1]);
    assert.equal(next.get("practice"), "1");
    assert.equal(next.get("portfolio"), "msp");
    assert.equal(next.get("returnMonth"), "2026-02");
  }
  assert.equal(listHref(new URLSearchParams("practice=1&portfolio=other&returnMonth=2026-13")), "#/customers?practice=1");
  assert.equal(listHref(new URLSearchParams("portfolio=msp&returnMonth=2026-02")), "#/customers");
});
