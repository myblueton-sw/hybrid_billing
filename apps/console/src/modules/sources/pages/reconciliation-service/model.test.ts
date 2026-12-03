import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { lineOf, profileOf, reconcileReads, rightsOf, runDetailOf, runListOf } from "./api";
import { hashWithRun, indicatorsOf, itemsFor, readFailureOf, reasonGroups, sectionOf, selectedRun } from "./model";
import { reasonText, refusalText, tabLabel } from "./copy";
import { listBody, liveBody, readyCostUndetermined, tombstoneBody } from "./fixtures";

test("the run list parses rows, the server revision and the caller's rights", () => {
  const list = runListOf(listBody);
  assert.equal(list.rows.length, 2);
  assert.equal(list.serverRevision, "r42");
  assert.deepEqual(list.rights, { run: true, explain: false, approve: true });
  assert.equal(list.rows[1].evicted, true);
  assert.equal(runListOf({ ...listBody, rights: undefined }).rights, null);
  assert.throws(() => runListOf({ ...listBody, runs: "x" }), AdminError);
  assert.throws(() => rightsOf({ run: "yes", explain: true, approve: true }), AdminError);
  assert.throws(() => runListOf({ ...listBody, runs: [{ ...listBody.runs[0], run: "" }] }), AdminError);
});

test("a run read parses live and tombstone bodies and refuses other shapes", () => {
  const live = runDetailOf(liveBody);
  assert.equal(live.kind, "live");
  if (live.kind === "live") {
    assert.equal(live.serverRevision, "r42");
    assert.equal(live.revision, 1);
    assert.equal(live.recorded.reconciled, true);
    assert.equal(live.billingLink, null);
  }
  const gone = runDetailOf(tombstoneBody);
  assert.equal(gone.kind, "tombstone");
  if (gone.kind === "tombstone") assert.equal(gone.tombstone.evictedAt, "2046-11-16T09:00:00Z");
  assert.throws(() => runDetailOf({ ...liveBody, evicted: "no" }), AdminError);
  assert.throws(() => runDetailOf({ ...liveBody, revision: 1.5 }), AdminError);
  assert.throws(() => runDetailOf({ ...liveBody, readiness: null }), AdminError);
});

test("lines keep the recorded check apart and the profile parses both versions", () => {
  assert.equal(lineOf({ line: "l1", category: "tax", amount: "1.5", currency: "USD", item_type: "document_line", item: "tax", evidence: "e", check_as_recorded: null }).check, null);
  const p = profileOf({ active: { version: 1, name: "reconcile-profile-v1", bases: ["provider_document"], provisional: true }, pending: null, server_revision: "r1" });
  assert.equal(p.active?.provisional, true);
  assert.equal(p.pending, null);
});

test("the two indicators are independent, including ready to bill with an undetermined cost", () => {
  const fixture = runDetailOf(readyCostUndetermined);
  assert.equal(fixture.kind, "live");
  if (fixture.kind !== "live") return;
  assert.deepEqual(indicatorsOf(fixture.readiness), { billing: "ready", cost: "undetermined" });
  assert.deepEqual(indicatorsOf({ verdict: "ready", cost: "determined", reasons: [], notes: [] }), { billing: "ready", cost: "determined" });
  assert.deepEqual(indicatorsOf({ verdict: "not_ready", cost: "undetermined", reasons: [], notes: [] }), { billing: "not_ready", cost: "undetermined" });
  assert.deepEqual(indicatorsOf({ verdict: "maybe", cost: "", reasons: [], notes: [] }), { billing: "unrecognised", cost: "unrecognised" });
});

test("reasons group as permanent, to resolve, temporary, then notes", () => {
  const groups = reasonGroups({ verdict: "not_ready", cost: "undetermined", reasons: ["inputs_unavailable", "lines_unchecked", "superseded", "input_superseded"], notes: ["internal_zero"] });
  assert.deepEqual(groups.map((g) => g.group), ["permanent", "resolve", "temporary", "notes"]);
  assert.deepEqual(groups[0].codes, ["superseded", "input_superseded"]);
  assert.deepEqual(groups[2].codes, ["inputs_unavailable"]);
  assert.deepEqual(reasonGroups({ verdict: "ready", cost: "determined", reasons: [], notes: [] }), []);
});

test("read failures map to their states", () => {
  assert.equal(readFailureOf(new AdminError("denied", [], 0, "", "permission_denied")), "permission");
  assert.equal(readFailureOf(new AdminError("unauthenticated", [], 0, "", "csrf_refused")), "session");
  assert.equal(readFailureOf(new AdminError("unavailable", [], 0, "", "unsupported_command")), "notFound");
  assert.equal(readFailureOf(new AdminError("stage", [], 0, "", "invalid_stage")), "notClosed");
  assert.equal(readFailureOf(new AdminError("busy", [], 0, "", "dependency_unavailable")), "failed");
  assert.equal(readFailureOf(new Error("x")), "failed");
});

test("selection lives in the hash and only accepts identifiers", () => {
  assert.equal(selectedRun(new URLSearchParams("run=sample-recon-ready")), "sample-recon-ready");
  assert.equal(selectedRun(new URLSearchParams("run=a b")), "");
  assert.equal(hashWithRun("#/reconciliation?lang=ko", "r1"), "#/reconciliation?lang=ko&run=r1");
  assert.equal(hashWithRun("#/reconciliation?lang=ko&run=r1", ""), "#/reconciliation?lang=ko");
  assert.equal(sectionOf("erp"), "erp");
  assert.equal(sectionOf("other"), "source");
});

test("item IDs are stable and scoped to S06", () => {
  for (const ids of [itemsFor("source", "", false), itemsFor("source", "r", false), itemsFor("source", "r", true), itemsFor("sales", "", false)]) {
    assert.ok(ids.every((id) => id.startsWith("S06:recon:")));
    assert.equal(new Set(ids).size, ids.length);
  }
  assert.ok(itemsFor("source", "r", true).includes("S06:recon:state:tombstone"));
});

test("copy names every code with words in three languages and labels the correction blocker", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    for (const code of ["not_closed", "unexplained_residual", "superseded", "input_superseded", "inputs_unavailable", "lines_unchecked", "line_evidence_superseded", "voided", "internal_zero"]) {
      assert.notEqual(reasonText(l, code), code);
    }
    assert.match(refusalText(l, "correction", "superseded", 3), /3/);
    assert.equal(tabLabel(l, "erp")?.includes("ERP"), true);
  }
  assert.equal(refusalText("en", "correction", "superseded", 3), "Blocks a correction only to a revision below r3");
  assert.equal(reasonText("en", "brand_new"), "Reason not recognised");
});

test("reads go to the reconciliation paths with bounded pages", async () => {
  const paths: string[] = [];
  const reads = reconcileReads({ read: async (path: string) => { paths.push(path); return path.includes("profile") ? { active: null, pending: null } : path.endsWith("/closes") ? { run: "r", evicted: false, closes: [], total: 0 } : path.includes("/lines") ? { run: "r", evicted: false, lines: [], total: 0, after: 0, limit: 25 } : path.startsWith("/reconciliation/runs/") ? liveBody : listBody; } });
  await reads.runs(0);
  await reads.run("a/b");
  await reads.lines("r", 25);
  await reads.closes("r");
  await reads.profile();
  assert.deepEqual(paths, ["/reconciliation/runs?after=0&limit=25", "/reconciliation/runs/a%2Fb", "/reconciliation/runs/r/lines?after=25&limit=25", "/reconciliation/runs/r/closes", "/reconciliation/profile"]);
  await assert.rejects(reconcileReads({ read: async () => ({ runs: 3 }) }).runs(0), AdminError);
});
