import assert from "node:assert/strict";
import test from "node:test";
import { AdminError } from "../../../../service/admin";
import { DownloadMismatch, downloadFile, exportDetailOf, exportListOf, loadExports } from "./api";
import { exportDetail, exportList, exportRow } from "./fixtures";
import { invoicesHref, chosenPeriod, confirmGate, customerOptions, downloadGate, fileHref, fileRole, listHref, orphanCount, scopeOf, shortTime, shownExports } from "./model";
import { handoffCopy, refusalKeys, textKeys } from "./copy";
import { refusalCodes } from "./model";

const wire = (v: unknown) => JSON.parse(JSON.stringify(v)) as Record<string, unknown>;

test("the list and detail reads accept the server shape and refuse a malformed one", () => {
  const list = exportList();
  const parsed = exportListOf(wire({ ...list, next: null }), "2026-11");
  assert.equal(parsed.exports.length, 3);
  assert.equal(parsed.exports[1].confirmed_by, "sample-admin-2");
  assert.equal(parsed.ready[0].total, "1234.56");
  assert.throws(() => exportListOf(wire({ ...list, period: "2026-10" }), "2026-11"));
  assert.throws(() => exportListOf(wire({ ...list, exports: [{ ...exportRow(), total: 16 }] }), "2026-11"), "amounts stay strings");
  assert.throws(() => exportListOf(wire({ ...list, exports: [{ ...exportRow(), state: "confirmed" }] }), "2026-11"), "confirmed needs a confirmer");
  assert.throws(() => exportListOf(wire({ ...list, ready_state: "maybe" }), "2026-11"));
  const detail = exportDetailOf(wire({ export: exportDetail() }), exportRow().export);
  assert.equal(detail.lines[1].net, "4.75");
  assert.throws(() => exportDetailOf(wire({ export: exportDetail() }), "xp-other"));
});

test("paging follows next and stops at the page bound", async () => {
  const asked: string[] = [];
  const reader = { read: async (path: string) => { asked.push(path); return wire({ ...exportList({ exports: [exportRow({ export: "xp-" + String(asked.length).repeat(40) })] }), next: "xp-n" + asked.length }); } };
  const got = await loadExports(reader, "2026-11", "sample-le-north");
  assert.equal(asked.length, 5);
  assert.equal(asked[0], "/exports?period=2026-11&customer=sample-le-north");
  assert.equal(asked[1], "/exports?period=2026-11&customer=sample-le-north&after=xp-n1");
  assert.equal(got.exports.length, 5);
  assert.equal(got.next, "xp-n5");
});

test("confirm is blocked for the generator and for a document that no longer stands; download waits for confirmation", () => {
  assert.deepEqual(confirmGate(exportRow(), "sample-admin-2"), { allowed: true });
  assert.deepEqual(confirmGate(exportRow(), "sample-admin"), { allowed: false, reason: "self" });
  assert.deepEqual(confirmGate(exportRow({ document_state: "not_current" }), "x"), { allowed: false, reason: "not_current" });
  assert.deepEqual(confirmGate(exportRow({ document_state: "unavailable" }), "x"), { allowed: false, reason: "unavailable" });
  assert.deepEqual(confirmGate(exportRow({ state: "confirmed" }), "x"), { allowed: false, reason: "confirmed" });
  assert.deepEqual(downloadGate(exportRow()), { allowed: false });
  assert.deepEqual(downloadGate(exportRow({ state: "confirmed", document_state: "not_current" })), { allowed: true, replaced: true });
});

test("orphaned files are hidden until asked for, and routes keep the scope", () => {
  const rows = exportList().exports;
  assert.equal(orphanCount(rows), 1);
  assert.equal(shownExports(rows, false).length, 2);
  assert.equal(shownExports(rows, true).length, 3);
  const q = new URLSearchParams("lang=ar&period=2026-11&customer=sample-le-north&junk=1");
  assert.deepEqual(scopeOf(q), { period: "2026-11", customer: "sample-le-north" });
  assert.equal(listHref(q), "#/handoffs?lang=ar&period=2026-11&customer=sample-le-north");
  assert.equal(invoicesHref(q), "#/invoices?lang=ar&period=2026-11&customer=sample-le-north");
  assert.equal(chosenPeriod(scopeOf(q), ["2026-12"]), "");
  assert.equal(fileHref("xp-1", q, "reconciliation"), "#/handoffs/xp-1/reconciliation?lang=ar&period=2026-11&customer=sample-le-north");
  assert.equal(chosenPeriod({ period: "", customer: "" }, ["2026-11", "2026-10"]), "2026-11");
  assert.equal(chosenPeriod({ period: "2026-10", customer: "" }, ["2026-11", "2026-10"]), "2026-10");
  assert.equal(fileRole("xp-1", "xp-1.detail.csv"), "detail");
  assert.equal(fileRole("xp-1", "xp-2.xlsx"), null);
});

test("every refusal code has copy in three languages and every text has three non-empty translations", () => {
  for (const code of refusalCodes) assert.ok(refusalKeys.includes(code), code);
  for (const mode of ["msp", "single_enterprise", "group"] as const) {
    const c = handoffCopy(mode);
    for (const k of textKeys) for (const l of ["en", "ko", "ar"] as const) assert.ok(c.t(l, k).trim(), `${mode} ${k} ${l}`);
  }
  assert.equal(handoffCopy("single_enterprise").t("en", "colCustomer"), "Department");
  assert.equal(handoffCopy("group").t("en", "colCustomer"), "Group company");
  assert.equal(handoffCopy("msp").t("en", "colCustomer"), "Customer");
  assert.equal(handoffCopy("msp").t("ko", "confirmedGate", { who: "sample-admin-2" }), "확인자: sample-admin-2");
  assert.match(handoffCopy("msp").t("en", "held"), /^Downloads are paused: the installation is on hold or the file service is unavailable\. Nothing was saved\.$/);
  assert.equal(shortTime("2026-11-20T09:05:07.123Z"), "2026-11-20 09:05 UTC");
  assert.equal(shortTime("t"), "t");
  assert.deepEqual(customerOptions(new Map([["b", "Beta"], ["a", "Alpha"]]), "").map((c) => c.id), ["a", "b"]);
  assert.deepEqual(customerOptions(new Map([["a", "Alpha"]]), "z").map((c) => c.id), ["z", "a"]);
});

test("a download is saved only when its SHA-256 matches the header", async () => {
  const body = new TextEncoder().encode("a,b\n1,2\n");
  const respond = (header: string) => (async () => new Response(body, { status: 200, headers: { "X-Content-SHA256": header } })) as unknown as typeof fetch;
  const real = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", body)), (b) => b.toString(16).padStart(2, "0")).join("");
  const ok = await downloadFile("c", "xp-1", "xp-1.detail.csv", respond(real));
  assert.equal(ok.digest, real);
  await assert.rejects(downloadFile("c", "xp-1", "xp-1.detail.csv", respond("0".repeat(64))), DownloadMismatch);
  const refused = (async () => new Response(JSON.stringify({ code: "prerequisite_failed", fields: ["not_confirmed"] }), { status: 422 })) as unknown as typeof fetch;
  await assert.rejects(downloadFile("c", "xp-1", "xp-1.xlsx", refused), (e: unknown) => e instanceof AdminError && e.code === "prerequisite_failed" && e.fields[0] === "not_confirmed");
  const held = (async () => new Response(JSON.stringify({ code: "dependency_unavailable" }), { status: 503 })) as unknown as typeof fetch;
  await assert.rejects(downloadFile("c", "xp-1", "xp-1.xlsx", held), (e: unknown) => e instanceof AdminError && e.code === "dependency_unavailable");
});
