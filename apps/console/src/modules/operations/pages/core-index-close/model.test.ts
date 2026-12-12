import assert from "node:assert/strict";
import test from "node:test";
import { cycleDetailOf, cyclePageOf, loadContractParties, loadCycle, loadCycles, Malformed } from "./api";
import { closeStanding, customerTitle, cycleHref, itemRows, listHref, mergeItems, monthHref, newestFirst, orderedStages, pastDueRows, pastDueSince, selectionOf, when } from "./model";
import { closedCycle, cycle, detailBody, listBody, policyChanged } from "./fixtures";

test("the cycle list parses policy, cycles and the close record, and refuses a malformed body instead of showing it", () => {
  const page = cyclePageOf(listBody([cycle(), closedCycle], policyChanged, "bill-run-2027-01"));
  assert.deepEqual(page.policy, { calendarApproval: "off", changedBy: "sample-admin", changedAt: "2027-01-03T09:00:00Z" });
  assert.equal(page.next, "bill-run-2027-01");
  assert.equal(page.cycles[1].close?.approver, "sample-admin2");
  assert.deepEqual(page.cycles.map(closeStanding), ["not_proposed", "closed"]);
  assert.equal(cyclePageOf(listBody([])).policy.changedBy, "");
  for (const bad of [
    { ...listBody([]), read_only: false },
    listBody([cycle({ period: "2027-13" })]),
    listBody([cycle(), cycle()]),
    listBody([cycle({ close: { state: "closed", proposer: "a", proposed_at: "2027-01-05T09:00:00Z", digest: "x", customers: 1 } })]),
    listBody([], { calendar_approval: "maybe" }),
    listBody([], { calendar_approval: "off", changed_by: "a" }),
  ]) assert.throws(() => cyclePageOf(bad as Record<string, unknown>), Malformed);
});

test("the cycle detail keeps stage progress and items, and checks that progress adds up", () => {
  const d = cycleDetailOf(detailBody(), "bill-run-2027-01");
  assert.deepEqual(orderedStages(d.stages).map((s) => s.stage), ["approve", "issue"]);
  assert.equal(d.items.find((x) => x.contract === "demo-contract-retail" && x.stage === "approve")?.waiverPending, true);
  assert.equal(d.items.find((x) => x.contract === "demo-contract-retail" && x.stage === "issue")?.last, null);
  assert.deepEqual(itemRows(d.items).map((r) => [r.contract, [...r.byStage.keys()].sort()]), [["demo-contract-retail", ["approve", "issue"]], ["sample-contract-01", ["approve", "issue"]]]);
  assert.throws(() => cycleDetailOf(detailBody(), "bill-run-2027-02"), Malformed);
  const broken = detailBody();
  (broken.cycle.stages[0].progress as Record<string, unknown>).done = 5;
  assert.throws(() => cycleDetailOf(broken, "bill-run-2027-01"), Malformed);
  const merged = mergeItems(d.items, [d.items[0], { ...d.items[0], contract: "z-contract" }]);
  assert.equal(merged.length, d.items.length + 1);
});

test("links carry only the language, and the selection refuses an ID the API would not accept", () => {
  const q = new URLSearchParams("lang=ko&cycle=bill-run-2027-01&period=x");
  assert.equal(listHref(q), "#/closing?lang=ko");
  assert.equal(cycleHref("bill-run-2027-01", q), "#/closing?cycle=bill-run-2027-01&lang=ko");
  assert.equal(monthHref("2027-01", new URLSearchParams()), "#/billing-runs/2027-01");
  assert.deepEqual(selectionOf(q), { kind: "cycle", id: "bill-run-2027-01", past: "" });
  assert.deepEqual(selectionOf(new URLSearchParams("cycle=bill-run-2027-01&past=approve")), { kind: "cycle", id: "bill-run-2027-01", past: "approve" });
  assert.deepEqual(selectionOf(new URLSearchParams("cycle=bill-run-2027-01&past=a b")), { kind: "cycle", id: "bill-run-2027-01", past: "" });
  assert.equal(cycleHref("bill-run-2027-01", q, "approve"), "#/closing?cycle=bill-run-2027-01&past=approve&lang=ko");
  assert.deepEqual(selectionOf(new URLSearchParams("cycle=a b")), { kind: "unknown" });
  assert.deepEqual(selectionOf(new URLSearchParams()), { kind: "list" });
  assert.equal(when("2027-02-03T18:00:00Z"), "2027-02-03 18:00 UTC");
  assert.equal(when(""), "—");
  assert.deepEqual(newestFirst(cyclePageOf(listBody([cycle({ id: "bill-run-2026-11", period: "2026-11" }), cycle()])).cycles).map((x) => x.period), ["2027-01", "2026-11"]);
});

test("the loaders read the closing paths with the after cursor, and contract names come from the bill-run rows", async () => {
  const paths: string[] = [];
  const reader = {
    read: async (path: string) => {
      paths.push(path);
      if (path.startsWith("/bill-runs/")) return { rows: [{ contract: "sample-contract-01", customer: "sample-le-north", contract_name: "North managed cloud (sample)" }, { contract: "x", contract_name: "" }, null] };
      return path.startsWith("/closing/cycles/") ? detailBody() : listBody([cycle()]);
    },
  };
  await loadCycles(reader);
  await loadCycles(reader, "bill-run-2026-12");
  await loadCycle(reader, "bill-run-2027-01", "sample-contract-01");
  const names = await loadContractParties(reader, "2027-01");
  assert.deepEqual(paths, ["/closing/cycles", "/closing/cycles?after=bill-run-2026-12", "/closing/cycles/bill-run-2027-01?after=sample-contract-01", "/bill-runs/2027-01"]);
  assert.deepEqual([...names], [["sample-contract-01", { customer: "sample-le-north", name: "North managed cloud (sample)" }]]);
});

test("a step is past due for a customer exactly when the stage's shared due date has passed for its state, and the filter keeps only those customers", () => {
  const d = cycleDetailOf(detailBody(), "bill-run-2027-01");
  const [approve, issue] = orderedStages(d.stages);
  const item = (contract: string, stage: string) => d.items.find((x) => x.contract === contract && x.stage === stage)!;
  assert.equal(pastDueSince(approve, item("demo-contract-retail", "approve")), "2027-02-04T18:00:00Z");
  assert.equal(pastDueSince(approve, item("sample-contract-01", "approve")), "");
  assert.equal(pastDueSince(issue, item("demo-contract-retail", "issue")), "");
  assert.equal(pastDueSince(undefined, item("demo-contract-retail", "approve")), "");
  const held = { ...item("demo-contract-retail", "approve"), state: "held" as const };
  assert.equal(pastDueSince(approve, held), "");
  assert.equal(pastDueSince({ ...approve, progress: { ...approve.progress, held: 1, heldPastDue: 1 } }, held), "2027-02-04T18:00:00Z");
  assert.deepEqual(pastDueRows(itemRows(d.items), approve).map((r) => r.contract), ["demo-contract-retail"]);
  assert.deepEqual(pastDueRows(itemRows(d.items), issue), []);
});

test("the customer name comes first, then the contract name and ID; missing names fall back to the contract ID", () => {
  const names = new Map([["sample-le-north", "North Holdings (sample)"]]);
  assert.deepEqual(customerTitle("sample-contract-01", { customer: "sample-le-north", name: "North managed cloud (sample)" }, names), { title: "North Holdings (sample)", sub: "North managed cloud (sample) · sample-contract-01" });
  assert.deepEqual(customerTitle("sample-contract-01", { customer: "unknown", name: "North managed cloud (sample)" }, names), { title: "North managed cloud (sample)", sub: "sample-contract-01" });
  assert.deepEqual(customerTitle("c-1", undefined, names), { title: "c-1", sub: "" });
});
