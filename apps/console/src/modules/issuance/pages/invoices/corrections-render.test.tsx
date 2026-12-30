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
import { loadSectionReads, parseCorrectionList, type CorrectionRead } from "./corrections-api";
import { replacementOptions, requestGate } from "./corrections-model";
import { runLinkOf } from "./model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { CorrectionsSection } = await import("./Corrections");
const { ListTable } = await import("./List");
const { MonthBody } = await import("./CorrectionsMonth");

const visible = (html: string) => html.replace(/<span class="amount-meaning[^"]*">[^<]*<\/span>/g, "").replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const session = (profile: unknown): Session => ({ user: "sample-admin", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) => renderToStaticMarkup(<ServiceContext.Provider value={{ session: session(profile), signOut: noop }}>{node}</ServiceContext.Provider>);
const api = {} as AdminClient;
const reader = { read: () => Promise.reject(new Error("not used")) };
const closed = (issue = "done") => runLinkOf(loadedRun([runRow("sample-contract-01", issue)], "closed"), "sample-contract-01");
const read = (body: Record<string, unknown>): CorrectionRead => ({ kind: "loaded", list: parseCorrectionList(body), more: false });

const spareDocs = [...documents(), summaryRow({ draft: "draft-north-03", digest: "f".repeat(64), review_actor: "journey-reviewer", submitted_at: "2026-12-04T08:00:00Z" })];
const monthRead = (over: Record<string, unknown> = {}) => read(listBody({ corrections: [], chains: [], totals: [], unlinked: ["draft-north-03"], ...over }));
const section = (profile: unknown, initial: CorrectionRead | null, over: { l?: "en" | "ko" | "ar"; user?: string; link?: ReturnType<typeof closed>; month?: CorrectionRead | null } = {}) => within(profile, (
  <CorrectionsSection l={over.l ?? "en"} api={api} reader={reader} row={summaryRow()} inspection={inspection()} link={over.link ?? closed()} docs={spareDocs} user={over.user ?? "sample-admin"}
    query={new URLSearchParams("lang=en")} onDone={noop} onReload={noop} initial={initial} initialMonth={over.month === undefined ? monthRead() : over.month} />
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
  assert.match(text, /Corrections Request a credit note Request a reissue Corrections exist only after close\. This month's bill run is still open/);
  assert.match(html, /<button[^>]*id="i01-credit"[^>]*aria-disabled="true"[^>]*aria-describedby="i01-request-why"/);
  assert.match(html, /<button[^>]*id="i01-reissue"[^>]*aria-disabled="true"[^>]*aria-describedby="i01-request-why"/);
  assert.equal(html.match(/data-i01-gate="run_open"/g)?.length, 1, "one shared reason");
  assert.match(html, /href="#\/billing-runs\/2026-11\?lang=en">/);
  assert.match(text, /then close the month in the bill run\. Open the 2026-11 bill run/);
  assert.doesNotMatch(html, /\sdisabled(=|\s|>)/, "no native disabled");
  assert.doesNotMatch(text, /no correction yet|Corrections of this document|A closed bill run is never reopened/, "before close the section is compressed");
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
  assert.match(html, /<col class="i01-w-13"\/>/);
  assert.match(text, /Reissued USD 0\.00 verified/, "a server zero stays a recorded zero");
  assert.match(html, /href="#\/invoices\?lang=en&amp;period=2026-11&amp;view=corrections">All corrections of/);
  assert.match(readFileSync(new URL("./invoices.css", import.meta.url), "utf8"), /\.i01-corrections \.amount-meaning \{\n  display: none;\n\}/, "the amount meaning label is hidden in the section");
  assert.doesNotMatch(html, /Approve correction/, "an applied correction offers no approval");
});

test("a pending correction shows approve and withdraw with the reason when this person may not act", () => {
  const own = visible(section("msp", read(listBody())));
  assert.match(own, /Credit note cor-1 Waiting for approval/);
  assert.match(own, /Requested lines Line Credit amount Tax line 1 USD 5\.00 No/);
  assert.match(own, /You requested this correction, so another person must approve it\./);
  assert.equal((own.match(/A correction of this document waits for approval\. Approve or withdraw it first\./g) ?? []).length, 1, "a reason shared by both requests is said once");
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
  const month = visible(section("msp", read(listBody({ corrections: [], chains: [], totals: [] })), { month: { kind: "failed", code: "period_unknown" } }));
  assert.match(month, /The month's corrections could not be read, so no request is offered\./);
  const none = section("msp", read(listBody({ corrections: [], chains: [], totals: [] })), { month: monthRead({ unlinked: [] }) });
  assert.match(visible(none), /A reissue needs a replacement: an approved, unused document of the same contract, month and currency\./);
  assert.match(none, /<button[^>]*id="i01-reissue"[^>]*aria-disabled="true"[^>]*aria-describedby="i01-reissue-why"/);
});

test("Korean and Arabic render the section, and the enterprise mode changes the run noun only", () => {
  const ko = visible(section("msp", read(applied), { l: "ko" }));
  assert.match(ko, /정정 마감된 청구 실행은 다시 열지 않습니다\./);
  assert.match(ko, /크레딧 노트 cn-cor-1/);
  const ar = section("msp", read(applied), { l: "ar" });
  assert.match(visible(ar), /الإشعار الدائن cn-cor-1/);
  assert.match(ar, /<bdi dir="ltr" class="amount-value">5\.25<\/bdi>/);
  const enterprise = visible(section("single_enterprise", read(applied)));
  assert.match(enterprise, /A closed internal cost run is never reopened\./);
  assert.match(enterprise, /belongs to the 2026-11 internal cost run · Not applied to an internal cost balance yet/);
  assert.match(enterprise, /USD 16\.00 USD 5\.25 USD 10\.75 Current document/);
});

test("the list marks documents under correction in the review column", () => {
  const docs = { rows: documents(), count: 4, snapshot: "s".repeat(64) };
  const html = within("msp", <ListTable l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")], "closed")} query={new URLSearchParams()} width="wide" corrections={read(applied)} />);
  assert.match(visible(html), /North Holdings \(sample\) Document ID draft-north-01 Approved Correction: credited/);
  assert.doesNotMatch(visible(html), /South Trading \(sample\) Document ID draft-south-01 In review Correction/);
  const pending = within("msp", <ListTable l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")], "closed")} query={new URLSearchParams()} width="wide" corrections={read(listBody())} />);
  assert.match(pending, /data-tone="info"><span class="status-badge-dot" aria-hidden="true"><\/span><span class="status-badge-text"><span data-i01-marker="pending">Correction: waiting for approval<\/span>/);
  for (const l of ["en", "ko", "ar"] as const) {
    const failed = visible(within("single_enterprise", <ListTable l={l} docs={docs} run={loadedRun([], "closed")} query={new URLSearchParams()} width="wide" corrections={{ kind: "failed", code: "x" }} />));
    assert.match(failed, l === "en" ? /Correction markers could not be read, so they are unknown\./ : l === "ko" ? /정정 표시를 읽지 못해/ : /تعذّرت قراءة مؤشرات التصحيح/);
  }
});

test("the Corrections tab shows the closed month's corrections, chains, totals and the derived items", () => {
  const docs = { rows: documents(), count: 4, snapshot: "s".repeat(64) };
  const open = visible(within("msp", <MonthBody l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")])} corrections={null} period="2026-11" query={new URLSearchParams()} />));
  assert.match(open, /Corrections, 2026-11 Corrections exist only after close\. This month's bill run is still open/);
  assert.match(open, /Open the 2026-11 bill run/);
  const body = listBody({ suggested: ["sample-contract-01"], unlinked: ["draft-south-01"] });
  const html = within("msp", <MonthBody l="en" docs={docs} run={loadedRun([runRow("sample-contract-01", "done")], "closed")} corrections={read(body)} period="2026-11" query={new URLSearchParams("lang=en")} />);
  const text = visible(html);
  assert.match(html, /aria-label="2026-11" aria-current="date"/);
  assert.match(html, /aria-label="2026-10"/);
  assert.match(html, /<h4 id="i01-chain-draft-north-01"><span class="i01-lines"><span dir="auto">North Holdings \(sample\)<\/span><span class="i01-id">/);
  assert.match(html, /role="region" aria-labelledby="i01-chain-draft-north-01"/);
  assert.match(text, /Credit note cor-1 Waiting for approval/);
  assert.match(html, /href="#\/invoices\/draft-north-01\?lang=en">Open document draft-north-01 to approve or withdraw/);
  assert.match(text, /Charges that changed after close The current charge differs from the closed one for contract sample-contract-01/);
  assert.match(text, /Approved documents not yet used draft-south-01 South Trading \(sample\)/);
  assert.match(text, /1 shown; end of list/);
  const partial = visible(within("msp", <MonthBody l="en" docs={docs} run={loadedRun([], "closed")} corrections={read(listBody({ partial: true }))} period="2026-11" query={new URLSearchParams()} />));
  assert.match(partial, /could not be read, so they are unknown, not none/);
  assert.doesNotMatch(partial, /Approved documents not yet used/);
  const missing = visible(within("single_enterprise", <MonthBody l="en" docs={docs} run={{ kind: "missing" }} corrections={null} period="2026-11" query={new URLSearchParams()} />));
  assert.match(missing, /There is no internal cost run for 2026-11/);
  const unknown = visible(within("msp", <MonthBody l="en" docs={docs} run={loadedRun([], "closed")} corrections={{ kind: "failed", code: "period_unknown" }} period="2026-11" query={new URLSearchParams()} />));
  assert.match(unknown, /Corrections could not be read, so they are unknown, not none\..*period_unknown/);
});

test("the detail reads the month as well, so a reissue can name an unused approved document (B1)", async () => {
  const calls: string[] = [];
  const fake = { read: (path: string) => { calls.push(path); return Promise.resolve(path.includes("original=") ? listBody({ corrections: [], chains: [], totals: [] }) : listBody({ corrections: [], chains: [], totals: [], unlinked: ["draft-north-03"] })); } };
  const [own, month] = await loadSectionReads(fake, "draft-north-01", "2026-11");
  assert.deepEqual(calls.sort(), ["/corrections?original=draft-north-01", "/corrections?period=2026-11"]);
  assert.equal(own.kind === "loaded" && own.list.unlinked.length, 0, "the original read carries no unused documents");
  assert.deepEqual(requestGate("reissue", summaryRow(), closed(), own, "draft-north-01", month, spareDocs), { allowed: true });
  assert.deepEqual(month.kind === "loaded" && replacementOptions(spareDocs, summaryRow(), month.list).map((d) => d.draft), ["draft-north-03"]);
  const html = section("msp", own, { month });
  assert.match(html, /<button[^>]*id="i01-reissue"(?![^>]*aria-disabled)/);
});
