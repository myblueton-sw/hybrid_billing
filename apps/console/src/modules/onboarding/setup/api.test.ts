import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError, type Attempt, type CommandId } from "../../../service/admin";
import { commandOf, detailOf, listPath, pageOf, problemOf, rowOf, setupClient, startRevision, type Commander, type StartMemo } from "./api";
import { connection } from "../pages/connections/api";

const uuid = "11111111-2222-3333-4444-555555555555";

function recorder(reply: Record<string, unknown> = {}) {
  const reads: string[] = [];
  const commands: { id: CommandId; target: string; expected: string; values: Record<string, string>; tried: Attempt }[] = [];
  const api: Commander = {
    async read(path) {
      reads.push(path);
      return reply;
    },
    async command(id, target, expected, _rationale, values, tried) {
      commands.push({ id, target, expected, values, tried });
      return { status: "ok", state: "open", job_id: "", fields: { setup: "setup-1", seq: "2", state: "open" } };
    },
  };
  return { api, reads, commands };
}

test("setup IDs are never sent to the local-connection read", async () => {
  const original = globalThis.fetch;
  let called = 0;
  globalThis.fetch = (async () => {
    called++;
    throw new Error("no network");
  }) as typeof fetch;
  try {
    await assert.rejects(connection("setup-1", new AbortController().signal), (e: Error & { code?: string }) => e.code === "request_invalid");
    assert.equal(called, 0);
  } finally {
    globalThis.fetch = original;
  }
});

test("UUIDs and account IDs are never sent to the setup read or as a command target", async () => {
  const { api, reads, commands } = recorder();
  const client = setupClient(api);
  for (const id of [uuid, "123456789012", "setup-1/../x", "setup-01"]) {
    await assert.rejects(client.get(id), (e) => e instanceof AdminError && e.failure === "invalid");
    await assert.rejects(client.send({ kind: "retire", id, seq: 1 }, "r1"), (e) => e instanceof AdminError);
  }
  assert.deepEqual(reads, []);
  assert.deepEqual(commands, []);
});

test("list paging reads 50 at a time after an offset", () => {
  assert.equal(listPath(0), "/onboarding/setups?limit=50");
  assert.equal(listPath(50), "/onboarding/setups?limit=50&after=50");
  const page = pageOf({ revision: "9", page: { total: 120, after: 0, limit: 50, next: 50 }, setups: [{ id: "setup-1", cloud: "aws", label: "AWS", state: "open" }, { id: uuid }] });
  assert.equal(page.next, 50);
  assert.deepEqual(page.rows.map((r) => r.id), ["setup-1"]);
  assert.equal(pageOf({ revision: "9", page: { total: 1 }, setups: [] }).next, null);
});

test("rows render the D2b scope and masked account only when the server sends them", () => {
  const before = rowOf({ id: "setup-1", cloud: "aws", label: "AWS", state: "open" })!;
  assert.equal(before.scope, undefined);
  assert.equal(before.accountLast4, undefined);
  const after = rowOf({ id: "setup-2", cloud: "aws", label: "AWS", state: "open", scope: null, account_last4: "••9012" })!;
  assert.equal(after.scope, null);
  assert.equal(after.accountLast4, "••9012");
  assert.equal(rowOf({ id: "setup-3", scope: "account" })!.scope, "account");
});

test("the detail keeps the server's masking flag and evaluation", () => {
  const d = detailOf({
    revision: "4", id: "setup-1", cloud: "aws", label: "AWS", state: "open", seq: 3, answers: { "aws.payer": "direct" }, values: { aws_account_id: "********9012" }, values_masked: true,
    evaluation: { current: { options: [{ enabled: true, id: "standalone", preselected: false }], question: "aws.kind" }, error: null, invalidated: [], next: null, path: [{ answer: "direct", implicit: false, question: "aws.payer" }] },
  })!;
  assert.equal(d.valuesMasked, true);
  assert.equal(d.values.aws_account_id, "********9012");
  assert.deepEqual(d.facts, {});
  assert.equal(d.evaluation?.current?.question, "aws.kind");
  assert.equal(detailOf({ id: "setup-1", values_masked: false, cloud_removed: true, evaluation: null })!.evaluation, null);
  assert.equal(detailOf({ id: "setup-1" })!.valuesMasked, true);
});

test("commands carry the R2b names, targets and fields", () => {
  assert.deepEqual(commandOf({ kind: "start", cloud: "aws", label: "AWS" }), { id: "onboarding.setup_start", target: "setups", fields: { cloud: "aws", label: "AWS" } });
  assert.deepEqual(commandOf({ kind: "answer", id: "setup-2", seq: 3, answer: { question: "aws.payer", option: "direct" } }), {
    id: "onboarding.setup_answer", target: "setup-2", fields: { expected: "3", question: "aws.payer", option: "direct" },
  });
  assert.deepEqual(commandOf({ kind: "answer", id: "setup-2", seq: 4, answer: { values: { aws_account_id: "123456789012" } } }).fields, { expected: "4", values: '{"aws_account_id":"123456789012"}' });
  assert.deepEqual(commandOf({ kind: "exit", id: "setup-2", seq: 5, exit: "go_back" }).fields, { expected: "5", exit: "go_back" });
  assert.deepEqual(commandOf({ kind: "register", id: "setup-2", seq: 6 }), { id: "onboarding.connection_register", target: "setup-2", fields: { expected: "6" } });
  assert.deepEqual(commandOf({ kind: "retire", id: "setup-2", seq: 6 }), { id: "onboarding.setup_retire", target: "setup-2", fields: { expected: "6" } });
});

test("a retried identical command reuses its idempotency key and a new one gets a fresh key", async () => {
  const { commands } = recorder();
  let fail = true;
  const api: Commander = {
    async read() {
      return {};
    },
    async command(id, target, expected, _r, values, tried) {
      commands.push({ id, target, expected, values, tried });
      if (fail) {
        fail = false;
        throw new AdminError("unavailable");
      }
      return { status: "ok", state: "open", job_id: "", fields: {} };
    },
  };
  const client = setupClient(api);
  const change = { kind: "answer" as const, id: "setup-1", seq: 1, answer: { question: "aws.payer", option: "direct" } };
  await assert.rejects(client.send(change, "r1"));
  await client.send(change, "r1");
  await client.send(change, "r1");
  assert.equal(commands[0].tried.key, commands[1].tried.key);
  assert.notEqual(commands[1].tried.key, commands[2].tried.key);
  assert.equal(commands[0].expected, "r1");
});

test("refusals map to the screen's problems", () => {
  assert.equal(problemOf(new AdminError("denied", [], 0, "", "permission_denied")), "denied");
  assert.equal(problemOf(new AdminError("approval_stale", [], 0, "", "approval_stale")), "stale");
  assert.equal(problemOf(new AdminError("unavailable", [], 0, "", "unsupported_command")), "missing");
  assert.equal(problemOf(new AdminError("busy", [], 0, "", "dependency_unavailable")), "busy");
  assert.equal(problemOf(new AdminError("reauth_cancelled")), "reauth");
  assert.equal(problemOf(new AdminError("stage", [], 0, "", "invalid_stage")), "stage");
  assert.equal(problemOf(new AdminError("unauthenticated")), "signedOut");
  assert.equal(problemOf(new Error("x")), "other");
});

test("a retried start reuses the first attempt's revision and idempotency key, so a lost reply cannot create a second setup", async () => {
  const sent: { key: string; expected: string; target: string }[] = [];
  let reads = 0;
  let lost = true;
  const api: Commander = {
    async read() {
      reads++;
      return { revision: `r${reads}`, page: {}, setups: [] };
    },
    async command(_id, target, expected, _r, _values, tried) {
      sent.push({ key: tried.key, expected, target });
      if (lost) {
        lost = false;
        throw new AdminError("unavailable");
      }
      return { status: "ok", state: "open", job_id: "", fields: { setup: "setup-1" } };
    },
  };
  const client = setupClient(api);
  const memo: StartMemo = { current: null };
  const change = { kind: "start" as const, cloud: "aws", label: "AWS" };
  await assert.rejects(client.send(change, await startRevision(client, "AWS", memo)));
  await client.send(change, await startRevision(client, "AWS", memo));
  assert.equal(reads, 1);
  assert.equal(sent.length, 2);
  assert.equal(sent[0].key, sent[1].key);
  assert.equal(sent[0].expected, "r1");
  assert.equal(sent[1].expected, "r1");
  assert.equal(sent[1].target, "setups");
  assert.equal(await startRevision(client, "Other", memo), "r2");
});
