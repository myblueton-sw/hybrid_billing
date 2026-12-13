import test, { mock } from "node:test";
import assert from "node:assert/strict";
import type { ApprovalRecord } from "./contract";
import { DecisionError, type Preparation, type Receipt, type Submission } from "./decision-api";
import { runBulk, pacer, tally, type BulkClient, type BulkUpdate } from "./bulk";
import { charge } from "./inbox-fixture";

const prep = (r: ApprovalRecord, approve: Preparation["approve"] = "eligible", revision = "r7"): Preparation => Object.freeze({
  family: "financial_charge", request: r.id, digest: "d-" + r.id, recorded_state: "pending", author: "author", requester: "requester",
  amount: r.amounts[0].candidate!, currency: r.amounts[0].currency, amount_basis: "rated_candidate_total", policy_revision: "3",
  checked_at: "2027-02-01T00:00:00Z", revision, approve, reject: "eligible",
});

type Call = { at: number; kind: "prepare" | "submit"; id: string; revision?: string };

function fakeClient(calls: Call[], now: () => number, behave: (kind: "prepare" | "submit", id: string) => Preparation["approve"] | Error | void = () => {}): BulkClient {
  let counter = 7;
  return {
    async prepare(r) {
      calls.push({ at: now(), kind: "prepare", id: r.id });
      const b = behave("prepare", r.id);
      if (b instanceof Error) throw b;
      return prep(r, b ?? "eligible", "r" + counter);
    },
    async submit(s: Submission) {
      calls.push({ at: now(), kind: "submit", id: s.target, revision: s.revision });
      const b = behave("submit", s.target);
      if (b instanceof Error) throw b;
      counter++;
      return { request: "q", target: s.target, digest: s.digest, state: "approved", revision: "r" + counter, replay: false } satisfies Receipt;
    },
  };
}

const virtual = () => {
  let t = 0;
  return { now: () => t, sleep: async (ms: number) => { t += ms; } };
};

test("pacing keeps at least one second between every command call", async () => {
  const clock = virtual(), calls: Call[] = [];
  const rows = [charge("a"), charge("b"), charge("c")];
  const result = await runBulk(rows, "Checked", { client: fakeClient(calls, clock.now), stepUp: async () => true, ...clock });
  assert.deepEqual(result.rows.map((r) => r.phase), ["approved", "approved", "approved"]);
  assert.deepEqual(calls.map((c) => [c.kind, c.id]), [["prepare", "a"], ["submit", "a"], ["prepare", "b"], ["submit", "b"], ["prepare", "c"], ["submit", "c"]]);
  for (let i = 1; i < calls.length; i++) assert.ok(calls[i].at - calls[i - 1].at >= 1000, `gap ${i}`);
  assert.deepEqual(calls.filter((c) => c.kind === "submit").map((c) => c.revision), ["r7", "r8", "r9"]);
});

test("pacing holds under node fake timers", async () => {
  mock.timers.enable({ apis: ["setTimeout", "Date"], now: 0 });
  try {
    const calls: Call[] = [];
    const run = runBulk([charge("a"), charge("b")], "Checked", { client: fakeClient(calls, Date.now) });
    const flush = async () => { for (let i = 0; i < 20; i++) await Promise.resolve(); };
    await flush();
    assert.deepEqual(calls.map((c) => c.kind), ["prepare"]);
    mock.timers.tick(999);
    await flush();
    assert.equal(calls.length, 1);
    mock.timers.tick(1);
    await flush();
    assert.equal(calls.length, 2);
    mock.timers.tick(1000);
    await flush();
    mock.timers.tick(1000);
    await flush();
    const result = await run;
    assert.deepEqual(calls.map((c) => c.at), [0, 1000, 2000, 3000]);
    assert.equal(tally(result.rows).approved, 2);
  } finally {
    mock.timers.reset();
  }
});

test("the pacer waits only for the remainder of the gap", async () => {
  const clock = virtual(), waits: number[] = [];
  const pace = pacer(1000, clock.now, async (ms) => { waits.push(ms); await clock.sleep(ms); });
  await pace();
  await clock.sleep(400);
  await pace();
  await clock.sleep(1500);
  await pace();
  assert.deepEqual(waits, [600]);
});

test("step-up runs once before the first call, and a refusal sends nothing", async () => {
  const clock = virtual(), calls: Call[] = [];
  let asked = 0;
  const declined = await runBulk([charge("a"), charge("b")], "Checked", { client: fakeClient(calls, clock.now), stepUp: async () => { asked++; return false; }, ...clock });
  assert.equal(asked, 1);
  assert.equal(calls.length, 0);
  assert.deepEqual(declined.rows.map((r) => [r.phase, r.error]), [["not_sent", "reauthentication_declined"], ["not_sent", "reauthentication_declined"]]);
  const order: string[] = [];
  await runBulk([charge("a"), charge("b")], "Checked", {
    client: { prepare: async (r) => { order.push("prepare"); return prep(r); }, submit: async (s) => { order.push("submit"); return { request: "q", target: s.target, digest: s.digest, state: "approved", revision: "r9", replay: false }; } },
    stepUp: async () => { order.push("step-up"); return true; }, ...clock,
  });
  assert.deepEqual(order, ["step-up", "prepare", "submit", "prepare", "submit"]);
});

test("a later row that needs step-up again fails visibly and the rest continue", async () => {
  const clock = virtual(), calls: Call[] = [];
  const client = fakeClient(calls, clock.now, (kind, id) => (kind === "prepare" && id === "b" ? "reauthentication_required" : undefined));
  const updates: BulkUpdate[] = [];
  const result = await runBulk([charge("a"), charge("b"), charge("c")], "Checked", { client, stepUp: async () => true, ...clock }, (u) => updates.push(u));
  assert.deepEqual(result.rows.map((r) => [r.id, r.phase, r.error]), [["a", "approved", ""], ["b", "failed", "reauthentication_required"], ["c", "approved", ""]]);
  assert.equal(calls.filter((c) => c.kind === "submit" && c.id === "b").length, 0);
  assert.equal(updates[0].stage, "identity");
  assert.equal(updates.at(-1)!.stage, "done");
});

test("refusals, unknown effects and transport failures stay listed per row", async () => {
  const clock = virtual(), calls: Call[] = [];
  const client = fakeClient(calls, clock.now, (kind, id) => {
    if (kind === "prepare" && id === "a") return new DecisionError("permission_denied", "none");
    if (kind === "submit" && id === "b") return new DecisionError("revision_conflict", "none");
    if (kind === "submit" && id === "c") return new DecisionError("service_unavailable", "unknown");
    if (kind === "submit" && id === "d") return new Error("boom");
    if (kind === "prepare" && id === "e") return "self_approval_denied";
  });
  const result = await runBulk(["a", "b", "c", "d", "e", "f"].map((id) => charge(id)), "Checked", { client, ...clock });
  assert.deepEqual(result.rows.map((r) => [r.id, r.phase, r.error]), [
    ["a", "failed", "permission_denied"],
    ["b", "failed", "revision_conflict"],
    ["c", "unknown", "service_unavailable"],
    ["d", "unknown", "service_unavailable"],
    ["e", "failed", "self_approval_denied"],
    ["f", "approved", ""],
  ]);
  assert.deepEqual(tally(result.rows), { approved: 1, failed: 3, unknown: 2, notSent: 0, done: 6 });
});

test("an abort stops before the next row and marks the rest not sent", async () => {
  const clock = virtual(), calls: Call[] = [], abort = new AbortController();
  const client = fakeClient(calls, clock.now, (kind) => { if (kind === "submit") abort.abort(); });
  const result = await runBulk([charge("a"), charge("b")], "Checked", { client, signal: abort.signal, ...clock });
  assert.deepEqual(result.rows.map((r) => [r.phase, r.error]), [["approved", ""], ["not_sent", "stopped"]]);
});

test("an empty rationale fails each row without sending an approval", async () => {
  const clock = virtual(), calls: Call[] = [];
  const result = await runBulk([charge("a")], "  ", { client: fakeClient(calls, clock.now), ...clock });
  assert.deepEqual(result.rows.map((r) => [r.phase, r.error]), [["failed", "invalid_decision"]]);
  assert.deepEqual(calls.map((c) => c.kind), ["prepare"]);
});

test("an abort during the pacing wait sends no approval", async () => {
  const calls: Call[] = [], abort = new AbortController();
  let t = 0;
  const now = () => t;
  const sleep = async (ms: number) => { abort.abort(); t += ms; };
  const result = await runBulk([charge("a"), charge("b")], "Checked", { client: fakeClient(calls, now), signal: abort.signal, now, sleep });
  assert.deepEqual(calls.map((c) => c.kind), ["prepare"]);
  assert.deepEqual(result.rows.map((r) => [r.phase, r.error]), [["not_sent", "stopped"], ["not_sent", "stopped"]]);
});

test("an abort during the wait before the first prepare sends nothing", async () => {
  const calls: Call[] = [], abort = new AbortController();
  let t = 0;
  const result = await runBulk([charge("a")], "Checked", { client: fakeClient(calls, () => t), signal: abort.signal, now: () => t, gap: 1000, sleep: async (ms) => { t += ms; } , stepUp: async () => { abort.abort(); return true; } });
  assert.equal(calls.length, 0);
  assert.deepEqual(result.rows.map((r) => r.phase), ["not_sent"]);
});
