import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError, type AdminClient, type Outcome } from "../../../../service/admin";
import type { MatchCount } from "../../../../service/identity-bulk";
import { fixThroughList, leftover as isLeftover } from "./match-fix";

const digest = "e".repeat(64);
const fixed: Outcome = { status: "completed", state: "open", job_id: "", fields: { target_list: "tl-7", digest, matched: "4", excluded: "0", basis: "9.1", basis_changed: "false",
  count_changed: "false", fixed_at: "T1", expires_at: "T2" } };
const staged: Outcome = { status: "completed", state: "draft", job_id: "", fields: { draft: "bulk-draft-3", matched: "4", count: "4" } };
const count: MatchCount = { count: 4, complete: true, over_limit: false, limit: 5000, scan_budget: 20000, list_version: "9.1", server_time: "T0" };
const query = { q: "", status: "", membership: "", role: "member", period: "", signin: "", invitation: "", holder: "", method: "", limit: 50, after: "" } as never;

function fake(answers: Record<string, (Outcome | Error)[]>, open: unknown[] = []) {
  const calls: { id: string; target: string; values: Record<string, string>; key: string }[] = [];
  const api = {
    read: async () => ({ lists: open }),
    command: async (id: string, target: string, _expected: string, _why: string, values: Record<string, string>, tried: { key: string }) => {
      calls.push({ id, target, values, key: tried.key });
      const next = answers[id]?.shift();
      if (next instanceof Error) throw next;
      if (!next) throw new Error("unexpected " + id);
      return next;
    },
  } as unknown as AdminClient;
  return { api, calls };
}

test("a whole-filter selection fixes a target list and stages it into a revocation draft", async () => {
  const { api, calls } = fake({ "target_list.fix": [fixed], "bulk_revocation.add_target_list": [staged] });
  const out = await fixThroughList(api, query, count, async () => "r5", "why");
  assert.equal(out.fields.draft, "bulk-draft-3");
  assert.deepEqual(calls.map((c) => c.id), ["target_list.fix", "bulk_revocation.add_target_list"]);
  assert.equal(calls[0].target, "target-lists");
  assert.equal(calls[0].values.area, "identity.users");
  assert.equal(calls[0].values.seen_basis, "9.1");
  assert.equal(calls[0].values.seen_count, "4");
  assert.equal(calls[0].values.role, "member");
  assert.deepEqual(calls[1].values, { target_list: "tl-7", digest });
  assert.equal(calls[1].target, "bulk-revocations");
});

test("a revision conflict is retried once with the same key, and a second refusal is not", async () => {
  const conflict = () => new AdminError("conflict");
  const { api, calls } = fake({ "target_list.fix": [conflict(), fixed], "bulk_revocation.add_target_list": [conflict(), staged] });
  await fixThroughList(api, query, count, async () => "r5", "why");
  assert.deepEqual(calls.map((c) => c.id), ["target_list.fix", "target_list.fix", "bulk_revocation.add_target_list", "bulk_revocation.add_target_list"]);
  assert.equal(calls[0].key, calls[1].key);
  assert.equal(calls[2].key, calls[3].key);
  const twice = fake({ "target_list.fix": [conflict(), conflict()] });
  await assert.rejects(fixThroughList(twice.api, query, count, async () => "r5", "why"), (e) => e instanceof AdminError && e.failure === "conflict");
});

test("when staging is refused the fixed list is discarded and the refusal is passed on", async () => {
  const refused = new AdminError("refused");
  const { api, calls } = fake({ "target_list.fix": [fixed], "bulk_revocation.add_target_list": [refused], "target_list.discard": [staged] });
  await assert.rejects(fixThroughList(api, query, count, async () => "r5", "why"), (e) => e === refused);
  assert.deepEqual(calls.map((c) => c.id), ["target_list.fix", "bulk_revocation.add_target_list", "target_list.discard"]);
  assert.equal(calls[2].target, "tl-7");
  const failedDiscard = fake({ "target_list.fix": [fixed], "bulk_revocation.add_target_list": [refused], "target_list.discard": [new AdminError("unavailable")] });
  await assert.rejects(fixThroughList(failedDiscard.api, query, count, async () => "r5", "why"), (e) => e === refused, "a failed discard does not hide the refusal");
  const fixRefused = fake({ "target_list.fix": [refused] });
  await assert.rejects(fixThroughList(fixRefused.api, query, count, async () => "r5", "why"), (e) => e === refused);
  assert.deepEqual(fixRefused.calls.map((c) => c.id), ["target_list.fix"]);
});

const openList = (id: string, fixedAt: string) => ({ revision: "r", server_time: "2026-11-29T09:05:00Z", target_list: id, area: "identity.users", filter: [], digest, basis: "b",
  current_basis: "b", basis_changed: false, fixed_revision: "r", matched_at_fix: 3, visible_now: 3, excluded_visible: 0, state: "open", fixed_at: fixedAt, expires_at: "2026-11-29T09:30:00Z" });
const leftover = (id: string) => openList(id, "2026-11-29T09:00:00Z");
const fresh = (id: string) => openList(id, "2026-11-29T09:04:50Z");

test("a refused fix discards the owner's leftover lists and tries once more", async () => {
  const refused = new AdminError("refused");
  const { api, calls } = fake({ "target_list.fix": [refused, fixed], "target_list.discard": [staged, staged], "bulk_revocation.add_target_list": [staged] }, [leftover("tl-1"), fresh("tl-3"), leftover("tl-2")]);
  const out = await fixThroughList(api, query, count, async () => "r5", "why");
  assert.equal(out.fields.draft, "bulk-draft-3");
  assert.deepEqual(calls.map((c) => c.id + ":" + c.target), ["target_list.fix:target-lists", "target_list.discard:tl-1", "target_list.discard:tl-2", "target_list.fix:target-lists",
    "bulk_revocation.add_target_list:bulk-revocations"]);
  assert.notEqual(calls[0].key, calls[3].key, "the retried fix is a new attempt");
});

test("a refused fix with no leftover lists is passed on without discarding anything", async () => {
  const refused = new AdminError("refused");
  const { api, calls } = fake({ "target_list.fix": [refused] });
  await assert.rejects(fixThroughList(api, query, count, async () => "r5", "why"), (e) => e === refused);
  assert.deepEqual(calls.map((c) => c.id), ["target_list.fix"]);
  const again = fake({ "target_list.fix": [refused, refused], "target_list.discard": [staged] }, [leftover("tl-9")]);
  await assert.rejects(fixThroughList(again.api, query, count, async () => "r5", "why"), (e) => e === refused, "a second refusal is passed on");
  assert.deepEqual(again.calls.map((c) => c.id), ["target_list.fix", "target_list.discard", "target_list.fix"]);
});

test("only lists older than a minute count as leftovers, and failures around the cleanup keep the refusal", async () => {
  assert.equal(isLeftover("2026-11-29T09:00:00Z", "2026-11-29T09:01:00Z"), true);
  assert.equal(isLeftover("2026-11-29T09:00:30Z", "2026-11-29T09:01:00Z"), false, "a list another tab is still using is left alone");
  assert.equal(isLeftover("T1", "2026-11-29T09:01:00Z"), false);
  const refused = new AdminError("refused");
  const onlyFresh = fake({ "target_list.fix": [refused] }, [fresh("tl-5")]);
  await assert.rejects(fixThroughList(onlyFresh.api, query, count, async () => "r5", "why"), (e) => e === refused);
  assert.deepEqual(onlyFresh.calls.map((c) => c.id), ["target_list.fix"], "a fresh list is never discarded");
  const readFails = fake({ "target_list.fix": [refused] });
  readFails.api.read = async () => { throw new AdminError("busy"); };
  await assert.rejects(fixThroughList(readFails.api, query, count, async () => "r5", "why"), (e) => e === refused, "a failed read keeps the original refusal");
  const discardFails = fake({ "target_list.fix": [refused, fixed], "target_list.discard": [new AdminError("busy")], "bulk_revocation.add_target_list": [staged] }, [leftover("tl-6")]);
  const out = await fixThroughList(discardFails.api, query, count, async () => "r5", "why");
  assert.equal(out.fields.draft, "bulk-draft-3", "a failed discard still lets the fix be tried once more");
});
