import assert from "node:assert/strict";
import test from "node:test";
import { AdminError } from "../../../../service/admin";
import { DraftError, type Page, type Summary } from "../approval-inbox/drafts/contract";
import { loadDocuments, loadLines, loadRunRows, maxListPages, problemOf, type DraftReader } from "./api";
import { approvedTotals, chargeHref, lineSums, withName, chosenPeriod, customersOf, detailHref, listHref, periodsOf, recordGate, reviewOf, runLinkOf, runStateOf, scopeOf, shownRows } from "./model";
import { gateKeys, invoiceCopy, refusalKeys } from "./copy";
import { documents, inspection, loadedRun, runRow, summaryRow } from "./fixtures";

const page = (rows: Summary[], next: string, count: number): Page<Summary> => ({ revision: "r", snapshot: "s".repeat(64), next, count, rows });

test("scope keeps only a valid month and customer, and links carry language and scope", () => {
  assert.deepEqual(scopeOf(new URLSearchParams("period=2026-13&customer=a b")), { period: "", customer: "" });
  const q = new URLSearchParams("lang=ko&period=2026-11&customer=sample-le-north&junk=1");
  assert.equal(listHref(q), "#/invoices?lang=ko&period=2026-11&customer=sample-le-north");
  assert.equal(listHref(q, { customer: null }), "#/invoices?lang=ko&period=2026-11");
  assert.equal(detailHref("draft-1", q), "#/invoices/draft-1?lang=ko&period=2026-11&customer=sample-le-north");
  assert.equal(chargeHref("2026-11", "sample-contract-01", q), "#/billing-runs/2026-11/sample-contract-01?lang=ko");
});

test("the month defaults to the latest month with documents, and rows filter by month and customer", () => {
  const rows = documents();
  assert.deepEqual(periodsOf(rows), ["2026-11", "2026-10"]);
  assert.equal(chosenPeriod({ period: "", customer: "" }, rows), "2026-11");
  assert.equal(chosenPeriod({ period: "2026-10", customer: "" }, rows), "2026-10");
  assert.equal(chosenPeriod({ period: "2025-01", customer: "" }, rows), "2026-11");
  assert.deepEqual(customersOf(rows, "2026-11").map((c) => c.name), ["North Holdings (sample)", "sample-le-east", "South Trading (sample)"]);
  assert.deepEqual(shownRows(rows, "2026-11", "").map((r) => r.draft), ["draft-north-01", "draft-east-01", "draft-south-01"]);
  assert.deepEqual(shownRows(rows, "2026-11", "sample-le-south").map((r) => r.draft), ["draft-south-01"]);
  assert.equal(chosenPeriod({ period: "", customer: "" }, []), "");
});

test("review states read submission first, and only an approved draft the module also holds counts as issued", () => {
  assert.equal(reviewOf(summaryRow()), "issued");
  assert.equal(reviewOf(summaryRow({ module_observation: "conflict" })), "approved_unmatched");
  assert.equal(reviewOf(summaryRow({ review_state: "prepared" })), "in_review");
  assert.equal(reviewOf(summaryRow({ review_state: "approval_unknown" })), "approval_unknown");
  assert.equal(reviewOf(summaryRow({ review_state: "refused" })), "refused");
  assert.equal(reviewOf(summaryRow({ review_state: "none" })), "waiting");
  assert.equal(reviewOf(summaryRow({ submission_state: "submission_unknown", review_state: "none" })), "submission_unknown");
  assert.equal(reviewOf(summaryRow({ submission_state: "submission_refused", review_state: "none" })), "submission_refused");
});

test("totals add exact decimals per currency over approved documents only and never mix currencies", () => {
  const rows = [summaryRow({ total: "0.10" }), summaryRow({ draft: "b", total: "0.20" }), summaryRow({ draft: "c", currency: "EUR", total: "5.005", scale: 3 }), summaryRow({ draft: "d", review_state: "prepared", total: "99" })];
  assert.deepEqual(approvedTotals(rows), { totals: [{ currency: "EUR", amount: "5.005" }, { currency: "USD", amount: "0.3" }], left: 1 });
  assert.deepEqual(approvedTotals([summaryRow({ review_state: "none" })]), { totals: [], left: 1 });
});

test("the bill-run link reads the document's contract row and its issue item", () => {
  assert.equal(runLinkOf(null, "c").kind, "loading");
  assert.equal(runLinkOf({ kind: "missing" }, "c").kind, "no_run");
  assert.equal(runLinkOf({ kind: "failed", code: "x" }, "c").kind, "unread");
  const read = loadedRun([runRow("sample-contract-01", "open"), runRow("sample-contract-02", "done", "done", "invoiced")]);
  assert.equal(runLinkOf(read, undefined).kind, "no_contract");
  assert.equal(runStateOf(runLinkOf(read, "sample-contract-09")), "not_in_run");
  assert.equal(runStateOf(runLinkOf(read, "sample-contract-01")), "open");
  assert.equal(runStateOf(runLinkOf(read, "sample-contract-02")), "recorded");
  assert.equal(runStateOf(runLinkOf(loadedRun([runRow("x", "held")]), "x")), "held");
  assert.equal(runStateOf(runLinkOf(loadedRun([runRow("x", "waived", "waived", "waived")]), "x")), "waived");
  const link = runLinkOf(read, "sample-contract-01");
  assert.ok(link.kind === "item" && link.cycle === "bill-run-2026-11" && !link.closed);
});

test("recording is offered only for an approved, issued document with an open or done issue item and a done approval before close", () => {
  const open = runLinkOf(loadedRun([runRow("c", "open")]), "c");
  assert.deepEqual(recordGate("issued", open), { allowed: true, replace: false });
  assert.deepEqual(recordGate("issued", runLinkOf(loadedRun([runRow("c", "done")]), "c")), { allowed: true, replace: true });
  assert.deepEqual(recordGate("issued", runLinkOf(loadedRun([runRow("c", "open", "open")]), "c")), { allowed: false, reason: "approve_first" });
  assert.deepEqual(recordGate("issued", runLinkOf(loadedRun([runRow("c", "open", "open")], "closed"), "c")), { allowed: true, replace: false });
  assert.deepEqual(recordGate("in_review", open), { allowed: false, reason: "not_approved" });
  assert.deepEqual(recordGate("approved_unmatched", open), { allowed: false, reason: "approved_unmatched" });
  assert.deepEqual(recordGate("issued", { kind: "no_run" }), { allowed: false, reason: "no_run" });
  assert.deepEqual(recordGate("issued", { kind: "loading" }), { allowed: false, reason: "loading" });
  assert.deepEqual(recordGate("issued", runLinkOf(loadedRun([runRow("c", "held")]), "c")), { allowed: false, reason: "held" });
  assert.deepEqual(recordGate("issued", runLinkOf(loadedRun([runRow("c", "waived")]), "c")), { allowed: false, reason: "waived" });
});

test("every refusal the command declares and every gate reason has plain words in all three languages and modes", () => {
  for (const code of ["document_mismatch", "document_not_issued", "evidence_stale", "invalid_stage", "issue_evidence_stale", "limit"]) assert.ok(refusalKeys.includes(code), code);
  for (const mode of ["msp", "single_enterprise", "group"] as const) {
    const c = invoiceCopy(mode);
    for (const l of ["en", "ko", "ar"] as const) {
      for (const code of refusalKeys) assert.ok(c.refusalLabel(l, code).length > 20, `${mode} ${l} ${code}`);
      for (const reason of gateKeys) assert.ok(c.gateLabel(l, reason).length > 10, `${mode} ${l} ${reason}`);
    }
  }
  assert.match(invoiceCopy("msp").refusalLabel("en", "issue_evidence_stale"), /replaces it/);
  assert.match(invoiceCopy("msp").t("en", "recordNote", { customer: "N", period: "2026-11" }), /completes only this customer's issue item/);
  assert.match(invoiceCopy("msp").t("en", "replaceNote"), /same action replaces it/);
});

test("mode labels follow S5.3 and never change amounts", () => {
  assert.equal(invoiceCopy("msp").t("en", "pageLabel"), "Invoices");
  assert.equal(invoiceCopy("single_enterprise").t("en", "pageLabel"), "Internal cost statements");
  assert.equal(invoiceCopy("group").t("en", "pageLabel"), "Invoices and internal statements");
  assert.equal(invoiceCopy("single_enterprise").t("ko", "pageLabel"), "내부 부담 명세서");
  assert.equal(invoiceCopy("group").t("ar", "pageLabel"), "الفواتير والكشوف الداخلية");
  assert.equal(invoiceCopy("single_enterprise").t("en", "record"), "Record as issued for the internal cost run");
  assert.equal(invoiceCopy("group").t("en", "record"), "Record as issued for the bill run");
});

test("documents load every list page under one snapshot and refuse a broken page chain", async () => {
  const rows = Array.from({ length: 12 }, (_, i) => summaryRow({ draft: `d-${String(i).padStart(2, "0")}` }));
  const calls: string[][] = [];
  const client: DraftReader = {
    list: async (after = "", snapshot = "") => { calls.push([after, snapshot]); return after ? page(rows.slice(10), "", 12) : page(rows.slice(0, 10), "d-09", 12); },
    inspect: async () => inspection(),
  };
  const docs = await loadDocuments(client);
  assert.equal(docs.rows.length, 12);
  assert.deepEqual(calls, [["", ""], ["d-09", "s".repeat(64)]]);
  const looping: DraftReader = { list: async () => page(rows.slice(0, 10), "d-09", 100), inspect: async () => inspection() };
  await assert.rejects(loadDocuments(looping), (e: unknown) => e instanceof DraftError);
  assert.equal(maxListPages, 10);
  const short: DraftReader = { list: async () => page(rows.slice(0, 2), "", 3), inspect: async () => inspection() };
  await assert.rejects(loadDocuments(short), (e: unknown) => e instanceof DraftError);
});

test("more lines append the next line page of the same snapshot", async () => {
  const first = inspection({ next: "1", count: 3 });
  let asked: string[] = [];
  const client: DraftReader = { list: async () => page([], "", 0), inspect: async (draft, after = "", snapshot = "") => { asked = [draft, after, snapshot]; return inspection({ lines: [{ index: 2, text: "Third", amount: "0.00", tax: false }], next: "", count: 3 }); } };
  const more = await loadLines(client, first);
  assert.deepEqual(asked, ["draft-north-01", "1", "2".repeat(64)]);
  assert.deepEqual(more.lines.map((x) => x.index), [0, 1, 2]);
});

test("a missing bill run reads as no run, a denied read as unread, and draft refusals map to page problems", async () => {
  const missing = await loadRunRows({ read: async () => { throw new AdminError("unavailable", [], 0, "", "unsupported_command"); } }, "2026-11");
  assert.deepEqual(missing, { kind: "missing" });
  const denied = await loadRunRows({ read: async () => { throw new AdminError("denied", [], 0, "", "permission_denied"); } }, "2026-11");
  assert.deepEqual(denied, { kind: "denied" });
  assert.equal(problemOf(new DraftError("permission_denied")).kind, "denied");
  assert.equal(problemOf(new DraftError("session_changed")).kind, "signed-out");
  assert.equal(problemOf(new DraftError("evidence_stale")).kind, "missing");
  assert.deepEqual(problemOf(new DraftError("invalid_draft_response")), { kind: "failed", code: "invalid_draft_response" });
});

test("line sums are exact, split tax from other lines and say when they do not reach the document total", () => {
  assert.deepEqual(lineSums([{ amount: "10.25", tax: false }, { amount: "0.25", tax: true }, { amount: "4.75", tax: false }, { amount: "0.75", tax: true }], "16.00"), { net: "15", tax: "1", total: "16.00", matches: true });
  assert.equal(lineSums([{ amount: "0.1", tax: false }], "0.2").matches, false);
  assert.equal(lineSums([{ amount: "0.10", tax: false }, { amount: "-0.05", tax: true }], "0.050").matches, true);
  assert.deepEqual(lineSums([], "0"), { net: "0", tax: "0", total: "0", matches: true });
});

test("a customer name from the organization read fills a row that has none, and never replaces one the draft carries", () => {
  const names = new Map([["sample-le-east", "East Retail (sample)"], ["sample-le-north", "Other"]]);
  assert.equal(withName(summaryRow({ customer_id: "sample-le-east", customer_name: undefined }), names).customer_name, "East Retail (sample)");
  assert.equal(withName(summaryRow(), names).customer_name, "North Holdings (sample)");
  assert.equal(withName(summaryRow({ customer_id: "x", customer_name: undefined }), names).customer_name, undefined);
});
