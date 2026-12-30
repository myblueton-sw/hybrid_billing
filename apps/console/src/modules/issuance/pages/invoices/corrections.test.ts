import assert from "node:assert/strict";
import test from "node:test";
import { AdminError } from "../../../../service/admin";
import { correctionRow, documents, inspection, listBody, loadedRun, runRow, summaryRow } from "./fixtures";
import { loadCorrections, parseCorrectionList, type CorrectionList, type CorrectionRead } from "./corrections-api";
import {
  addDecimals, amountInput, creditFields, correctionRefusal, decisionFields, linesTooLong, maxLinesBytes, reissueFields, correctionsHref, approveBlock, compareDecimals, creditDraft, lineAmount, linesField, markerOf, remainingOf, replacementOptions, requestGate, subtractDecimals,
} from "./corrections-model";
import { correctionCopy, correctionRefusalKeys } from "./corrections-copy";
import { runLinkOf } from "./model";

const hex = (c: string) => c.repeat(64);
const loaded = (list: CorrectionList): CorrectionRead => ({ kind: "loaded", list, more: false });
const closedLink = (issue = "done") => runLinkOf(loadedRun([runRow("sample-contract-01", issue)], "closed"), "sample-contract-01");

test("the list read is parsed strictly and keeps exact decimal strings", () => {
  const list = parseCorrectionList(listBody({ corrections: [correctionRow({ state: "applied", approver: "sample-admin-2", approved_at: "2026-12-03T10:00:00.5Z",
    credit_note: { id: "cn-cor-1", total: "5", dated: "2026-12-03", lines: [{ line: 0, amount: "5" }, { line: 1, amount: "0.25", tax: true }] } })] }));
  assert.equal(list.corrections[0].credit_note?.lines[1].tax, true);
  assert.equal(list.corrections[0].credit_note?.lines[1].amount, "0.25");
  assert.throws(() => parseCorrectionList(listBody({ extra: 1 })));
  assert.throws(() => parseCorrectionList(listBody({ corrections: [correctionRow({ difference: 5 })] })));
  assert.throws(() => parseCorrectionList(listBody({ corrections: [correctionRow({ kind: "reissue" })] })), "a reissue names its replacement");
  assert.throws(() => parseCorrectionList(listBody({ chains: [{ root: "a", head: "b", currency: "USD", documents: [{ draft: "a", total: "1", credited: "0", effective: "1", replaced_by: "" }], open: "" }] })));
});

test("a missing original reads as no corrections, a refusal stays unknown, and pages stop at the bound", async () => {
  const missing = await loadCorrections({ read: () => Promise.reject(new AdminError("refused", [], 0, "", "unsupported_command")) }, { original: "x" });
  assert.equal(missing.kind === "loaded" && missing.list.corrections.length, 0);
  const periodMissing = await loadCorrections({ read: () => Promise.reject(new AdminError("refused", [], 0, "", "unsupported_command")) }, { period: "2026-11" });
  assert.deepEqual(periodMissing, { kind: "failed", code: "period_unknown" }, "a month the server cannot place is unknown, never an empty month");
  const failed = await loadCorrections({ read: () => Promise.reject(new AdminError("unavailable", [], 0, "", "dependency_unavailable", "req-1")) }, { period: "2026-11" });
  assert.deepEqual(failed, { kind: "failed", code: "dependency_unavailable req-1" });
  const paths: string[] = [];
  const paged = await loadCorrections({ read: (p) => { paths.push(p); return Promise.resolve(listBody({ next: "cor-1" })); } }, { period: "2026-11" });
  assert.equal(paths.length, 5);
  assert.equal(paths[1], "/corrections?period=2026-11&after=cor-1");
  assert.equal(paged.kind === "loaded" && paged.more, true);
});

test("decimal arithmetic is exact and never uses floating point", () => {
  assert.equal(addDecimals(["0.1", "0.2"]), "0.3");
  assert.equal(subtractDecimals("16", "15.995"), "0.005");
  assert.equal(compareDecimals("10.50", "10.5"), 0);
  assert.equal(addDecimals(["99999999999999999.99", "0.01"]), "100000000000000000");
  assert.deepEqual(amountInput("0", "USD", "recorded by the server").value, { kind: "verified-zero", display: "0.00", basis: "recorded by the server" }, "a recorded zero is not an unverified zero");
  assert.deepEqual(amountInput("0", "USD").value, { kind: "decimal", display: "0.00", rounded: false }, "a draft or derived zero claims nothing");
  assert.equal(amountInput("12.345", "USD").exactPermitted, true);
  assert.equal(amountInput("5", "USD").meaning, undefined, "no amount meaning is claimed");
});

test("a credit line is capped at what is left, kept at the document scale and never zero", () => {
  assert.deepEqual(lineAmount("", 2, "15"), { value: "", problem: "" });
  assert.deepEqual(lineAmount("15.00", 2, "15"), { value: "15", problem: "" });
  assert.equal(lineAmount("15.01", 2, "15").problem, "exceeds");
  assert.equal(lineAmount("1.001", 2, "15").problem, "scale");
  assert.equal(lineAmount("0", 2, "15").problem, "zero");
  assert.equal(lineAmount("-1", 2, "15").problem, "format");
  assert.equal(lineAmount("abc", 2, "15").problem, "format");
  assert.deepEqual(lineAmount("١٢٫٥", 2, "15"), { value: "12.5", problem: "" });
  const lines = inspection().lines;
  const draft = creditDraft(lines, { 0: "5", 1: "0.25" }, 2, (i) => lines[i].amount);
  assert.deepEqual(draft.lines, [{ line: 0, amount: "5" }, { line: 1, amount: "0.25" }]);
  assert.equal(draft.total, "5.25");
  assert.equal(linesField(draft.lines), '[{"line":0,"amount":"5"},{"line":1,"amount":"0.25"}]');
  assert.deepEqual(creditDraft(lines, { 0: "20" }, 2, (i) => lines[i].amount).problems, { 0: "exceeds" });
});

test("remaining amounts subtract only the applied credit note of this document", () => {
  const list = parseCorrectionList(listBody({ corrections: [
    correctionRow({ state: "applied", approver: "b", approved_at: "2026-12-03T10:00:00Z", credit_note: { id: "cn-cor-1", total: "5", dated: "2026-12-03", lines: [{ line: 0, amount: "5" }] } }),
    correctionRow({ id: "cor-2", state: "withdrawn", withdrawn_at: "2026-12-02T10:00:00Z", lines: [{ line: 0, amount: "9" }] }),
  ] }));
  const left = remainingOf(inspection().lines, list, "draft-north-01");
  assert.equal(left(0), "10");
  assert.equal(left(1), "1");
});

test("requests are offered only on the issued document of a closed run, one credit per document, then reissue", () => {
  const row = summaryRow();
  const month = loaded(parseCorrectionList(listBody({ corrections: [], chains: [], totals: [], unlinked: ["draft-north-03"] })));
  const spare = [...documents(), summaryRow({ draft: "draft-north-03", digest: hex("f") })];
  const none = loaded(parseCorrectionList(listBody({ corrections: [], chains: [], totals: [] })));
  assert.deepEqual(requestGate("credit", row, closedLink(), none, row.draft, month, spare), { allowed: true });
  assert.deepEqual(requestGate("credit", row, runLinkOf(loadedRun([runRow("sample-contract-01", "done")]), "sample-contract-01"), none, row.draft, month, spare), { allowed: false, reason: "run_open" });
  assert.deepEqual(requestGate("credit", row, closedLink("open"), none, row.draft, month, spare), { allowed: false, reason: "not_recorded" });
  assert.deepEqual(requestGate("credit", summaryRow({ review_state: "prepared" }), closedLink(), none, row.draft, month, spare), { allowed: false, reason: "not_issued" });
  assert.deepEqual(requestGate("credit", row, closedLink(), { kind: "failed", code: "x" }, row.draft, month, spare), { allowed: false, reason: "unread" });
  assert.deepEqual(requestGate("credit", row, closedLink(), null, row.draft, month, spare), { allowed: false, reason: "loading" });
  const pending = loaded(parseCorrectionList(listBody()));
  assert.deepEqual(requestGate("reissue", row, closedLink(), pending, row.draft, month, spare), { allowed: false, reason: "pending" });
  const used = loaded(parseCorrectionList(listBody({ corrections: [correctionRow({ state: "applied", approver: "b", approved_at: "2026-12-03T10:00:00Z",
    credit_note: { id: "cn-cor-1", total: "5", dated: "2026-12-03", lines: [{ line: 0, amount: "5" }] } })],
  chains: [{ root: row.draft, head: row.draft, currency: "USD", documents: [{ draft: row.draft, total: "16", credited: "5", effective: "11", replaced_by: "" }], open: "" }] })));
  assert.deepEqual(requestGate("credit", row, closedLink(), used, row.draft, month, spare), { allowed: false, reason: "credit_used" });
  assert.deepEqual(requestGate("reissue", row, closedLink(), used, row.draft, month, spare), { allowed: true });
  const replaced = loaded(parseCorrectionList(listBody({ corrections: [], chains: [{ root: row.draft, head: "draft-north-02", currency: "USD", open: "",
    documents: [{ draft: row.draft, total: "16", credited: "16", effective: "0", replaced_by: "draft-north-02" }, { draft: "draft-north-02", total: "20", credited: "0", effective: "20", replaced_by: "" }] }] })));
  assert.deepEqual(requestGate("reissue", row, closedLink(), replaced, row.draft, month, spare), { allowed: false, reason: "replaced" });
  const head = summaryRow({ draft: "draft-north-02" });
  assert.deepEqual(requestGate("credit", head, closedLink("open"), replaced, head.draft, month, spare), { allowed: true }, "a replacement is corrected without being the issue evidence");
  assert.deepEqual(requestGate("reissue", row, closedLink(), none, row.draft, null, spare), { allowed: false, reason: "loading" });
  assert.deepEqual(requestGate("credit", row, closedLink(), none, row.draft, { kind: "failed", code: "period_unknown" }, spare), { allowed: false, reason: "month_unread" });
  const other = summaryRow({ draft: "draft-north-03", digest: hex("f") });
  assert.deepEqual(requestGate("credit", other, closedLink(), none, other.draft, month, spare), { allowed: false, reason: "not_evidence" }, "an approved document that is not the issue evidence is not corrected");
  const partial = loaded(parseCorrectionList(listBody({ corrections: [], chains: [], totals: [], unlinked: [], partial: true })));
  assert.deepEqual(requestGate("reissue", row, closedLink(), none, row.draft, partial, spare), { allowed: false, reason: "replacement_unknown" });
  assert.deepEqual(requestGate("credit", row, closedLink(), none, row.draft, partial, spare), { allowed: true });
  assert.deepEqual(requestGate("reissue", row, closedLink(), none, row.draft, month, documents()), { allowed: false, reason: "no_replacement" });
  assert.equal(markerOf(month, "draft-north-03"), "");
  assert.equal(markerOf(replaced, row.draft), "replaced");
  assert.equal(markerOf(replaced, head.draft), "replacement");
  assert.equal(markerOf(pending, row.draft), "pending");
  assert.equal(markerOf(used, row.draft), "credited");
});

test("approval is blocked for the requester, the original's approver and the replacement's people; withdraw only for the requester", () => {
  const docs = [...documents(), summaryRow({ draft: "draft-north-02", digest: hex("e"), submitter: "repl-sub", review_actor: "repl-app", total: "20.00" })];
  const credit = parseCorrectionList(listBody()).corrections[0];
  assert.equal(approveBlock(credit, "sample-admin", "journey-reviewer", docs), "requester");
  assert.equal(approveBlock(credit, "journey-reviewer", "journey-reviewer", docs), "original_approver");
  assert.equal(approveBlock(credit, "sample-admin-2", "journey-reviewer", docs), "");
  const reissue = parseCorrectionList(listBody({ corrections: [correctionRow({ kind: "reissue", lines: [], replacement: { draft: "draft-north-02", total: "20" } })] })).corrections[0];
  assert.equal(approveBlock(reissue, "repl-sub", "journey-reviewer", docs), "replacement_person");
  assert.equal(approveBlock(reissue, "repl-app", "journey-reviewer", docs), "replacement_person");
  const list = parseCorrectionList(listBody({ unlinked: ["draft-north-02", "draft-south-01"] }));
  assert.deepEqual(replacementOptions(docs, summaryRow(), list).map((d) => d.draft), ["draft-north-02"], "same contract, month and currency, approved and unlinked");
});

test("every refusal and blocker has words in three languages, and nouns follow the mode", () => {
  for (const mode of ["msp", "single_enterprise", "group"] as const) {
    const copy = correctionCopy(mode);
    for (const l of ["en", "ko", "ar"] as const) {
      for (const code of correctionRefusalKeys) assert.ok(copy.refusal(l, code).length > 10, `${mode} ${l} ${code}`);
      for (const b of ["loading", "unread", "not_issued", "run_open", "run_unknown", "not_recorded", "not_evidence", "replaced", "pending", "credit_used", "nothing_left", "month_unread", "replacement_unknown", "no_replacement"] as const) assert.ok(copy.blocker(l, b));
    }
  }
  assert.match(correctionCopy("single_enterprise").blocker("en", "run_open"), /internal cost run/);
  assert.doesNotMatch(correctionCopy("single_enterprise").refusal("en", "replacement_mismatch"), /customer/);
  assert.match(correctionCopy("msp").refusal("en", "unknown_code"), /\(unknown_code\)\. Nothing was recorded\./);
});

test("the commands carry exactly the fields the server defines", () => {
  const lines = [{ line: 0, amount: "5" }, { line: 1, amount: "0.25" }];
  assert.deepEqual(creditFields("draft-north-01", hex("a"), lines), { original: "draft-north-01", original_digest: hex("a"), kind: "credit", lines: '[{"line":0,"amount":"5"},{"line":1,"amount":"0.25"}]' });
  assert.deepEqual(reissueFields("draft-north-01", hex("a"), summaryRow({ draft: "draft-north-02", digest: hex("e") })),
    { original: "draft-north-01", original_digest: hex("a"), kind: "reissue", replacement: "draft-north-02", replacement_digest: hex("e") });
  const item = parseCorrectionList(listBody()).corrections[0];
  assert.deepEqual(decisionFields(true, item), { digest: hex("9") });
  assert.deepEqual(decisionFields(false, item), {});
});

test("credit lines that do not fit one command field are refused before sending", () => {
  const many = Array.from({ length: 200 }, (_, i) => ({ line: i, amount: "123456789.123456" }));
  assert.ok(new TextEncoder().encode(linesField(many)).length > maxLinesBytes);
  assert.equal(linesTooLong(many), true);
  assert.equal(linesTooLong(many.slice(0, 20)), false);
});

test("refusals without a field and generic server codes have their own words", () => {
  assert.equal(correctionRefusal(new AdminError("refused", [], 0, "", "prerequisite_failed")), "prerequisite_failed");
  assert.equal(correctionRefusal(new AdminError("refused", ["credit_used"], 0, "", "prerequisite_failed")), "credit_used");
  const copy = correctionCopy("msp");
  for (const code of ["prerequisite_failed", "invalid_request", "unsupported_capability", "authority_unavailable", "internal_error"]) assert.doesNotMatch(copy.refusal("en", code), /server refused the request/, code);
  assert.match(copy.refusal("en", "unsupported_capability"), /sample seed/);
  assert.equal(correctionsHref(new URLSearchParams("lang=ko&period=2026-10&customer=x"), "2026-11"), "#/invoices?lang=ko&period=2026-11&view=corrections");
});
