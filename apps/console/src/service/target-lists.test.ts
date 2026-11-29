import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError, type AdminClient, type Outcome } from "./admin";
import { changedOf, fixedOf, targetListClient } from "./target-lists";

const digest = "c".repeat(64);
const outcome = (fields: Record<string, string>): Outcome => ({ status: "completed", state: "open", job_id: "", fields });
const fixFields = { target_list: "tl-4", digest, matched: "12", excluded: "0", basis: "3.9", basis_changed: "true", count_changed: "false", fixed_at: "T1", expires_at: "T2",
  "filter.status": "active", "filter.role": "member" };

test("a fix outcome becomes a fixed list with its filters in key order", () => {
  const got = fixedOf(outcome(fixFields), 11);
  assert.equal(got.seen, 11);
  assert.equal(got.id, "tl-4");
  assert.equal(got.matched, 12);
  assert.equal(got.basis_changed, true);
  assert.deepEqual(got.filter, [{ key: "role", value: "member" }, { key: "status", value: "active" }]);
  for (const broken of [{ digest: "short" }, { matched: "-1" }, { matched: "01" }, { basis_changed: "yes" }, { target_list: "" }]) {
    assert.throws(() => fixedOf(outcome({ ...fixFields, ...broken }), 0), (e) => e instanceof AdminError && e.failure === "invalid", JSON.stringify(broken));
  }
  assert.equal(changedOf(got, outcome({ target_list: "tl-4", digest: "d".repeat(64), excluded: "2" })).excluded, 2);
  assert.throws(() => changedOf(got, outcome({ target_list: "tl-5", digest: "d".repeat(64), excluded: "2" })));
});

test("the client sends the area, the seen basis and count, and reads with the area", async () => {
  const sent: unknown[] = [];
  const read: string[] = [];
  const api = {
    command: async (...args: unknown[]) => { sent.push(args); return outcome(fixFields); },
    read: async (path: string) => {
      read.push(path);
      return path.includes("/targets")
        ? { revision: "r", target_list: "tl-4", order: "id", rows: [{ id: "u-1", login: "a", state: "active", excluded: false, excluded_reason: "" }], next: "" }
        : { revision: "r", server_time: "T", target_list: "tl-4", area: "identity.users", filter: [], digest, basis: "3.9", current_basis: "4.0", basis_changed: true, fixed_revision: "r",
          matched_at_fix: 12, visible_now: 11, excluded_visible: 0, state: "open", fixed_at: "T1", expires_at: "T2" };
    },
  } as unknown as AdminClient;
  const c = targetListClient(api, "identity.users");
  const fixed = await c.fix({ role: "member" }, { basis: "3.8", count: 11 }, "rev", "why", { request: "q", key: "k" });
  assert.deepEqual((sent[0] as unknown[]).slice(0, 5), ["target_list.fix", "target-lists", "rev", "why", { role: "member", area: "identity.users", seen_basis: "3.8", seen_count: "11" }]);
  assert.equal(fixed.seen, 11);
  await c.exclude(fixed, ["u-1", "u-2"], "rev", "why", { request: "q2", key: "k2" });
  assert.deepEqual((sent[1] as unknown[]).slice(0, 5), ["target_list.exclude", "tl-4", "rev", "why", { area: "identity.users", digest, ids: "u-1\nu-2" }]);
  await c.include(fixed, ["u-1"], "rev", "why", { request: "q3", key: "k3" });
  assert.deepEqual((sent[2] as unknown[]).slice(0, 5), ["target_list.include", "tl-4", "rev", "why", { area: "identity.users", digest, ids: "u-1" }]);
  await c.discard(fixed, "rev", "why", { request: "q4", key: "k4" });
  assert.deepEqual((sent[3] as unknown[]).slice(0, 5), ["target_list.discard", "tl-4", "rev", "why", { area: "identity.users" }]);
  const sum = await c.summary("tl-4");
  assert.equal(sum.visible_now, 11);
  const page = await c.targets("tl-4", "u-0", 2);
  assert.equal(page.rows[0].id, "u-1");
  assert.deepEqual(read, ["/target-lists/tl-4?area=identity.users", "/target-lists/tl-4/targets?area=identity.users&limit=2&after=u-0"]);
});

test("a summary or page that breaks its shape is an invalid read", async () => {
  const api = { read: async () => ({ revision: "r", target_list: "tl-4", order: "name", rows: [], next: "" }) } as unknown as AdminClient;
  await assert.rejects(targetListClient(api, "identity.users").targets("tl-4"), (e) => e instanceof AdminError && e.failure === "invalid");
  const whole = { revision: "r", server_time: "T", target_list: "tl-4", area: "identity.users", filter: [], digest, basis: "3.9", current_basis: "4.0", basis_changed: true, fixed_revision: "r",
    matched_at_fix: 12, visible_now: -1, excluded_visible: 0, state: "open", fixed_at: "T1", expires_at: "T2" };
  const bad = { read: async () => whole } as unknown as AdminClient;
  await assert.rejects(targetListClient(bad, "identity.users").summary("tl-4"), (e) => e instanceof AdminError && e.failure === "invalid");
});

test("the owner's open lists are read for the area", async () => {
  const seen: string[] = [];
  const list = { revision: "r", server_time: "T", target_list: "tl-4", area: "identity.users", filter: [], digest, basis: "b", current_basis: "b", basis_changed: false,
    fixed_revision: "r", matched_at_fix: 2, visible_now: 2, excluded_visible: 0, state: "open", fixed_at: "T1", expires_at: "T2" };
  const api = { read: async (path: string) => { seen.push(path); return { revision: "r", area: "identity.users", lists: [list] }; } } as unknown as AdminClient;
  const got = await targetListClient(api, "identity.users").open();
  assert.deepEqual([seen[0], got.length, got[0].target_list], ["/target-lists?area=identity.users", 1, "tl-4"]);
  const broken = { read: async () => ({ lists: [{ target_list: 4 }] }) } as unknown as AdminClient;
  await assert.rejects(targetListClient(broken, "identity.users").open(), (e) => e instanceof AdminError && e.failure === "invalid");
});
