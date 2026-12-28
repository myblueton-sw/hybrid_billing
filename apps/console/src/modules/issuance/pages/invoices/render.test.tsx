import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Session } from "../../../../service/api";
import type { AdminClient } from "../../../../service/admin";
import { ServiceContext } from "../../../../service/context";
import { documents, inspection, loadedRun, runRow, summaryRow } from "./fixtures";
import { runLinkOf } from "./model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { ListTable, ScopeBar } = await import("./List");
const { DocumentBody } = await import("./Detail");
const { RecordIssued } = await import("./Record");

const visible = (html: string) => html.replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const session = (profile: unknown): Session => ({ user: "u", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) => renderToStaticMarkup(<ServiceContext.Provider value={{ session: session(profile), signOut: noop }}>{node}</ServiceContext.Provider>);
const docs = () => ({ rows: documents(), count: 4, snapshot: "s".repeat(64) });
const read = () => loadedRun([runRow("sample-contract-01", "open"), runRow("sample-contract-02", "done", "done", "invoiced")]);
const api = {} as AdminClient;

test("the list shows the latest month's documents with review state, total, bill-run state and the charge link", () => {
  const html = within("msp", <ListTable l="en" docs={docs()} run={read()} query={new URLSearchParams("lang=en")} width="wide" />);
  const text = visible(html);
  assert.match(text, /Invoices, 2026-11 View issuance drafts/);
  assert.match(html, /<details class="i01-reference"><summary>Document ID<\/summary>/);
  assert.match(text, /Customer Review state Total Bill run Source charge/);
  assert.match(text, /North Holdings \(sample\) Document ID draft-north-01 Approved 16\.00 USD Not recorded Not recorded as issued yet Charge explanation sample-contract-01/);
  assert.match(text, /South Trading \(sample\) Document ID draft-south-01 In review 1,234\.56 EUR Recorded as issued/);
  assert.match(html, /title="1234\.565 EUR"/);
  assert.match(text, /sample-le-east Document ID draft-east-01 Waiting for review 50\.00 USD Unknown: no source contract Source charge not recorded on this document/);
  assert.match(html, /href="#\/billing-runs\/2026-11\/sample-contract-01\?lang=en"/);
  assert.match(html, /href="#\/invoices\/draft-north-01\?lang=en"/);
  assert.match(text, /3 shown; end of list/);
  assert.match(text, /Approved total by currency 16\.00 USD Currencies are never added together\. 2 documents that are not approved are not included\./);
  assert.doesNotMatch(text, /draft-north-00/);
});

test("the narrow list stacks each document and an empty workspace says documents are not zero", () => {
  const stacked = visible(within("msp", <ListTable l="en" docs={docs()} run={read()} query={new URLSearchParams("period=2026-10")} width="narrow" />));
  assert.match(stacked, /Invoices, 2026-10 View issuance drafts North Holdings \(sample\) Document ID draft-north-00 Approved 7\.50 USD/);
  const empty = visible(within("msp", <ListTable l="en" docs={{ rows: [], count: 0, snapshot: "s".repeat(64) }} run={null} query={new URLSearchParams()} width="wide" />));
  assert.match(empty, /No documents yet\..*This is not a zero amount\./);
});

test("the scope bar offers the month and a customer filter only when it can narrow the list", () => {
  const html = within("msp", <ScopeBar l="en" query={new URLSearchParams()} docs={docs()} busy={false} onRefresh={noop} />);
  assert.match(html, /aria-label="2026-11" aria-current="date"/);
  assert.match(html, /aria-label="2026-10"/);
  assert.match(visible(html), /Latest billing month \(2026-11\) Customer All customers \(3\)/);
  const one = visible(within("msp", <ScopeBar l="en" query={new URLSearchParams("period=2026-10")} docs={docs()} busy={false} onRefresh={noop} />));
  assert.match(one, /Customer: North Holdings \(sample\)/);
  assert.doesNotMatch(one, /All customers/);
});

test("mode labels change the nouns, never the amounts or the actions", () => {
  const base = visible(within("msp", <ListTable l="en" docs={docs()} run={read()} query={new URLSearchParams()} width="wide" />));
  const enterprise = visible(within("single_enterprise", <ListTable l="en" docs={docs()} run={read()} query={new URLSearchParams()} width="wide" />));
  const group = visible(within("group", <ListTable l="en" docs={docs()} run={read()} query={new URLSearchParams()} width="wide" />));
  assert.match(enterprise, /Chargeback statements, 2026-11 View issuance drafts Department Review state Total Chargeback run Source charge/);
  assert.match(group, /Invoices and internal statements, 2026-11 View issuance drafts Group company Review state Total Bill run Source charge/);
  const amounts = (s: string) => s.match(/[\d,]+\.\d+ (USD|EUR)/g);
  assert.deepEqual(amounts(enterprise), amounts(base));
  assert.deepEqual(amounts(group), amounts(base));
  for (const l of ["ko", "ar"] as const) {
    const html = within("single_enterprise", <ListTable l={l} docs={docs()} run={read()} query={new URLSearchParams()} width="wide" />);
    assert.match(visible(html), l === "ko" ? /2026-11 내부 비용 청구 명세서/ : /كشوف التحميل الداخلي للتكاليف، 2026-11/);
  }
});

test("the detail links the document to its charge, says lines are not traced yet and lists the lines", () => {
  const row = summaryRow();
  const link = runLinkOf(read(), row.contract);
  const html = within("msp", <DocumentBody l="en" row={row} inspection={inspection()} link={link} query={new URLSearchParams("lang=en")} more="idle" onMore={noop} action={null} />);
  const text = visible(html);
  assert.match(text, /North Holdings \(sample\) · 2026-11/);
  assert.match(text, /Total 16\.00 USD Review state Approved/);
  assert.match(text, /Submission and review Submitted by/);
  assert.match(text, /Issue date 2026-11-16 Due date 2026-12-16 Payment term Net 30 days/);
  assert.match(text, /This document was drafted from the North Holdings \(sample\) charge for 2026-11\./);
  assert.match(html, /href="#\/billing-runs\/2026-11\/sample-contract-01\?lang=en"/);
  assert.match(text, /The document traces to the charge as a whole\. Its lines are not yet traced to individual charge lines\./);
  assert.match(text, /Product, service or item Type Amount Cloud usage, November 2026 Line 1 Charge 15\.00 USD Synthetic tax Line 2 Tax 1\.00 USD/);
  assert.match(text, /Line sums Subtotal before tax 15\.00 USD Tax lines 1\.00 USD Document total 16\.00 USD/);
  assert.doesNotMatch(text, /do not add up/);
  assert.match(text, /Charge Compare the total of lines that are not tax with the charge in the charge explanation\.|Compare the total of lines that are not tax/);
  assert.match(text, /All 2 lines shown/);
  assert.match(text, /Bill run Not recorded as issued yet Open the 2026-11 bill run/);
  assert.match(text, /Charge candidate candidate-north-01/);
  for (const l of ["ko", "ar"] as const) {
    const t = visible(within("msp", <DocumentBody l={l} row={row} inspection={inspection({ next: "1", count: 12 })} link={link} query={new URLSearchParams()} more="idle" onMore={noop} action={null} />));
    assert.match(t, l === "ko" ? /모든 항목을 불러오면 항목 합계가 표시됩니다\. 전체 12개 항목 중 2개 표시 항목 더 보기/ : /تظهر مجاميع البنود عند تحميل كل البنود\. عُرض 2 من 12 بندًا عرض مزيد من البنود/);
  }
});

test("record as issued is a primary action for an open item, the same action replaces stale evidence, and blocked states say why", () => {
  const row = summaryRow();
  const open = visible(within("msp", <RecordIssued l="en" api={api} row={row} inspection={inspection()} link={runLinkOf(read(), row.contract)} revision="r-1" query={new URLSearchParams()} onDone={noop} onReload={noop} />));
  assert.match(open, /^ ?Record as issued for the bill run Needs the closing-operator right\. The server checks it again when you record\. ?$/);
  const doneLink = runLinkOf(loadedRun([runRow("sample-contract-01", "done", "done", "invoiced")]), row.contract);
  const done = visible(within("msp", <RecordIssued l="en" api={api} row={row} inspection={inspection()} link={doneLink} revision="r-1" query={new URLSearchParams()} onDone={noop} onReload={noop} />));
  assert.match(done, /Who recorded it and when is in the bill run history \. If closing reports that the issue evidence is stale, record this document again : the same action replaces the stale evidence\. Needs the closing-operator right\./);
  assert.doesNotMatch(done, /data-variant/);
  const review = visible(within("msp", <RecordIssued l="en" api={api} row={summaryRow({ review_state: "prepared" })} inspection={inspection()} link={runLinkOf(read(), row.contract)} revision="r-1" query={new URLSearchParams()} onDone={noop} onReload={noop} />));
  assert.match(review, /Only an approved document can be recorded as issued\./);
  assert.doesNotMatch(review, /<button/);
  const approve = visible(within("msp", <RecordIssued l="en" api={api} row={row} inspection={inspection()} link={runLinkOf(loadedRun([runRow("sample-contract-01", "open", "open")]), row.contract)} revision="r-1" query={new URLSearchParams()} onDone={noop} onReload={noop} />));
  assert.match(approve, /Record the charge approval in the bill run first/);
  const norev = visible(within("msp", <RecordIssued l="en" api={api} row={row} inspection={inspection()} link={runLinkOf(read(), row.contract)} revision="" query={new URLSearchParams()} onDone={noop} onReload={noop} />));
  assert.match(norev, /The current revision could not be read/);
  const enterprise = visible(within("single_enterprise", <RecordIssued l="ko" api={api} row={row} inspection={inspection()} link={runLinkOf(read(), row.contract)} revision="r-1" query={new URLSearchParams()} onDone={noop} onReload={noop} />));
  assert.match(enterprise, /내부 비용 청구 실행에 발행됨으로 기록/);
});

test("customer invoice links never widen to other customers or months", () => {
  for (const period of ["2026-11", "2025-01"]) {
    const query = new URLSearchParams({customer:"missing",period});
    const text = visible(within("msp", <ListTable l="en" docs={docs()} run={null} query={query} width="wide" />));
    assert.doesNotMatch(text,/North Holdings|2026-10/);
    assert.ok(text.includes(period));
    const bar = visible(within("msp", <ScopeBar l="en" query={query} docs={docs()} busy={false} onRefresh={noop}/>));
    assert.ok(bar.includes("missing"));
  }
});

test("recorded handoffs use the approved row's customer and month, never stale URL filters", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const row = summaryRow();
    const query = new URLSearchParams({ lang: l, period: "2025-01", customer: "other", token: "ignored" });
    const render = (link: ReturnType<typeof runLinkOf>, doc = row) => within("msp",
      <DocumentBody l={l} row={doc} inspection={inspection()} link={link} query={query} more="idle" onMore={noop} action={null} />);
    const done = runLinkOf(loadedRun([runRow("sample-contract-01", "done", "done", "invoiced")]), row.contract);
    assert.ok(render(done).includes(`href="#/handoffs?lang=${l}&amp;period=2026-11&amp;customer=sample-le-north"`));
    assert.doesNotMatch(render(runLinkOf(read(), row.contract)), /#\/handoffs/);
    assert.doesNotMatch(render(done, summaryRow({ review_state: "prepared" })), /#\/handoffs/);
  }
});

test("charge review stays within customer scope and excludes contracts with a draft", async () => {
  const { BeforeDraft } = await import("./BeforeDraft");
  const charge = [{ amount: "42.51", currency: "USD" }];
  const run = loadedRun([
    { ...runRow("sample-contract-01", "open"), customer: "north", charge },
    { ...runRow("media-contract", "open"), customer: "media", charge },
    { ...runRow("retail-contract", "open"), customer: "retail", charge },
  ]);
  const render = (filter: string) => renderToStaticMarkup(<BeforeDraft l="en" docs={docs()} run={run}
    names={new Map([["media", "Media Group"]])} query={new URLSearchParams(filter)} />);
  assert.doesNotMatch(render(""), /sample-contract-01/);
  const scoped = render("customer=media");
  assert.match(scoped, /Media Group/);
  assert.match(scoped, /42\.51 USD/);
  assert.match(scoped, /billing-runs\/2026-11\?row=media-contract/);
  assert.doesNotMatch(scoped, /retail-contract/);
});

test("a bill run without a first draft never falls back to an earlier document month", () => {
  const runPeriods = ["2027-01", "2026-12"];
  for (const filter of ["", "period=2027-01", "period=2026-12"]) {
    const query = new URLSearchParams(filter);
    const bar = within("msp", <ScopeBar l="en" query={query} docs={docs()} runPeriods={runPeriods} busy={false} onRefresh={noop} />);
    assert.match(bar, /<option value="2026"/);
    assert.match(bar, /<option value="2027"/);
    assert.ok(bar.includes(`aria-label="${query.get("period") || "2027-01"}" aria-current="date"`));
    if (filter === "period=2026-12") {
      for (const month of ["2026-12", "2026-11", "2026-10"]) assert.ok(bar.includes(`aria-label="${month}"`));
    }
    const body = visible(within("msp", <ListTable l="en" docs={docs()} run={null} query={query} width="wide" runPeriods={runPeriods} />));
    assert.ok(body.includes(query.get("period") || "2027-01"));
    assert.doesNotMatch(body, /draft-north/);
  }
});

test("monthly invoice keeps the action inline without a round trip to the month", () => {
  const row = summaryRow();
  for (const l of ["ko", "ar", "en"] as const) {
    const html = within("msp", <DocumentBody embedded l={l} row={row} inspection={inspection()} link={runLinkOf(read(), row.contract)} query={new URLSearchParams()} more="idle" onMore={noop} action={<button>current action</button>} />);
    assert.equal(html.match(/current action/g)?.length, 1);
    assert.doesNotMatch(html, /i01-charge-title|i01-run-title|#\/billing-runs/);
    assert.match(html, /i01-title/);
  }
});
