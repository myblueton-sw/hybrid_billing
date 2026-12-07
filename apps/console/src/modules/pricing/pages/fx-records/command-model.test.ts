import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError, type FxCommandId } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { calendarGates, groupOf, needsProblem, quantaProblem, refusalOf, revisionGates, rightOf, ruleProblem, snapshotGates, versionGates, type Group, type Refusal } from "./command-model";
import { c } from "./command-copy";
import { calendarOf, revisionOf, snapshotOf, versionOf } from "./api";
import { rawSnapshot } from "./fixtures";

const server: Record<string, string> = {
  observation_record: "maintain_fx_rates", observation_approve: "approve_fx_rates", observation_void: "maintain_fx_rates", void_approve: "approve_fx_rates", calendar_record: "maintain_fx_rates",
  calendar_approve: "approve_fx_rates", policy_record: "author_fx_policies", policy_withdraw: "author_fx_policies", quanta_set: "administer_installation", offset_set: "administer_installation",
  feed_configure: "maintain_fx_rates", feed_run: "maintain_fx_rates", policy_request_approval: "author_fx_policies", policy_approve: "approve_fx_changes", policy_reject: "approve_fx_changes",
  policy_activate: "activate_fx", snapshot_prepare: "author_fx_policies", snapshot_check: "author_fx_policies", snapshot_request_approval: "author_fx_policies", snapshot_approve: "approve_fx_changes",
  snapshot_reject: "approve_fx_changes", snapshot_release: "activate_fx", snapshot_withdraw: "activate_fx", posting_record: "activate_fx",
};
const codes: [string, Refusal][] = [
  ["self_approval_denied", "self"], ["evidence_stale", "stale"], ["revision_conflict", "conflict"], ["prerequisite_failed", "prerequisite"], ["invalid_stage", "stage"], ["invalid_request", "invalid"],
  ["permission_denied", "denied"], ["unsupported_capability", "capability"], ["limit_exceeded", "limit"], ["not_found", "missing"], ["dependency_unavailable", "busy"], ["rate_limited", "limited"],
];
const locales: Locale[] = ["en", "ko", "ar"];
const request = (state: string, requester: string, current = true) => ({ request: "q", state, current, requester, requested_at: "2026-12-01T00:00:00Z", decisions: [] });
const groups: Group[] = ["rate", "calendar", "policy", "snapshot", "feed", "settings"];

test("each FX command names the same right as the server and has a label in every language", () => {
  for (const [name, right] of Object.entries(server)) {
    const cmd = `fx.${name}` as FxCommandId;
    assert.equal(rightOf(cmd), right, name);
    for (const l of locales) assert.notEqual(c.action(l, cmd), cmd, `${name} ${l}`);
  }
});

test("every refusal code maps to a next action for every command group and language", () => {
  for (const [code, kind] of codes) {
    assert.equal(refusalOf(new AdminError("unavailable", [], 0, "", code)), kind, code);
    for (const g of groups) for (const l of locales) assert.ok(c.refusal(l, kind, g, "Right").length > 20, `${code} ${g} ${l}`);
  }
  assert.equal(refusalOf(new AdminError("self")), "self");
  assert.equal(refusalOf(new Error("x")), "unknown");
  assert.equal(c.refusal("en", "unknown", "policy", ""), "");
  assert.ok(c.refusal("en", "capability", "snapshot", "").includes("owner"));
  assert.ok(c.refusal("ko", "denied", "policy", "환율 정책 작성").includes("환율 정책 작성"));
});

test("the author and requester of a policy version see approval blocked and the second person does not", () => {
  const v = versionOf({ version: 2, state: "awaiting_approval", author: "alice", digest: "d", request: { request: "q", requester: "alice" }, approval_request: request("pending", "alice") });
  const mine = versionGates(v, "alice");
  assert.deepEqual(mine.map((g) => [g.command, g.blocked]), [["fx.policy_approve", "self"], ["fx.policy_reject", "self"], ["fx.policy_activate", "self"], ["fx.policy_withdraw", ""]]);
  assert.deepEqual(versionGates(v, "bob").map((g) => [g.command, g.blocked]), [["fx.policy_approve", ""], ["fx.policy_reject", ""], ["fx.policy_activate", "unapproved"], ["fx.policy_withdraw", ""]]);
  const draft = versionOf({ version: 1, state: "awaiting_approval", author: "alice" });
  assert.deepEqual(versionGates(draft, "alice").map((g) => g.command), ["fx.policy_request_approval", "fx.policy_withdraw"]);
  assert.deepEqual(versionGates(versionOf({ version: 1, state: "approval_recorded", withdrawal: { withdrawer: "a", reason: "mistake", at: "" } }), "bob"), []);
});

test("a snapshot is released only by someone other than its preparer and requester", () => {
  const s = snapshotOf({ ...rawSnapshot(), state: "prepared", preparer: "alice", request: { request: "q", requester: "carol" }, approval_request: request("approved", "carol") });
  assert.deepEqual(snapshotGates(s, "carol").map((g) => [g.command, g.blocked]), [["fx.snapshot_check", ""], ["fx.snapshot_release", "self"], ["fx.snapshot_withdraw", ""]]);
  assert.deepEqual(snapshotGates(s, "alice").map((g) => [g.command, g.blocked]), [["fx.snapshot_check", ""], ["fx.snapshot_release", "self"], ["fx.snapshot_withdraw", ""]]);
  assert.ok(snapshotGates(s, "bob").every((g) => g.blocked === ""));
  assert.deepEqual(snapshotGates(snapshotOf({ ...rawSnapshot(), state: "prepared" }), "alice").map((g) => g.command), ["fx.snapshot_check", "fx.snapshot_request_approval", "fx.snapshot_withdraw"]);
  assert.deepEqual(snapshotGates(snapshotOf({ ...rawSnapshot(), state: "withdrawn" }), "bob"), []);
});

test("rate and calendar approvals are blocked for their recorder", () => {
  const r = revisionOf({ revision: 1, state: "awaiting_approval", recorder: "alice" });
  assert.equal(revisionGates(r, "alice").find((g) => g.command === "fx.observation_approve")?.blocked, "self");
  assert.equal(revisionGates(r, "bob").find((g) => g.command === "fx.observation_approve")?.blocked, "");
  const v = revisionOf({ revision: 1, state: "void_awaiting_approval", void: { voider: "bob" } });
  assert.equal(revisionGates(v, "bob").find((g) => g.command === "fx.void_approve")?.blocked, "self");
  assert.deepEqual(revisionGates(undefined, "a").map((g) => g.command), ["fx.observation_record"]);
  const cal = calendarOf({ id: "kr", revisions: [{ revision: 1, from: "2026-01-01", to: "2026-12-31", weekend: [0, 6], holidays: [], author: "alice", state: "awaiting_approval" }] });
  assert.equal(calendarGates(cal, "alice")[1].blocked, "self");
  assert.deepEqual(cal.revisions[0].weekend, [0, 6]);
  assert.equal(groupOf("fx.void_approve"), "rate");
});

test("field rules accept the server fixtures and refuse malformed input", () => {
  assert.equal(needsProblem("billing,USD,KRW,cust-1,con-1,2026-11-17"), false);
  assert.equal(needsProblem("billing,USD,KRW"), true);
  assert.equal(needsProblem("billing,USD,USD,c,k,2026-11-17"), true);
  assert.equal(quantaProblem("KRW:0.01,USD:0.01"), false);
  assert.equal(quantaProblem("KRW:0.5"), true);
  assert.equal(quantaProblem("KRW:1,KRW:1"), true);
  assert.equal(ruleProblem("weekend", "0,6"), "");
  assert.equal(ruleProblem("weekend", "0,+6"), "weekend");
  assert.equal(ruleProblem("holidays", "2026-11-09,2026-12-25"), "");
  assert.equal(ruleProblem("pairs", "USD/KRW,JPY/KRW"), "");
  assert.equal(ruleProblem("pairs", "USD-KRW"), "pairs");
  assert.equal(ruleProblem("offset", "841"), "offset");
  assert.equal(ruleProblem("offset", "-300"), "");
  assert.equal(ruleProblem("positive", "1350.25"), "");
  assert.equal(ruleProblem("positive", "0"), "positive");
  assert.equal(ruleProblem("positive", "1e3"), "positive");
  assert.equal(ruleProblem("share", "0.01", "", true), "accounting");
  assert.equal(ruleProblem("currency", "KRW", "KRW"), "same");
  assert.equal(ruleProblem("scale", "9"), "scale");
  assert.equal(ruleProblem("date", "2026-13-01"), "date");
});

test("a request that is rejected, withdrawn, lost or no longer current is asked for again, and only an approved current one opens Activate and Release", () => {
  const v = (a: unknown) => versionOf({ version: 1, state: "awaiting_approval", author: "alice", digest: "d", request: { request: "q", requester: "bob" }, approval_request: a });
  for (const a of [request("rejected", "bob"), request("withdrawn", "bob"), request("superseded", "bob"), request("not_found", "bob", false), request("unavailable", "bob", false)]) {
    assert.deepEqual(versionGates(v(a), "carol").map((g) => [g.command, g.blocked]), [["fx.policy_request_approval", ""], ["fx.policy_withdraw", ""]], `${a.state} ${a.current}`);
  }
  for (const a of [request("approved", "bob", false), request("pending", "bob", false)]) {
    assert.deepEqual(versionGates(v(a), "bob").map((g) => [g.command, g.blocked]), [["fx.policy_request_approval", ""], ["fx.policy_withdraw", ""]], `${a.state} requester`);
    assert.deepEqual(versionGates(v(a), "carol").map((g) => [g.command, g.blocked]), [["fx.policy_request_approval", "requested"], ["fx.policy_withdraw", ""]], `${a.state} another person`);
  }
  assert.deepEqual(versionGates(v(request("approved", "bob")), "carol").map((g) => [g.command, g.blocked]), [["fx.policy_activate", ""], ["fx.policy_withdraw", ""]]);
  assert.deepEqual(versionGates(v(request("approved", "bob")), "bob").map((g) => [g.command, g.blocked]), [["fx.policy_activate", "self"], ["fx.policy_withdraw", ""]]);
  const s = (a: unknown) => snapshotOf({ ...rawSnapshot(), state: "prepared", preparer: "alice", approval_request: a });
  assert.deepEqual(snapshotGates(s(request("pending", "bob")), "carol").map((g) => [g.command, g.blocked]), [["fx.snapshot_check", ""], ["fx.snapshot_approve", ""], ["fx.snapshot_reject", ""], ["fx.snapshot_release", "unapproved"], ["fx.snapshot_withdraw", ""]]);
  assert.deepEqual(snapshotGates(snapshotOf({ ...rawSnapshot(), state: "released", approval_request: request("approved", "bob") }), "carol").map((g) => g.command), ["fx.snapshot_check", "fx.snapshot_withdraw"]);
  for (const l of locales) assert.ok(c.unapproved(l, "policy").length > 10 && c.unapproved(l, "snapshot") !== c.unapproved(l, "policy") && c.requestedByOther(l).length > 10, l);
});

test("the approval request is read exactly, and its absence is null", () => {
  const read = versionOf({ approval_request: { request: "q", state: "approved", current: true, requester: "bob", requested_at: "t", decisions: [{ actor: "c", verdict: "approve", reason: "", at: "u" }] } }).approvalRequest;
  assert.deepEqual(read, { request: "q", state: "approved", current: true, requester: "bob", requestedAt: "t", decisions: [{ actor: "c", verdict: "approve", reason: "", at: "u" }] });
  assert.equal(versionOf({ approval_request: null }).approvalRequest, null);
  assert.equal(versionOf({ approval_request: { current: "true" } }).approvalRequest?.current, false);
});
