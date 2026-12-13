import assert from "node:assert/strict";
import test from "node:test";
import { AdminError } from "../../../../service/admin";
import { loadRun, loadRuns, Malformed, runDetailOf, runOf, runPageOf, type Row } from "./runs-api";
import {
  blockerAction, carriedQuery, rowReady, standingOf, closeControls, currencyDigits, grouped, landingOf, mergeRows, monthHref, moneyIsRounded, moneyText, nextAction, padMinor, percentText, readyCount, roundHalfEven, stepOf,
} from "./runs-model";
import { problemOf, refusalCode } from "./runs-read";
import { closedRun, envelope, fakeReader, rows, run } from "./runs-fixtures";

const detail = (over: Record<string, unknown> = {}, rowList: unknown[] = rows()) => envelope({ run: run(over), rows: rowList });
const parsedRows = (): Row[] => runDetailOf(detail(), "2027-01").rows;

test("legacy keys land per design section 4.0: runs is the list, Month details keys open that section, a month object opens the month", () => {
  assert.deepEqual(landingOf(undefined, "runs"), { kind: "list", section: null });
  assert.deepEqual(landingOf(undefined, "inputs"), { kind: "list", section: "inputs" });
  assert.deepEqual(landingOf("2027-01", "runs"), { kind: "month", period: "2027-01", section: null });
  for (const key of ["inputs", "trace", "comparison", "validation", "recognition"]) assert.deepEqual(landingOf("2027-01", key), { kind: "month", period: "2027-01", section: key });
  assert.deepEqual(landingOf("RUN-0001", "comparison"), { kind: "unknown-object", section: "comparison" });
  assert.deepEqual(landingOf("2027-13", ""), { kind: "unknown-object", section: null });
  assert.deepEqual(landingOf("2027-01", "charges"), { kind: "month", period: "2027-01", section: null });
});

test("month links keep language and service mode, drop screen-local keys and apply changes", () => {
  const query = carriedQuery(new URLSearchParams("lang=ko&service=api&row=x&view=inputs&focus-period=2026-10"));
  assert.equal(query.toString(), "lang=ko&service=api");
  assert.equal(monthHref("2027-01", query), "#/billing-runs/2027-01?lang=ko&service=api");
  assert.equal(monthHref("", query), "#/billing-runs?lang=ko&service=api");
  assert.equal(monthHref("2027-01", new URLSearchParams("row=a&view=trace"), { row: null, view: "inputs" }), "#/billing-runs/2027-01?view=inputs");
  assert.equal(monthHref("2027-01", new URLSearchParams(), { row: "sample-contract-01" }), "#/billing-runs/2027-01?row=sample-contract-01");
});

test("the stepper follows the run status and closed is the last step; no bill run has no step", () => {
  assert.deepEqual(["open", "calculated", "in_review", "approved", "closed", "no_bill_run"].map((s) => stepOf(s as never)), [0, 1, 2, 3, 4, -1]);
  assert.equal(readyCount(runOf(run())), 1);
  assert.equal(readyCount(runOf(closedRun())), 3);
});

test("each blocker names its next action; the approved row records its approval in closing with the approved request", () => {
  const [retail, north, south] = parsedRows();
  assert.deepEqual(blockerAction(north, "closing_approval_not_recorded"), { kind: "record_approval", approval: "focus-2027-01-charge" });
  assert.deepEqual(nextAction(north, false), { kind: "record_approval", approval: "focus-2027-01-charge" });
  assert.deepEqual(nextAction(retail, false), { kind: "decide_approval" });
  assert.deepEqual(nextAction(south, false), { kind: "release_hold" });
  assert.deepEqual(blockerAction(retail, "approval_stale"), { kind: "request_again" });
  assert.deepEqual(blockerAction(retail, "approval_rejected"), { kind: "review_rejection" });
  assert.deepEqual(blockerAction(retail, "changed_after_calculation"), { kind: "recalculate" });
  assert.deepEqual(blockerAction(retail, "changed_after_close"), { kind: "correct_after_close" });
  assert.deepEqual(blockerAction(retail, "something_new"), { kind: "none" });
  assert.deepEqual(blockerAction({ ...north, candidates: [] }, "closing_approval_not_recorded"), { kind: "none" });
  const stale: Row = { ...retail, status: "calculated", blockers: ["approval_stale"], candidates: retail.candidates.map((x) => ({ ...x, approvalState: "none" as const })) };
  assert.deepEqual(nextAction(stale, false), { kind: "request_again" });
  assert.deepEqual(nextAction({ ...stale, blockers: [] }, false), { kind: "request_approval" });
  assert.deepEqual(nextAction({ ...stale, status: "not_calculated", candidates: [], blockers: [] }, false), { kind: "calculate" });
  assert.deepEqual(nextAction({ ...stale, status: "not_calculated", candidates: [], blockers: ["changed_after_calculation"] }, false), { kind: "recalculate" });
  assert.deepEqual(nextAction({ ...north, blockers: ["changed_after_close"] }, true), { kind: "correct_after_close" });
  assert.deepEqual(nextAction(north, true), { kind: "none" });
  assert.deepEqual(nextAction({ ...north, blockers: [] }, false), { kind: "none" });
});

test("close controls: refusal before a proposal, four eyes while pending, nothing after close", () => {
  const blocked = closeControls(runOf(run()), "sample-admin");
  assert.equal(blocked.phase, "none");
  assert.deepEqual(blocked.propose, { allowed: false, reason: "customer_held" });
  assert.deepEqual(closeControls(runOf(run({ close_ready: true, close_refusal: undefined })), "sample-admin").propose, { allowed: true });
  const close = { state: "pending", proposer: "sample-admin", proposed_at: "2027-02-02T09:00:00Z", digest: "a".repeat(64), customers: 3 };
  const pending = runOf(run({ close, close_ready: true, close_refusal: undefined }));
  const own = closeControls(pending, "sample-admin");
  assert.equal(own.ownProposal, true);
  assert.deepEqual(own.approve, { allowed: false, reason: "self_approval_denied" });
  assert.deepEqual(own.withdraw, { allowed: true });
  assert.deepEqual(own.propose, { allowed: false, reason: "close_pending" });
  const other = closeControls(pending, "sample-admin-2");
  assert.deepEqual(other.approve, { allowed: true });
  assert.deepEqual(other.withdraw, { allowed: false, reason: "not_requester" });
  assert.deepEqual(closeControls(pending, "").approve, { allowed: true }, "an unknown viewer is not treated as the proposer; the server still refuses self-approval");
  const shut = closeControls(runOf(closedRun()), "sample-admin-2");
  assert.equal(shut.phase, "closed");
  for (const g of [shut.propose, shut.approve, shut.withdraw]) assert.deepEqual(g, { allowed: false, reason: "run_closed" });
});

test("money displays at currency precision with half-even rounding on exact decimal text, never through floating point", () => {
  assert.equal(roundHalfEven("8904.2", 2), "8904.20");
  assert.equal(roundHalfEven("0.125", 2), "0.12");
  assert.equal(roundHalfEven("0.135", 2), "0.14");
  assert.equal(roundHalfEven("0.200000000000000001", 2), "0.20");
  assert.equal(roundHalfEven("55491.89447", 2), "55491.89");
  assert.equal(roundHalfEven("-0.004", 2), "0.00");
  assert.equal(roundHalfEven("-2.675", 2), "-2.68");
  assert.equal(roundHalfEven("9999999999999999999.995", 2), "10000000000000000000.00");
  assert.equal(roundHalfEven("1234.5", 0), "1234");
  assert.equal(roundHalfEven("1235.5", 0), "1236");
  assert.equal(grouped("60779.16"), "60,779.16");
  assert.equal(grouped("-1234567.000001"), "-1,234,567.000001");
  assert.equal(currencyDigits("USD"), 2);
  assert.equal(currencyDigits("JPY"), 0);
  assert.equal(moneyText("55491.89447", "USD", false), "55,491.89 USD");
  assert.equal(moneyText("55491.89447", "USD", true), "55,491.89447 USD");
  assert.equal(padMinor("8904.2", "USD"), "8904.20");
  assert.equal(padMinor("-3", "USD"), "-3.00");
  assert.equal(padMinor("55491.89447", "USD"), "55491.89447");
  assert.equal(padMinor("1500", "JPY"), "1500");
  assert.equal(padMinor("n/a", "USD"), "n/a");
  assert.equal(moneyText("1200", "JPY", false), "1,200 JPY");
  assert.equal(moneyIsRounded("8904.20", "USD"), false);
  assert.equal(moneyIsRounded("0.200000000000000001", "USD"), true);
  assert.equal(percentText("8.7"), "8.70%");
  assert.equal(percentText("-12.05"), "-12.05%");
});

test("the read parser keeps exact amounts and refuses envelopes that would misstate the run", () => {
  const parsed = runDetailOf(detail(), "2027-01");
  assert.equal(parsed.run.closeRefusal, "customer_held");
  assert.equal(parsed.rows[1].candidates[0].cost, "0.200000000000000001");
  assert.equal(parsed.rows[2].held?.reason, "dispute");
  const bad: [string, Record<string, unknown>][] = [
    ["schema", { ...detail(), schema: 2 }],
    ["basis", { ...detail(), amount_basis: "list_price" }],
    ["counts", detail({ customers: 4 })],
    ["ready with refusal", detail({ close_ready: true })],
    ["not ready without refusal", detail({ close_refusal: undefined })],
    ["closed without close", detail({ status: "closed" })],
    ["status", detail({ status: "finished" })],
    ["amount", detail({ charge: [{ currency: "USD", amount: "1e3" }] })],
    ["currency", detail({ charge: [{ currency: "usd", amount: "1" }] })],
    ["absent with cost", detail({ margin: [{ currency: "USD", cost_basis: "billed", charge: "1", cost: "1", absent_reason: "different_currencies_no_recorded_conversion" }] })],
    ["present without margin", detail({ margin: [{ currency: "USD", cost_basis: "billed", charge: "1" }] })],
    ["pending close with approver", detail({ close: { state: "pending", proposer: "a", proposed_at: "2027-02-02T09:00:00Z", approver: "b", digest: "a".repeat(64), customers: 1 } })],
    ["duplicate rows", detail({}, [rows()[0], rows()[0]])],
    ["row status", detail({}, [{ ...rows()[0], status: "done" }])],
  ];
  for (const [name, body] of bad) assert.throws(() => runDetailOf(body, "2027-01"), Malformed, name);
  assert.throws(() => runDetailOf(detail(), "2027-02"), Malformed, "period mismatch");
  const absent = runOf(run({ margin: [{ currency: "USD", cost_basis: "billed", charge: "5", absent_reason: "different_currencies_no_recorded_conversion" }] }));
  assert.equal(absent.margin[0].absent, "different_currencies_no_recorded_conversion");
  assert.throws(() => runPageOf(envelope({ runs: [run(), run()] })), Malformed, "duplicate periods");
});

test("reads ask for the served paths with the server cursor and merge pages without duplicates", async () => {
  const seen: string[] = [];
  const reader = fakeReader({ "/bill-runs": envelope({ runs: [closedRun()], next: "2026-12" }), "/bill-runs?after=2026-12": envelope({ runs: [] }), "/bill-runs/2027-01?after=demo-contract-retail": detail({}, rows().slice(1)) }, seen);
  const first = await loadRuns(reader);
  assert.equal(first.next, "2026-12");
  assert.equal((await loadRuns(reader, first.next)).runs.length, 0);
  const page = await loadRun(reader, "2027-01", "demo-contract-retail");
  assert.deepEqual(seen, ["/bill-runs", "/bill-runs?after=2026-12", "/bill-runs/2027-01?after=demo-contract-retail"]);
  const merged = mergeRows(parsedRows().slice(0, 2), page.rows);
  assert.deepEqual(merged.map((r) => r.contract), ["demo-contract-retail", "sample-contract-01", "sample-contract-03"]);
});

test("read failures are classified so that a missing month, a refusal and an outage read differently", () => {
  assert.deepEqual(problemOf(new AdminError("unauthenticated")), { kind: "signed-out" });
  assert.equal(problemOf(new AdminError("denied", [], 0, "", "permission_denied")).kind, "denied");
  assert.deepEqual(problemOf(new AdminError("unavailable", [], 0, "", "unsupported_command")), { kind: "missing" });
  assert.deepEqual(problemOf(new AdminError("busy", [], 0, "", "dependency_unavailable", "req-1")), { kind: "failed", code: "dependency_unavailable req-1" });
  assert.deepEqual(problemOf(new Malformed("run.counts")), { kind: "failed", code: "invalid_response:run.counts" });
  assert.equal(refusalCode(new AdminError("refused", ["customer_held"], 0, "", "prerequisite_failed")), "customer_held");
  assert.equal(refusalCode(new AdminError("self", [], 0, "", "self_approval_denied")), "self_approval_denied");
  assert.equal(refusalCode(new Error("x")), "");
});

test("only rows with nothing left to do are ready to close; every other row names what blocks it", () => {
  const [retail, north, south] = parsedRows();
  assert.deepEqual(standingOf(retail), { kind: "waiting" });
  assert.deepEqual(standingOf(north), { kind: "blocker", code: "closing_approval_not_recorded", more: 0 });
  assert.deepEqual(standingOf(south), { kind: "held" });
  assert.deepEqual(standingOf({ ...retail, status: "calculated" }), { kind: "request" });
  assert.deepEqual(standingOf({ ...retail, status: "not_calculated" }), { kind: "not_calculated" });
  assert.deepEqual(standingOf({ ...north, blockers: ["a", "b"] }), { kind: "blocker", code: "a", more: 1 });
  assert.equal(rowReady(north), false, "approved but not recorded in closing is not ready");
  assert.equal(rowReady({ ...north, blockers: [] }), true);
  assert.equal(rowReady({ ...south, status: "waived", held: null }), true);
  assert.equal(rowReady({ ...north, status: "invoiced", blockers: [] }), true);
  assert.equal(rowReady(retail), false);
});
