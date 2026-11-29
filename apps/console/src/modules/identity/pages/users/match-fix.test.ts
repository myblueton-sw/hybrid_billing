import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError, type AdminClient, type Outcome } from "../../../../service/admin";
import type { MatchCount } from "../../../../service/identity-bulk";
import { fixThroughList } from "./match-fix";

const digest = "e".repeat(64);
const fixed: Outcome = { status: "completed", state: "open", job_id: "", fields: { target_list: "tl-7", digest, matched: "4", excluded: "0", basis: "9.1", basis_changed: "false",
  count_changed: "false", fixed_at: "T1", expires_at: "T2" } };
const staged: Outcome = { status: "completed", state: "draft", job_id: "", fields: { draft: "bulk-draft-3", matched: "4", count: "4" } };
const count: MatchCount = { count: 4, complete: true, over_limit: false, limit: 5000, scan_budget: 20000, list_version: "9.1", server_time: "T0" };
const query = { q: "", status: "", membership: "", role: "member", period: "", signin: "", invitation: "", holder: "", method: "", limit: 50, after: "" } as never;

function fake(answers: Record<string, (Outcome | Error)[]>) {
  const calls: { id: string; target: string; values: Record<string, string>; key: string }[] = [];
  const api = {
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
