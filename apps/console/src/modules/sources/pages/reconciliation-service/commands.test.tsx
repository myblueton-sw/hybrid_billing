import { test } from "node:test";
import assert from "node:assert/strict";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError, adminClient, attempt, type AdminClient } from "../../../../service/admin";
import { reconcileReads, runDetailOf, type LiveRun, type ReconcileReads } from "./api";
import { ActionsSection, commandId, describeFor, doneText, listRevision, NoOpenRight, reconcileTarget, runRevision, runTarget, type CommandContext } from "./command-parts";
import { LiveDetail } from "./RunDetail";
import { commandRefusalOf, itemsFor, runActions, suggestedRunId, type RunAction } from "./model";
import { liveBody, listBody, tombstoneBody } from "./fixtures";

const live = (extra: Record<string, unknown> = {}) => runDetailOf({ ...liveBody, ...extra }) as LiveRun;
const text = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ");
const all = { run: true, explain: true, approve: true };
const panel = () => <p>panel</p>;
const section = (d: LiveRun, rights: Parameters<typeof runActions>[1], l: "en" | "ko" | "ar" = "en", opened: "lineAdd" | null = null) =>
  renderToStaticMarkup(<ActionsSection l={l} d={d} rights={rights} opened={opened} onToggle={() => undefined} panel={panel} />);
const byKind = (actions: RunAction[]) => Object.fromEntries(actions.map((a) => [a.kind, a.offer ? "offer" : a.why]));
const openRun = { state: "open", recorded: { verdict: "", reconciled: false, unchecked: 0 } };
const unused = {} as AdminClient;
const reads = {} as ReconcileReads;
const ctx: CommandContext = { l: "en", api: unused, reads, onDone: () => undefined, onClosed: () => undefined };
const stage = new AdminError("stage", [], 0, "", "invalid_stage", "req-1");

test("an open run offers line add and close; a line check needs lines and a document link; reopen needs a closed run", () => {
  assert.deepEqual(byKind(runActions(live({ ...openRun, lines: 0 }), all)), { lineAdd: "offer", lineCheck: "noLines", close: "offer", reopen: "notClosed" });
  assert.deepEqual(byKind(runActions(live({ ...openRun, lines: 2 }), all)), { lineAdd: "offer", lineCheck: "offer", close: "offer", reopen: "notClosed" });
  assert.equal(byKind(runActions(live({ ...openRun, lines: 2, document_link: null }), all)).lineCheck, "noDocument");
});

test("a closed run offers reopen only when it was closed unexplained against a provider document", () => {
  const unexplained = { state: "closed", recorded: { verdict: "unexplained", reconciled: false, unchecked: 1 } };
  assert.deepEqual(byKind(runActions(live(unexplained), all)), { lineAdd: "notOpen", lineCheck: "offer", close: "notOpen", reopen: "offer" });
  assert.equal(byKind(runActions(live(), all)).reopen, "explained");
  assert.equal(byKind(runActions(live({ ...unexplained, basis: "independent_price" }), all)).reopen, "basis");
});

test("superseded and voided runs take no step, and the reason says which", () => {
  assert.deepEqual(new Set(Object.values(byKind(runActions(live({ ...openRun, superseded: true, lines: 1 }), all)))), new Set(["superseded"]));
  assert.deepEqual(new Set(Object.values(byKind(runActions(live({ state: "voided", lines: 1 }), all)))), new Set(["voided"]));
});

test("a missing right replaces the step with the right it needs; unknown rights leave the server to check", () => {
  const run = live({ ...openRun, lines: 1 });
  assert.deepEqual(byKind(runActions(run, { run: false, explain: true, approve: true })), { lineAdd: "offer", lineCheck: "offer", close: "noRunRight", reopen: "noRunRight" });
  assert.deepEqual(byKind(runActions(run, { run: true, explain: false, approve: false })), { lineAdd: "noExplainRight", lineCheck: "noExplainRight", close: "offer", reopen: "notClosed" });
  assert.deepEqual(byKind(runActions(run, null)), byKind(runActions(run, all)));
});

test("command ids and targets are the ones the server declares", () => {
  assert.equal(commandId("open"), "reconciliation.reconciliation_open");
  assert.equal(commandId("lineAdd"), "reconciliation.reconciliation_line_add");
  assert.equal(commandId("lineCheck"), "reconciliation.reconciliation_line_check");
  assert.equal(commandId("close"), "reconciliation.reconciliation_close");
  assert.equal(commandId("reopen"), "reconciliation.reconciliation_complete");
  assert.equal(reconcileTarget, "reconciliation");
  assert.equal(runTarget("sample-recon-open"), "reconciliation-run:sample-recon-open");
  for (let n = 0; n < 50; n++) assert.match(suggestedRunId(), /^rc-[a-z0-9]{10}$/);
});

test("expected_revision comes from the run read's server_revision, and a tombstone gives none", async () => {
  const stub = (body: unknown) => ({ run: async () => runDetailOf(body), runs: async () => { throw new Error("unused"); } }) as unknown as ReconcileReads;
  assert.equal(await runRevision(stub(liveBody), "sample-recon-ready")(), "r42");
  await assert.rejects(runRevision(stub(tombstoneBody), "sample-recon-gone")(), AdminError);
  await assert.rejects(runRevision(stub({ ...liveBody, server_revision: "" }), "sample-recon-ready")(), AdminError);
  const lists = { runs: async (after: number, limit: number) => { assert.equal(after, 0); assert.equal(limit, 1); return { serverRevision: "r7" }; } } as unknown as ReconcileReads;
  assert.equal(await listRevision(lists)(), "r7");
});

test("a close is sent with the server_revision just read for that run, in the session workspace only", async () => {
  const calls: { url: string; init: RequestInit }[] = [];
  const fetcher = (async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    if (init.method === "GET") return new Response(JSON.stringify({ ...liveBody, run: "sample-recon-open", state: "open", server_revision: "r55" }), { status: 200 });
    return new Response(JSON.stringify({ status: "accepted", business_state: "closed", result_revision: "r56", fields: { run: "sample-recon-open", state: "closed", verdict: "unexplained" } }), { status: 200 });
  }) as typeof fetch;
  const api = adminClient("csrf-1", fetcher);
  const expected = await runRevision(reconcileReads(api), "sample-recon-open")();
  const out = await api.command(commandId("close"), runTarget("sample-recon-open"), expected, "close it", {}, attempt());
  assert.equal(calls[0].url, "/api/v1/reconciliation/runs/sample-recon-open");
  assert.equal(calls[1].url, "/api/v1/commands/reconciliation.reconciliation_close");
  const sent = JSON.parse(String(calls[1].init.body));
  assert.equal(sent.expected_revision, "r55");
  assert.equal(sent.target_id, "reconciliation-run:sample-recon-open");
  assert.equal("workspace" in sent || JSON.stringify(sent).includes("workspace"), false);
  assert.equal(doneText("en", "close", out, "sample-recon-open", "USD"), "Run sample-recon-open closed. Verdict as recorded: Unexplained.");
});

test("refusals map to explanations that name the server code and never a single guessed cause", () => {
  assert.equal(commandRefusalOf("close", stage), "stage");
  assert.equal(commandRefusalOf("open", new AdminError("refused", [], 0, "", "prerequisite_failed")), "limit");
  assert.equal(commandRefusalOf("lineCheck", new AdminError("busy", [], 0, "", "dependency_unavailable")), "busy");
  assert.equal(commandRefusalOf("lineAdd", new AdminError("conflict", [], 0, "", "revision_conflict")), "lineExists");
  assert.equal(commandRefusalOf("close", new AdminError("conflict", [], 0, "", "revision_conflict")), "");
  assert.equal(commandRefusalOf("open", new AdminError("conflict", [], 0, "", "revision_conflict")), "openExists");
  assert.equal(commandRefusalOf("lineCheck", new AdminError("conflict", [], 0, "", "revision_conflict")), "checkConflict");
  assert.equal(commandRefusalOf("lineAdd", new AdminError("invalid", ["amount"], 0, "", "invalid_request")), "");
  assert.equal(commandRefusalOf("lineAdd", new AdminError("invalid", [], 0, "", "invalid_request")), "invalid");
  assert.equal(commandRefusalOf("close", new AdminError("denied")), "");
  assert.equal(commandRefusalOf("close", new Error("x")), "");
  const close = text(renderToStaticMarkup(<>{describeFor(ctx, "close", "sample-recon-open")(stage)}</>));
  assert.match(close, /The server answered invalid_stage\. It does not say which check failed; this step checks the following:/);
  for (const cause of ["The run is not open", "A newer document revision superseded the run", "The internal side is not computed yet"]) assert.ok(close.includes(cause), cause);
  assert.match(close, /Reading the run again…/);
  const open = text(renderToStaticMarkup(<>{describeFor(ctx, "open", "")(stage)}</>));
  assert.match(open, /A higher revision of this document is already known/);
  assert.doesNotMatch(open, /Reading the run again/);
  assert.equal(describeFor(ctx, "close", "r")(new AdminError("conflict", [], 0, "", "revision_conflict")), "");
  assert.match(String(describeFor(ctx, "lineAdd", "r")(new AdminError("conflict", [], 0, "", "revision_conflict"))), /revision_conflict.*already exists with other values/);
  for (const l of ["ko", "ar"] as const) assert.match(text(renderToStaticMarkup(<>{describeFor({ ...ctx, l }, "reopen", "")(stage)}</>)), /invalid_stage/);
});

test("a conflict on open names the code and every cause the server has, not only a changed revision", () => {
  const conflict = new AdminError("conflict", [], 0, "", "revision_conflict");
  const en = String(describeFor(ctx, "open", "")(conflict));
  assert.match(en, /revision_conflict/);
  for (const cause of ["the data changed since the last read", "this run ID is already used with other values", "this document revision already has a run"]) assert.ok(en.includes(cause), cause);
  for (const l of ["ko", "ar"] as const) assert.match(String(describeFor({ ...ctx, l }, "open", "")(conflict)), /revision_conflict/);
  assert.match(String(describeFor(ctx, "lineCheck", "r")(conflict)), /revision_conflict.*a different check is already recorded for this line/);
});

test("the stage causes include every refusal the server maps to invalid_stage for open and line check", () => {
  const open = text(renderToStaticMarkup(<>{describeFor(ctx, "open", "")(stage)}</>));
  assert.match(open, /removed by retention and is not reused/);
  assert.doesNotMatch(open, /rounding/i);
  const check = text(renderToStaticMarkup(<>{describeFor(ctx, "lineCheck", "")(stage)}</>));
  assert.match(check, /The inputs cannot be read now \(temporary\)/);
  assert.match(check, /The line is not a document line, so the server cannot compare it/);
});

test("an open whose internal side could not be computed says so with the reason and its code", () => {
  const pending = { status: "accepted", state: "open", job_id: "", fields: { run: "rc-1", state: "open", internal: "pending", internal_refusal: "inputs_unavailable" } };
  assert.equal(doneText("en", "open", pending, "", ""), "Run rc-1 started. Internal side not computed yet: Inputs cannot be read now (inputs_unavailable).");
  assert.equal(doneText("en", "open", { ...pending, fields: { run: "rc-2", internal: "pending", internal_refusal: "novel" } }, "", ""), "Run rc-2 started. Internal side not computed yet: Reason not recognised (novel).");
  assert.equal(doneText("en", "open", { ...pending, fields: { run: "rc-3", internal: "computed" } }, "", ""), "Run rc-3 started. Internal side computed.");
  assert.equal(doneText("en", "lineCheck", { ...pending, fields: { line: "l1", checked_amount: "1.50" } }, "r", "USD"), "The server checked line l1 on run r: it matches the document record (1.50 USD).");
  assert.equal(doneText("en", "lineAdd", { ...pending, fields: { line: "l1" } }, "r", "USD"), "Line l1 added to run r. The server has not checked it yet.");
  assert.equal(doneText("en", "reopen", { ...pending, fields: {} }, "r", "USD"), "Run r reopened to add lines.");
});

test("the actions section lists every step with a button or the reason in its row", () => {
  const html = section(live({ ...openRun, lines: 0 }), { run: false, explain: true, approve: true });
  for (const item of ["line-add", "line-check", "close", "reopen"]) assert.ok(html.includes(`data-review-item="S06:recon:action:${item}"`), item);
  const rows = html.split("<li").slice(1);
  assert.match(rows[0], /<button[^>]*aria-expanded="false"[^>]*>Add an explanation line<\/button>/);
  assert.doesNotMatch(rows[1], /<button/);
  assert.match(text(rows[1]), /Check a line against the document : No explanation lines are recorded on this run yet\./);
  assert.doesNotMatch(rows[2], /<button/);
  assert.match(text(rows[2]), /needs the right to run reconciliations/);
  assert.doesNotMatch(html, /disabled/);
  const ko = text(section(live({ ...openRun, state: "closed", recorded: { verdict: "explained", reconciled: true, unchecked: 0 } }), all, "ko"));
  assert.match(ko, /이 실행은 종료됨 상태입니다/);
  assert.match(text(section(live(), all)), /Only an open run takes this step; this run is closed\./);
  assert.equal(byKind(runActions(live({ state: "pending", lines: 1 }), all)).lineCheck, "notOpenOrClosed");
  assert.match(text(section(live({ state: "pending", lines: 1 }), all)), /Check a line against the document : Only an open or closed run takes this step; this run is not recognised \(pending\)\./);
  const opened = section(live({ ...openRun, lines: 0 }), all, "en", "lineAdd");
  assert.match(opened, /aria-expanded="true" aria-controls="rs-panel-lineAdd"/);
  assert.match(opened, /<div id="rs-panel-lineAdd"><p>panel<\/p><\/div>/);
});

test("without the run right, open a run is a sentence with no button", () => {
  const without = renderToStaticMarkup(<NoOpenRight l="en" />);
  assert.doesNotMatch(without, /<button/);
  assert.match(without, /data-review-item="S06:recon:action:open"/);
  assert.match(text(without), /Start a run: You cannot do this: it needs the right to run reconciliations\./);
});

test("actions sit after the recorded block and before the void and correction block", () => {
  const html = text(renderToStaticMarkup(<LiveDetail l="en" d={live()} heading={<h3>run</h3>} actions={<ActionsSection l="en" d={live()} rights={all} opened={null} onToggle={() => undefined} panel={panel} />} />));
  const recorded = html.indexOf("As recorded at the last close"), actions = html.indexOf("Actions"), changes = html.indexOf("Void and correction");
  assert.ok(recorded >= 0 && actions > recorded && (changes < 0 || changes > actions), html);
});

test("the reported items include the command items", () => {
  assert.ok(itemsFor("source", "", false).includes("S06:recon:action:open"));
  const detail = itemsFor("source", "r", false);
  for (const item of ["line-add", "line-check", "close", "reopen"]) assert.ok(detail.includes("S06:recon:action:" + item), item);
  assert.ok(!itemsFor("source", "r", true).includes("S06:recon:action:close"));
  assert.equal(listBody.rights.run, true);
});
