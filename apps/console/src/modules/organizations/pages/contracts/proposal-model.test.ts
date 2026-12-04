import { test } from "node:test";
import assert from "node:assert/strict";
import { contractDetailOf, policyPageOf } from "../../../../service/contracts";
import { tables } from "./live-copy";
import { knownBlockers } from "./live-model";
import { kp, proposalTables } from "./proposal-copy";
import {
  actionView, changeBody, changeProblems, decisionCommand, decisionsFor, eligibilityDiff, nextPeriodStart, pendingProposals, periodStart, policyBody, policyDefaults, policyMerge,
  outOfDate, policyProblems, proposeBlocker, proposeOffer, restartsPaging, rightsHeld, shortDigest, unreadableProposals, viewOnly, waitingOnViewer, withCycle,
} from "./proposal-model";

const operate = { operate_contract_lifecycle: true };
const base = { contract: { id: "c1", voided: false, settlement: "pending_final" }, revision: "r1", today: "2026-12-04", viewer_rights: operate };

test("pending proposals keep only readable proposed ones in kind order", () => {
  const d = contractDetailOf({
    ...base,
    proposals: [
      { kind: "policy", state: "proposed", digest: "p", policy: { contract_sequence: 1, policy: { from: "2027-01-01" } } },
      { kind: "settle", state: "proposed", digest: "s", settle: { contract_sequence: 1, as_of: "2026-12-04" }, viewer_may_approve: true },
      { kind: "change", state: "proposed", digest: "" },
      { kind: "start", state: "proposed", digest: "x" },
      { kind: "terms", state: "withdrawn", digest: "t" },
      { kind: "other", state: "proposed", digest: "o" },
    ],
  });
  assert.deepEqual(pendingProposals(d).map((p) => p.kind), ["settle", "policy"]);
  assert.equal(unreadableProposals(d), 3, "a proposal without digest, content or a known kind is counted, never shown or decided");
  assert.deepEqual(waitingOnViewer(d).map((p) => p.kind), ["settle"]);
  assert.deepEqual(pendingProposals(null), []);
});

test("decisions follow the server's per-reader flags and name the kind's command", () => {
  const [p] = contractDetailOf({ proposals: [{ kind: "terms", state: "proposed", digest: "d", viewer_may_approve: true, viewer_may_withdraw: true }] }).proposals;
  assert.deepEqual(decisionsFor(p), ["approve", "withdraw"]);
  assert.equal(decisionCommand("terms", "approve"), "contract.terms_approve");
  assert.equal(decisionCommand("policy", "withdraw"), "contract.policy_withdraw");
  const [none] = contractDetailOf({ proposals: [{ kind: "terms", state: "proposed", digest: "d" }] }).proposals;
  assert.deepEqual(decisionsFor(none), []);
});

test("the eligibility difference splits gained and lost and counts the rest", () => {
  const [p] = contractDetailOf({ proposals: [{ kind: "change", state: "proposed", digest: "d", change: { from: "2026-12-07" },
    terms: { components: [{ id: "a", change: "gained" }, { id: "b", change: "lost" }, { id: "c", change: "same" }, { id: "d", change: "" }] } }] }).proposals;
  const diff = eligibilityDiff(p);
  assert.deepEqual([diff.gained.map((r) => r.id), diff.lost.map((r) => r.id), diff.unchanged], [["a"], ["b"], 2]);
});

test("action hints are shown only to a reader who holds the right", () => {
  const actions = { "contract.end": { allowed: true, blocked: "", earliest: "2026-12-04", hint: "end_or_extend_needed" }, "contract.settle": { allowed: false, blocked: "grace_period", grace_until: "2027-01-30" } };
  const holder = contractDetailOf({ ...base, actions });
  assert.deepEqual(actionView(holder, "contract.end"), { usable: true, blocker: "", hint: "end_or_extend_needed", grace: "" });
  assert.deepEqual(actionView(holder, "contract.settle"), { usable: false, blocker: "grace_period", hint: "", grace: "2027-01-30" });
  const reader = contractDetailOf({ ...base, actions, viewer_rights: { approve_contract_changes: true } });
  assert.deepEqual(actionView(reader, "contract.end"), { usable: false, blocker: "no_right", hint: "", grace: "" });
  assert.deepEqual(actionView(reader, "contract.settle"), { usable: false, blocker: "no_right", hint: "", grace: "" });
});

test("a proposal can be started only by a right holder on a live, unsettled contract with none of that kind pending", () => {
  assert.equal(proposeBlocker(contractDetailOf(base), "change"), "");
  assert.equal(proposeBlocker(null, "change"), "no_right");
  assert.equal(proposeBlocker(contractDetailOf({ ...base, viewer_rights: {} }), "policy"), "no_right");
  assert.equal(proposeBlocker(contractDetailOf({ ...base, contract: { ...base.contract, voided: true } }), "change"), "voided");
  assert.equal(proposeBlocker(contractDetailOf({ ...base, contract: { id: "c1" } }), "change"), "unknown", "an unknown voided flag never reads as live");
  assert.equal(proposeBlocker(contractDetailOf({ ...base, contract: { ...base.contract, settlement: "settled" } }), "policy"), "settled");
  const pending = contractDetailOf({ ...base, proposals: [{ kind: "policy", state: "proposed", digest: "d", policy: { policy: {} } }] });
  assert.deepEqual([proposeBlocker(pending, "policy"), proposeBlocker(pending, "change")], ["proposal_pending", ""]);
});

test("change values are checked like the server before sending", () => {
  const ok = { from: "2026-12-04", revision: "2", term_end: "", rationale: "r" };
  assert.deepEqual(changeProblems(ok, "2026-12-04", [1, 2]), {});
  assert.deepEqual(changeProblems({ ...ok, from: "2026-12-03" }, "2026-12-04", [2]), { from: "past" });
  assert.deepEqual(changeProblems({ ...ok, from: "2036-12-31" }, "2026-12-04", [2]), { from: "horizon" });
  assert.deepEqual(changeProblems({ ...ok, from: "12/04" }, "2026-12-04", [2]), { from: "format" });
  assert.deepEqual(changeProblems({ ...ok, revision: "9" }, "2026-12-04", [2]), { revision: "unknown" });
  assert.deepEqual(changeProblems({ ...ok, revision: "" }, "2026-12-04", [2]), { revision: "nothing" });
  assert.deepEqual(changeProblems({ ...ok, revision: "", term_end: "2026-12-04" }, "2026-12-04", [2]), { term_end: "order" });
  assert.deepEqual(changeProblems({ ...ok, revision: "", term_end: "2027-06-01" }, "2026-12-04", [2]), {});
  assert.deepEqual(changeBody("c1", { ...ok, term_end: "2027-06-01" }), { contract: "c1", from: "2026-12-04", revision: "2", term_end: "2027-06-01" });
  assert.deepEqual(changeBody("c1", { ...ok, revision: "", term_end: "2027-06-01" }), { contract: "c1", from: "2026-12-04", term_end: "2027-06-01" }, "an empty choice is not sent");
});

test("policy values are checked like the server before sending", () => {
  const ok = { from: "2027-01-01", suspended: "bill_suspended", remainder: "no_refund", grace_days: "60", billing_cycle: "quarterly", rationale: "r" };
  assert.deepEqual(policyProblems(ok, "2026-12-04"), {});
  assert.deepEqual(policyProblems({ ...ok, from: "2027-02-01" }, "2026-12-04"), { from: "quarter" });
  assert.deepEqual(policyProblems({ ...ok, from: "2027-02-01", billing_cycle: "monthly" }, "2026-12-04"), {});
  assert.deepEqual(policyProblems({ ...ok, from: "2027-02-02", billing_cycle: "monthly" }, "2026-12-04"), { from: "month" });
  assert.deepEqual(policyProblems({ ...ok, from: "2026-12-04", billing_cycle: "monthly" }, "2026-12-04"), { from: "past" }, "a policy starts strictly after today");
  assert.deepEqual(policyProblems({ ...ok, billing_cycle: "" }, "2026-12-04"), { billing_cycle: "choose" });
  for (const g of ["", "-1", "367", "1.5", "007", "1e2"]) assert.deepEqual(policyProblems({ ...ok, grace_days: g }, "2026-12-04"), { grace_days: "range" }, g);
  for (const g of ["0", "366"]) assert.deepEqual(policyProblems({ ...ok, grace_days: g }, "2026-12-04"), {}, g);
  assert.deepEqual(policyProblems({ ...ok, suspended: "x", remainder: "" }, "2026-12-04"), { suspended: "choose", remainder: "choose" });
  assert.deepEqual(policyBody("c1", ok), { contract: "c1", from: "2027-01-01", day_basis: "actual_days", suspended: "bill_suspended", remainder: "no_refund", grace_days: "60", billing_cycle: "quarterly" });
});

test("period starts and defaults follow the cycle", () => {
  assert.deepEqual(["2027-01-01", "2027-04-01", "2027-02-01", "2027-01-02"].map((d) => periodStart(d, "quarterly")), [true, true, false, false]);
  assert.equal(nextPeriodStart("2026-12-04", "monthly"), "2027-01-01");
  assert.equal(nextPeriodStart("2026-11-01", "quarterly"), "2027-01-01");
  assert.equal(nextPeriodStart("2026-12-04", "quarterly"), "2027-01-01");
  assert.equal(nextPeriodStart("bad", "monthly"), "");
  const page = policyPageOf({ in_force: { from: "", billing_cycle: "quarterly", suspended: "skip_suspended", remainder: "credit_on_approval", grace_days: 30, in_force: true } });
  assert.deepEqual(policyDefaults(page.in_force, "2027-02-10"), { from: "2027-04-01", suspended: "skip_suspended", remainder: "credit_on_approval", grace_days: "30", billing_cycle: "quarterly", rationale: "" });
  assert.deepEqual(policyDefaults(null, "2026-12-04"), { from: "2027-01-01", suspended: "bill_suspended", remainder: "no_refund", grace_days: "60", billing_cycle: "monthly", rationale: "" });
});

test("policy pages merge without duplicates and restart only on a cursor conflict", () => {
  const first = policyMerge(null, policyPageOf({ revision: "r1", next: "m.1", versions: [{ from: "" }, { from: "2027-01-01" }] }));
  const more = policyMerge(first, policyPageOf({ revision: "r1", next: "", versions: [{ from: "2027-01-01" }, { from: "2027-04-01" }] }));
  assert.deepEqual([more.versions.map((v) => v.from), more.next], [["", "2027-01-01", "2027-04-01"], ""]);
  assert.equal(restartsPaging("revision_conflict", ["after"]), true);
  assert.equal(restartsPaging("revision_conflict", ["expected_revision"]), false);
  assert.equal(restartsPaging("invalid_request", ["after"]), false);
});

test("every step 9 blocker, policy value and proposal command has a sentence", () => {
  for (const b of ["lapsed", "voided", "not_voidable", "use_void"]) {
    assert.ok(knownBlockers.includes(b), b);
    assert.ok(tables.blockerWords[b], b);
  }
  for (const v of ["monthly", "quarterly", "bill_suspended", "skip_suspended", "credit_on_approval", "no_refund"]) assert.ok(proposalTables.policyWords[v], v);
  for (const kind of ["settle", "change", "policy", "terms", "start"] as const) {
    for (const d of ["approve", "withdraw"] as const) assert.ok(proposalTables.decisionWords[decisionCommand(kind, d)], kind + d);
    assert.ok(proposalTables.kindWords[kind], kind);
  }
  for (const w of Object.values(proposalTables).flatMap((t) => Object.values(t))) assert.ok(w.every((s) => s.trim().length > 0));
});

test("a stale decision is explained to the approver and to the proposer differently", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    assert.notEqual(kp.stale(l, "approve"), kp.stale(l, "withdraw"), l);
  }
  assert.match(kp.stale("en", "approve"), /can no longer be approved\. The proposer must withdraw it/);
  assert.match(kp.stale("en", "withdraw"), /^The contract changed after the proposal\. Withdraw it/);
  assert.equal(kp.stale("en", "approve", true), kp.stale("en", "withdraw"), "the proposer is addressed directly");
  assert.match(kp.outOfDate("en", true), /Withdraw it and propose again\.$/);
  assert.match(kp.outOfDate("en", false), /The proposer must withdraw it/);
  assert.ok(kp.outOfDate("ko", false).startsWith("최신 아님"));
});

test("the reader's rights are listed and a reader with none is told once that the contract is view only", () => {
  const some = contractDetailOf({ ...base, viewer_rights: { approve_contract_changes: true } });
  assert.deepEqual(rightsHeld(some), [
    { right: "operate_contract_lifecycle", held: false }, { right: "record_contract_evidence", held: false }, { right: "approve_contract_changes", held: true },
  ]);
  assert.equal(viewOnly(some), false);
  assert.equal(kp.rightsLine("en", rightsHeld(some)),
    "Your rights on this contract: Operate the contract lifecycle — not held · Record contract evidence — not held · Approve contract changes — held");
  const none = contractDetailOf({ ...base, viewer_rights: {} });
  assert.equal(viewOnly(none), true);
  assert.equal(viewOnly(null), true);
  assert.equal(kp.viewOnly("en"), "You can view this contract but not change it.");
  assert.equal(proposeOffer(none, "change"), "hidden", "a reader without rights gets no propose button at all");
  assert.equal(proposeOffer(none, "policy"), "hidden");
  assert.equal(proposeOffer(some, "change"), "blocked", "a reader with another right sees why proposing is unavailable");
  assert.equal(proposeOffer(contractDetailOf(base), "change"), "offered");
});

test("a proposal pinned to an earlier write is out of date; one without a pin or a known sequence is not judged", () => {
  const d = (sequence: unknown, pinned: number) => contractDetailOf({ ...base, contract: { ...base.contract, sequence },
    proposals: [{ kind: "change", state: "proposed", digest: "d", change: { contract_sequence: pinned, from: "2026-12-07" } },
      { kind: "terms", state: "proposed", digest: "t" }] });
  const behind = d(5, 4);
  assert.deepEqual(behind.proposals.map((p) => outOfDate(p, behind)), [true, false]);
  const current = d(4, 4);
  assert.equal(outOfDate(current.proposals[0], current), false);
  const unknown = d("x", 4);
  assert.equal(outOfDate(unknown.proposals[0], unknown), false, "an unreadable contract sequence does not claim the proposal is out of date");
});

test("the unchanged count is omitted at zero and the fingerprint is shortened", () => {
  assert.equal(kp.unchanged("en", 0), "");
  assert.equal(kp.unchanged("ko", 0), "");
  assert.equal(kp.unchanged("en", 2), "2 component(s) unchanged.");
  assert.equal(shortDigest("0123456789abcdef"), "0123456789ab…");
  assert.equal(shortDigest("0123456789ab"), "0123456789ab");
});

test("changing the cycle moves an untouched policy day to the next period start of that cycle", () => {
  const v = { from: "2027-01-01", suspended: "bill_suspended", remainder: "no_refund", grace_days: "60", billing_cycle: "monthly", rationale: "" };
  assert.deepEqual(withCycle({ ...v, from: "2027-01-01" }, "quarterly", "2027-02-10", false), { ...v, billing_cycle: "quarterly", from: "2027-04-01" });
  assert.deepEqual(withCycle({ ...v, from: "2027-03-01" }, "quarterly", "2027-02-10", true), { ...v, billing_cycle: "quarterly", from: "2027-03-01" }, "a day the reader chose is kept and checked instead");
  assert.equal(withCycle(v, "monthly", "2027-02-10", false).from, "2027-03-01");
});
