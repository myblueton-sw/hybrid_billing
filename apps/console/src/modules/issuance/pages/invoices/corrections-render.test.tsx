import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Session } from "../../../../service/api";
import type { AdminClient } from "../../../../service/admin";
import { ServiceContext } from "../../../../service/context";
import { readFileSync } from "node:fs";
import { correctionRow, documents, inspection, listBody, loadedRun, runRow, summaryRow } from "./fixtures";
import { parseCorrectionList, type CorrectionRead } from "./corrections-api";
import { runLinkOf } from "./model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { CorrectionsSection } = await import("./Corrections");
const { ListTable } = await import("./List");
const { MonthBody, correctionsHref } = await import("./CorrectionsMonth");

const visible = (html: string) => html.replace(/<span class="amount-meaning[^"]*">[^<]*<\/span>/g, "").replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const session = (profile: unknown): Session => ({ user: "sample-admin", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) => renderToStaticMarkup(<ServiceContext.Provider value={{ session: session(profile), signOut: noop }}>{node}</ServiceContext.Provider>);
const api = {} as AdminClient;
const reader = { read: () => Promise.reject(new Error("not used")) };
const closed = (issue = "done") => runLinkOf(loadedRun([runRow("sample-contract-01", issue)], "closed"), "sample-contract-01");
const read = (body: Record<string, unknown>): CorrectionRead => ({ kind: "loaded", list: parseCorrectionList(body), more: false });

const section = (profile: unknown, initial: CorrectionRead | null, over: { l?: "en" | "ko" | "ar"; user?: string; link?: ReturnType<typeof closed> } = {}) => within(profile, (
  <CorrectionsSection l={over.l ?? "en"} api={api} reader={reader} row={summaryRow()} inspection={inspection()} link={over.link ?? closed()} docs={documents()} user={over.user ?? "sample-admin"}
    query={new URLSearchParams("lang=en")} onDone={noop} onReload={noop} initial={initial} />
));

const applied = listBody({
  corrections: [correctionRow({ state: "applied", approver: "sample-admin-2", approved_at: "2026-12-03T10:00:00Z", difference: "-5.25", target: "10.75", lines: [{ line: 0, amount: "5" }, { line: 1, amount: "0.25" }],
    credit_note: { id: "cn-cor-1", total: "5.25", dated: "2026-12-03", lines: [{ line: 0, amount: "5" }, { line: 1, amount: "0.25", tax: true }] } })],
  chains: [{ root: "draft-north-01", head: "draft-north-01", currency: "USD", open: "", documents: [{ draft: "draft-north-01", total: "16", credited: "5.25", effective: "10.75", replaced_by: "" }] }],
  totals: [{ currency: "USD", invoiced: "16", reissued: "0", credited: "5.25", net: "10.75" }],
});

test("an open run explains that corrections exist only after close, with the request buttons blocked and focusable", () => {
  const html = section("msp", read(listBody({ corrections: [], chains: [], totals: [] })), { link: runLinkOf(loadedRun([runRow("sample-contract-01", "done")]), "sample-contract-01") });
  const text = visible(html);
  assert.match(text, /Corrections A closed bill run is never reopened\./);
  assert.match(text, /Corrections exist only after close\. This month's bill run is still open/);
  assert.match(html, /<button[^>]*id="i01-credit"[^>]*aria-disabled="true"[^>]*aria-describedby="i01-credit-why"/);
  assert.doesNotMatch(html, /\sdisabled(=|\s|>)/, "no native disabled");
  assert.match(text, /This document has no correction yet\./);
});

test("an applied credit note shows the chain once, its dated lines marked not applied, and only a reissue is offered", () => {
  const html = section("msp", read(applied));
  const text = visible(html);
  assert.match(text, /Document chain Document Document total Credited Net of credits State Original draft-north-01 · This document USD 16\.00 USD 5\.25 USD 10\.75 Current document/);
  assert.match(text, /Invoiced USD 16\.00 Reissued USD 0\.00/);
  assert.match(text, /Credited USD 5\.25 Net invoiced after corrections USD 10\.75/);
  assert.match(text, /Credit note cn-cor-1 · USD 5\.25 Dated 2026-12-03; belongs to the 2026-11 bill run · Not applied to a receivable yet/);
  assert.match(text, /This document already has its one credit note\. Request a reissue for any further change\./);
  assert.match(html, /<button[^>]*id="i01-reissue"(?![^>]*aria-disabled)/);
  assert.match(readFileSync(new URL("./invoices.css", import.meta.url), "utf8"), /\.i01-corrections \.amount-meaning \{\n  display: none;\n\}/, "the amount meaning label is hidden in the section");
  assert.doesNotMatch(html, /Approve correction/, "an applied correction offers no approval");
});

test("a pending correction shows approve and withdraw with the reason when this person may not act", () => {
  const own = visible(section("msp", read(listBody())));
  assert.match(own, /Credit note cor-1 Waiting for approval/);
  assert.match(own, /Requested lines Line Credit amount Tax line 1 USD 5\.00 No/);
  assert.match(own, /You requested this correction, so another person must approve it\./);
  assert.match(own, /A correction of this document waits for approval\. Approve or withdraw it first\./);
  const other = section("msp", read(listBody()), { user: "sample-admin-2" });
  assert.match(visible(other), /Only the requester, sample-admin, can withdraw this correction\./);
  assert.match(other, /<button[^>]*aria-disabled="true"[^>]*aria-describedby="i01-act-cor-1-withdraw-why"[^>]*>Withdraw correction/);
  assert.doesNotMatch(visible(other), /another person must approve it/);
  const reviewer = visible(section("msp", read(listBody()), { user: "journey-reviewer" }));
  assert.match(reviewer, /You approved the original document, so another person must approve this correction\./);
});

test("unknown corrections are never shown as none", () => {
  const failed = visible(section("msp", { kind: "failed", code: "dependency_unavailable req-9" }));
  assert.match(failed, /Corrections could not be read, so they are unknown, not none\. Actions are not offered\. dependency_unavailable req-9/);
  assert.doesNotMatch(failed, /no correction yet/);
  assert.match(visible(section("msp", null)), /Reading corrections…/);
});

test("Korean and Arabic render the section, and the enterprise mode changes the run noun only", () => {
  const ko = visible(section("msp", read(applied), { l: "ko" }));
  assert.match(ko, /정정 마감된 청구 실행은 다시 열지 않습니다\./);
  assert.match(ko, /크레딧 노트 cn-cor-1/);
  const ar = section("msp", read(applied), { l: "ar" });
  assert.match(visible(ar), /الإشعار الدائن cn-cor-1/);
  assert.match(ar, /<bdi dir="ltr" class="amount-value">5\.25<\/bdi>/);
  const enterprise = visible(section("single_enterprise", read(applied)));
  assert.match(enterprise, /A closed chargeback run is never reopened\./);
  assert.match(enterprise, /belongs to the 2026-11 chargeback run · Not applied to a chargeback balance yet/);
  assert.match(enterprise, /USD 16\.00 USD 5\.25 USD 10\.75 Current document/);
});

test("the list marks documents under correction in the review column", () => {
  const docs = { rows: documents(), count: 4, snapshot: "s".repeat(64) };
  const html = within("msp", <ListTable l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")], "closed")} query={new URLSearchParams()} width="wide" corrections={read(applied)} />);
  assert.match(visible(html), /North Holdings \(sample\) Document draft-north-01 Approved Correction: credited/);
  assert.doesNotMatch(visible(html), /South Trading \(sample\) Document draft-south-01 In review Correction/);
});

test("the Corrections tab shows the closed month's corrections, chains, totals and the derived items", () => {
  const docs = { rows: documents(), count: 4, snapshot: "s".repeat(64) };
  const open = visible(within("msp", <MonthBody l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")])} corrections={null} period="2026-11" query={new URLSearchParams()} />));
  assert.match(open, /Corrections, 2026-11 Corrections exist only after close\. This month's bill run is still open/);
  assert.match(open, /Open the 2026-11 bill run/);
  const body = listBody({ suggested: ["sample-contract-01"], unlinked: ["draft-south-01"] });
  const html = within("msp", <MonthBody l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")], "closed")} corrections={read(body)} period="2026-11" query={new URLSearchParams("lang=en")} />);
  const text = visible(html);
  assert.match(text, /Month 2026-11 2026-10/);
  assert.match(text, /North Holdings \(sample\) Document chain/);
  assert.match(text, /Credit note cor-1 Waiting for approval/);
  assert.match(html, /href="#\/invoices\/draft-north-01\?lang=en">Open document draft-north-01 to approve or withdraw/);
  assert.match(text, /Charges that changed after close The current charge differs from the closed one for contract sample-contract-01/);
  assert.match(text, /Approved documents not yet used draft-south-01 South Trading \(sample\)/);
  assert.match(text, /1 shown; end of list/);
  const partial = visible(within("msp", <MonthBody l="en" docs={docs} run={loadedRun([], "closed")} corrections={read(listBody({ partial: true }))} period="2026-11" query={new URLSearchParams()} />));
  assert.match(partial, /could not be read, so they are unknown, not none/);
  assert.doesNotMatch(partial, /Approved documents not yet used/);
  const missing = visible(within("single_enterprise", <MonthBody l="en" docs={docs} run={{ kind: "missing" }} corrections={null} period="2026-11" query={new URLSearchParams()} />));
  assert.match(missing, /There is no chargeback run for 2026-11/);
  assert.equal(correctionsHref(new URLSearchParams("lang=ko&period=2026-10&customer=x"), "2026-11"), "#/invoices?lang=ko&period=2026-11&view=corrections");
});
