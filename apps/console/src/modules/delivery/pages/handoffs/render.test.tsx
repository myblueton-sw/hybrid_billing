import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Session } from "../../../../service/api";
import type { AdminClient } from "../../../../service/admin";
import { ServiceContext } from "../../../../service/context";
import { exportDetail, exportList, exportRow } from "./fixtures";
import { handoffCopy } from "./copy";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { FilesTable, ReadyTable, ScopeBar } = await import("./List");
const { FileFacts, Reconciliation } = await import("./FileView");
const { default: HandoffsLive } = await import("./Live");

type L = "en" | "ko" | "ar";
const visible = (html: string) => html.replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const session = (profile: unknown): Session => ({ user: "sample-admin", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) => renderToStaticMarkup(<ServiceContext.Provider value={{ session: session(profile), signOut: noop, client: {} as AdminClient }}>{node}</ServiceContext.Provider>);
const ctx = (l: L, user = "sample-admin") => ({ l, api: {} as AdminClient, csrf: "c", user, names: new Map([["sample-le-north", "North Holdings (sample)"]]), revision: () => Promise.resolve("r1"), query: new URLSearchParams("lang=" + l) });

test("ready documents offer Generate file and the files table shows state, document state and actions", () => {
  const list = exportList();
  const ready = visible(within("msp", <ReadyTable ctx={ctx("en")} list={list} period="2026-11" onDone={noop} />));
  assert.match(ready, /Documents for handoff · 2026-11/);
  assert.match(ready, /Customer Document Total Generate/);
  assert.match(ready, /sample-le-south issue-draft-02 .*EUR 1234\.56 Generate file/);
  assert.doesNotMatch(ready, /The file is built from the issued document/);
  const html = within("msp", <FilesTable ctx={ctx("en")} list={list} period="2026-11" width="wide" onDone={noop} />);
  const text = visible(html);
  assert.match(text, /Files, 2026-11/);
  assert.match(text, /Customer Total Rows State Generated \/ confirmed Actions/);
  assert.match(text, /North Holdings \(sample\) issue-draft .*USD 16\.00 2 Awaiting confirmation Issued sample-admin 2026-11-20 09:00 UTC Not confirmed/);
  assert.match(text, /Show 1 unconfirmed files whose document was replaced or is not loaded/);
  assert.doesNotMatch(text, /issue-draft-04/);
  assert.match(text, /Document replaced in the bill run/);
  assert.match(html, /href="#\/handoffs\/xp-a{40}\/files\?lang=en"/);
});

test("blocked controls stay focusable with aria-disabled and a visible reason", () => {
  const html = within("msp", <FilesTable ctx={ctx("en")} list={exportList()} period="2026-11" width="wide" onDone={noop} />);
  const id = "xp-" + "a".repeat(40);
  assert.match(html, new RegExp(`id="i03-confirm-${id}"[^>]*aria-disabled="true"[^>]*aria-describedby="i03-why-${id}"`));
  assert.match(html, new RegExp(`id="i03-download-${id}"[^>]*aria-disabled="true"[^>]*aria-describedby="i03-why-${id}"`));
  assert.match(html, new RegExp(`id="i03-why-${id}"[^>]*>You generated this file\\. Another person confirms it; then it can be downloaded\\.<`));
  assert.equal((html.match(/You generated this file/g) ?? []).length, 1);
  assert.doesNotMatch(html, new RegExp(`id="i03-confirm-${id}"[^>]*disabled=""`));
  const other = within("msp", <FilesTable ctx={ctx("en", "sample-admin-2")} list={exportList({ exports: [exportRow({ document_state: "not_current" }), exportRow({ export: "xp-" + "u".repeat(40), document_state: "unavailable" })] })} period="2026-11" width="wide" onDone={noop} />);
  assert.match(visible(other), /This file's document was replaced in the bill run, so the file cannot be confirmed\./);
  assert.match(visible(other), /The source document is not loaded on the server, so the file cannot be confirmed\./);
  const ready = within("msp", <FilesTable ctx={ctx("en", "sample-admin-2")} list={exportList({ exports: [exportRow()] })} period="2026-11" width="wide" onDone={noop} />);
  assert.match(ready, /<a id="i03-confirm-xp-a{40}" class="button" data-variant="primary" data-size="compact" href="#\/handoffs\/xp-a{40}\/files\?lang=en">Confirm file<\/a>/);
  assert.doesNotMatch(ready, /id="i03-confirm-xp-a{40}"[^>]*aria-disabled/);
  assert.match(ready, /Available after another person confirms the file\./);
  const page = within("msp", <FileFacts ctx={ctx("en", "sample-admin-2")} d={exportDetail()} onDone={noop} />);
  assert.match(page, /<button[^>]*id="i03-confirm-xp-a{40}"[^>]*data-variant="primary"/);
  const confirmed = visible(within("msp", <FilesTable ctx={ctx("en")} list={exportList({ exports: [exportRow({ state: "confirmed", confirmed_by: "sample-admin-2", confirmed_at: "t", document_state: "not_current" })] })} period="2026-11" width="wide" onDone={noop} />));
  assert.match(confirmed, /Download Document replaced This confirmed file is still valid evidence/);
  assert.match(confirmed, /Workbook \(exact\).*Viewing copy \(CSV, may round in spreadsheets\).*Machine copy \(CSV, exact\)/);
});

test("the file view shows facts, the three files with SHA-256 and the evidence; reconciliation totals equal the document", () => {
  const facts = visible(within("msp", <FileFacts ctx={ctx("en")} d={exportDetail()} onDone={noop} />));
  assert.match(facts, /File xp-a{40}/);
  assert.match(facts, /Net .*USD 15\.00 Tax .*USD 1\.00 Total .*USD 16\.00/);
  assert.match(facts, /Workbook \(exact\) xp-a{40}\.xlsx 5120 1{12}…/);
  assert.match(facts, /Generator hb-xlsx-1 Schema settlement-1 Decimal profile hb-export r1/);
  const rows = visible(within("msp", <Reconciliation ctx={ctx("en")} d={exportDetail()} />));
  assert.match(rows, /Row Product Tax code Quantity Net Tax External reference/);
  assert.match(rows, /row-0 compute VAT 1\.00 .*USD 10\.25 .*USD 0\.25 No external result registered/);
  assert.match(rows, /Total of all rows .*USD 15\.00 .*USD 1\.00 Total: .*USD 16\.00/);
});

test("the list route shows Select a file on the file tabs, in three languages with Arabic laid out right to left", () => {
  for (const [l, words] of [["en", /Select a file in Handoffs ?\./], ["ko", /인계 목록 ?에서 파일을 선택하세요\./], ["ar", /اختر ملفًا في قائمة التسليم ?\./]] as const) {
    const html = within("msp", <HandoffsLive locale={l} params={new URLSearchParams("lang=" + l)} tab="files" onState={noop} onDirty={noop} />);
    assert.match(visible(html), words);
    assert.match(html, new RegExp(`dir="${l === "ar" ? "rtl" : "ltr"}"`));
    assert.match(html, /href="#\/handoffs\?lang=/);
  }
  const outcomes = visible(within("msp", <HandoffsLive locale="en" params={new URLSearchParams()} tab="outcomes" onState={noop} onDirty={noop} />));
  assert.match(outcomes, /External results are registered in a later step/);
  const ar = within("msp", <FileFacts ctx={ctx("ar")} d={exportDetail()} onDone={noop} />);
  assert.match(ar, /<bdi dir="ltr">xp-a{40}<\/bdi>/);
  assert.match(ar, /<bdi dir="ltr" class="amount-value">16\.00<\/bdi>/);
});

test("the scope bar offers the loaded organizations as a customer filter, worded per mode", () => {
  const names = new Map([["sample-le-north", "North Holdings (sample)"], ["sample-le-east", "East Trading (sample)"]]);
  const bar = (mode: string, q = "lang=en") => visible(within(mode, <ScopeBar l="en" query={new URLSearchParams(q)} periods={["2026-11"]} names={names} busy={false} onRefresh={noop} />));
  assert.match(bar("msp"), /Customer All customers East Trading \(sample\) North Holdings \(sample\)/);
  assert.match(bar("single_enterprise"), /Department All departments/);
  assert.match(bar("group"), /Group company All group companies/);
  assert.match(bar("msp", "customer=sample-le-gone"), /All customers sample-le-gone East/);
});

test("enterprise mode words every bill-run, invoice and customer string for chargeback", () => {
  const list = exportList({ exports: [exportRow({ document_state: "not_current" }), exportRow({ export: "xp-" + "u".repeat(40), document_state: "unavailable" }),
    exportRow({ export: "xp-" + "e".repeat(40), state: "confirmed", confirmed_by: "sample-admin", confirmed_at: "t", document_state: "not_current" })], next: "xp-x" });
  const text = visible(within("single_enterprise", <FilesTable ctx={ctx("en", "sample-admin-2")} list={list} period="2026-11" width="wide" onDone={noop} />));
  assert.match(text, /statement was replaced in the internal cost run/);
  assert.match(text, /Record the statement as issued again in Internal cost statements/);
  assert.match(text, /Statement replaced This confirmed file is still valid evidence for the statement/);
  assert.match(text, /Narrow the list with a department/);
  assert.doesNotMatch(text, /bill run|Invoices|customer/i);
  const c = handoffCopy("single_enterprise");
  assert.match(c.refusalLabel("en", "document_not_current"), /internal cost run/);
  assert.match(c.refusalLabel("en", "issue_not_recorded"), /Internal cost statements/);
  assert.match(c.t("en", "rights"), /internal cost statement read access/);
  assert.match(handoffCopy("group").refusalLabel("en", "issue_not_recorded"), /Invoices and internal statements/);
  assert.match(handoffCopy("msp").refusalLabel("en", "issue_not_recorded"), /Record it in Invoices first/);
});

test("modes change the customer label only; amounts, columns and actions stay the same", () => {
  const render = (mode: string) => visible(within(mode, <FilesTable ctx={ctx("en")} list={exportList()} period="2026-11" width="wide" onDone={noop} />));
  const msp = render("msp"), enterprise = render("single_enterprise"), group = render("group");
  assert.match(msp, /^ ?Files, 2026-11 .*Customer Total Rows/);
  assert.match(enterprise, /Department Total Rows/);
  assert.match(group, /Group company Total Rows/);
  const money = (v: string) => v.match(/[A-Z]{3} \d+\.\d+/g);
  const acts = (v: string) => [(v.match(/Confirm file/g) ?? []).length, (v.match(/Download/g) ?? []).length, (v.match(/Workbook \(exact\)/g) ?? []).length];
  for (const other of [enterprise, group]) {
    assert.deepEqual(money(other), money(msp));
    assert.deepEqual(acts(other), acts(msp));
    assert.equal(other.split(" Actions ")[0].split(" ").length - (other === enterprise ? 0 : 1), msp.split(" Actions ")[0].split(" ").length);
  }
});

test("the narrow list stacks each file with its state, total and actions", () => {
  const text = visible(within("msp", <FilesTable ctx={ctx("en")} list={exportList()} period="2026-11" width="narrow" onDone={noop} />));
  assert.match(text, /North Holdings \(sample\) issue-draft Awaiting confirmation .*USD 16\.00/);
});
