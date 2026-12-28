import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { AdminError, type Attempt, type CommandId } from "../../../service/admin";
import {
  accessConfirmed,
  attentionOf,
  checkProblemOf,
  connectionClient,
  connectionOf,
  connectionPageOf,
  connectionsListPath,
  connStateOf,
  readConnections,
  utcTime,
  type Connection,
} from "./connections";

type Raw = Record<string, unknown>;
const captured = JSON.parse(readFileSync(new URL("./connections.fixture.json", import.meta.url), "utf8")) as { revision: string; connections: Raw[]; page: Raw };
const goRow = () => structuredClone(captured.connections[0]);

test("the Go API's connection list passes the console parser", () => {
  const page = connectionPageOf(captured);
  assert.equal(page.revision, captured.revision);
  assert.equal(page.next, null);
  const [c] = page.rows;
  assert.equal(c.id, "conn-1");
  assert.equal(c.setup, "setup-1");
  assert.equal(c.status, "receiving_data");
  assert.equal(c.readerConfigured, true);
  assert.deepEqual(c.latest, { at: "2026-11-16T09:00:15Z", period: "2026-11", revision: 1, files: 1, rows: 3, late: false });
  assert.deepEqual(c.lastCheck, { at: "2026-11-16T09:00:15Z", state: "complete", outcome: "registered", reason: "" });
  assert.equal(connStateOf(c), "receiving");
  assert.equal(JSON.stringify(c).includes("cred-"), false);
});

test("a malformed connection fails the whole read instead of dropping the row", () => {
  const broken: [string, (r: Raw) => void][] = [
    ["id", (r) => (r.id = "setup-1")],
    ["setup", (r) => (r.setup = "conn-1")],
    ["status", (r) => (r.status = "healthy")],
    ["stopped", (r) => (r.stopped = "no")],
    ["reader", (r) => delete r.reader_configured],
    ["time", (r) => (r.last_checked_at = "yesterday")],
    ["offset time", (r) => (r.next_check_at = "2026-11-16T09:00:30+09:00")],
    ["check state", (r) => ((r.last_check as Raw).state = "ok")],
    ["check outcome", (r) => ((r.last_check as Raw).outcome = "accepted")],
    ["reason", (r) => ((r.last_check as Raw).reason = "Bad Reason")],
    ["rows", (r) => ((r.latest_delivery as Raw).rows = -1)],
    ["fractional rows", (r) => ((r.latest_delivery as Raw).rows = 1.5)],
    ["period", (r) => ((r.latest_delivery as Raw).period = "2026-13")],
    ["held list", (r) => (r.held_revisions = {})],
    ["held outcome", (r) => (r.held_revisions = [{ period: "2026-11", active_revision: 1, held_revision: 2, outcome: "duplicate", reason: "no_rows", at: "2026-11-16T09:00:15Z" }])],
    ["held revision", (r) => (r.held_revisions = [{ period: "2026-11", active_revision: null, held_revision: 0, outcome: "held", reason: "no_rows", at: "2026-11-16T09:00:15Z" }])],
  ];
  for (const [name, change] of broken) {
    const row = goRow();
    change(row);
    assert.throws(() => connectionOf(row), AdminError, name);
    assert.throws(() => connectionPageOf({ ...captured, connections: [row] }), AdminError, name);
  }
  assert.throws(() => connectionPageOf({ ...captured, revision: "" }), AdminError);
  assert.throws(() => connectionPageOf({ ...captured, connections: [goRow(), goRow()] }), AdminError);
  assert.throws(() => connectionPageOf({ ...captured, page: { next: -1 } }), AdminError);
});

test("states follow the server status and the last check", () => {
  const base = connectionOf(goRow());
  const waiting = (lastCheck: Connection["lastCheck"]): Connection => ({ ...base, status: "waiting_for_first_export", lastCheck });
  assert.equal(connStateOf(waiting(null)), "waitingAccess");
  assert.equal(connStateOf(waiting({ at: base.lastCheck!.at, state: "awaiting", outcome: "", reason: "" })), "waitingExport");
  assert.equal(connStateOf(waiting({ at: base.lastCheck!.at, state: "partial", outcome: "", reason: "row_count" })), "waitingExport");
  const attention = { ...base, status: "needs_attention" as const };
  assert.equal(connStateOf(attention), "attention");
  assert.deepEqual(attentionOf({ ...attention, stopped: true }), { kind: "stopped" });
  assert.deepEqual(attentionOf({ ...attention, lastCheck: { ...base.lastCheck!, state: "denied" } }), { kind: "denied" });
  assert.deepEqual(attentionOf({ ...attention, lastCheck: { ...base.lastCheck!, outcome: "held", reason: "multiple_files" } }), { kind: "reason", reason: "multiple_files" });
  assert.deepEqual(attentionOf({ ...attention, lastCheck: null }), { kind: "unknown" });
  assert.equal(attentionOf(base), null);
  assert.equal(utcTime("2026-11-16T09:00:15.123Z"), "2026-11-16 09:00 UTC");
});

function fakeApi(pages: Raw[]) {
  const reads: string[] = [];
  const commands: { id: CommandId; target: string; expected: string; values: Record<string, string>; tried: Attempt }[] = [];
  let fail: unknown = null;
  return {
    reads,
    commands,
    failNext(e: unknown) {
      fail = e;
    },
    async read(path: string) {
      reads.push(path);
      return pages[reads.length - 1];
    },
    async command(id: CommandId, target: string, expected: string, _rationale: string, values: Record<string, string>, tried: Attempt) {
      commands.push({ id, target, expected, values, tried });
      if (fail) {
        const e = fail;
        fail = null;
        throw e;
      }
      return { status: "ok", state: "requested", job_id: "", fields: { state: "requested" } };
    },
  };
}

test("all connection pages are read and keyed by setup; a repeated setup fails closed", async () => {
  const second = { ...goRow(), id: "conn-2", setup: "setup-2" };
  const api = fakeApi([
    { revision: "r1", page: { next: 1 }, connections: [goRow()] },
    { revision: "r1", page: {}, connections: [second] },
  ]);
  const read = await readConnections(api);
  assert.deepEqual(api.reads, [connectionsListPath(0), connectionsListPath(1)]);
  assert.equal(connectionsListPath(0), "/onboarding/connections?limit=100");
  assert.equal(read.revision, "r1");
  assert.deepEqual([...read.bySetup.keys()], ["setup-1", "setup-2"]);
  const twice = fakeApi([{ revision: "r1", page: {}, connections: [goRow(), { ...goRow(), id: "conn-2" }] }]);
  await assert.rejects(readConnections(twice), AdminError);
  const loop = fakeApi([{ revision: "r1", page: { next: 0 }, connections: [] }]);
  await assert.rejects(readConnections(loop), AdminError);
});

test("check now sends the step 1d command with the read revision and reuses the key only for a retry", async () => {
  const api = fakeApi([]);
  const client = connectionClient(api);
  api.failNext(new AdminError("busy", [], 0, "", "dependency_unavailable"));
  await assert.rejects(client.check("conn-1", "r15"));
  assert.equal(await client.check("conn-1", "r15"), "requested");
  assert.equal(api.commands.length, 2);
  assert.deepEqual({ id: api.commands[0].id, target: api.commands[0].target, expected: api.commands[0].expected, values: api.commands[0].values }, {
    id: "onboarding.connection_check",
    target: "conn-1",
    expected: "r15",
    values: {},
  });
  assert.equal(api.commands[1].tried.key, api.commands[0].tried.key);
  await client.check("conn-1", "r15");
  assert.notEqual(api.commands[2].tried.key, api.commands[0].tried.key);
  await assert.rejects(client.check("setup-1", "r15"), AdminError);
  assert.equal(api.commands.length, 3);
});

test("check refusals map to what the person can do", () => {
  assert.equal(checkProblemOf(new AdminError("refused", ["reader_not_configured"], 0, "", "prerequisite_failed")), "noReader");
  assert.equal(checkProblemOf(new AdminError("denied", [], 0, "", "permission_denied")), "denied");
  assert.equal(checkProblemOf(new AdminError("reauth_cancelled")), "reauth");
  assert.equal(checkProblemOf(new AdminError("busy", [], 0, "", "dependency_unavailable")), "busy");
  assert.equal(checkProblemOf(new Error("x")), "other");
});

test("Access confirmed is announced only when access was reached, never on a refusal", () => {
  assert.equal(accessConfirmed("waitingAccess", "waitingExport"), true);
  assert.equal(accessConfirmed("waitingAccess", "receiving"), true);
  assert.equal(accessConfirmed("waitingAccess", "attention"), false);
  assert.equal(accessConfirmed("waitingAccess", null), false);
  assert.equal(accessConfirmed(null, "receiving"), false);
  assert.equal(accessConfirmed("attention", "receiving"), false);
});
