import assert from "node:assert/strict";
import test from "node:test";
import { detailOf, loadPool, loadPoolAt, loadPools, Malformed, pageOf, type Reader } from "./api";
import { busanBlocked, daejeonWithdrawn, listBody, seoulApproved, seoulDraft } from "./fixtures";

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));

test("the list keeps exact decimal strings and shows amounts only for a calculated latest version", () => {
  const page = pageOf(clone(listBody));
  assert.deepEqual(page.pools.map((p) => [p.id, p.latest, p.calculation, p.total]), [["dc-busan", 1, "not_ready", null], ["dc-daejeon", 1, "withdrawn", null], ["dc-seoul", 2, "not_ready", null]]);
  const seoul = page.pools[2];
  assert.deepEqual(seoul.current, { version: 1, start: "2026-10-01T00:00:00Z", end: "2026-11-01T00:00:00Z", total: "155001", idle: "31001", unattributed: "15500" });
  assert.equal(page.next, "");
});

test("the list refuses amounts on a version that is not calculated, a partial amount set, a missing latest row and numbers for money", () => {
  const shown = clone(listBody);
  Object.assign(shown.pools[0], { total: "1", idle: "0", unattributed: "0" });
  assert.throws(() => pageOf(shown), (e: unknown) => e instanceof Malformed && e.where === "pools[0].calculation");
  const partial = clone(listBody);
  (partial.pools[2] as Record<string, unknown>).current_approved = null;
  (partial.pools[0] as Record<string, unknown>).total = "5";
  assert.throws(() => pageOf(partial), /pools\[0\]\.amounts/);
  const latest = clone(listBody);
  latest.pools[1].latest = 7;
  assert.throws(() => pageOf(latest), /pools\[1\]\.latest/);
  const float = clone(listBody);
  (float.pools[2].current_approved as Record<string, unknown>).total = 155001;
  assert.throws(() => pageOf(float), /current_approved\.total/);
  const schema = clone(listBody) as Record<string, unknown>;
  schema.schema = 2;
  assert.throws(() => pageOf(schema), /schema/);
});

test("a detail parses covers, assets, components, basis, figures, shares and registered assets", () => {
  const d = detailOf(clone(seoulApproved), "dc-seoul");
  const v = d.version;
  assert.equal(v.state, "approval_recorded");
  assert.equal(v.calculation.state, "ready");
  assert.deepEqual(v.covers, [{ kind: "vcenter_source", source: "vc-seoul", id: "", excluding: [] }]);
  assert.equal(v.assets[0].acquisition, "1200000");
  assert.deepEqual(v.components.map((c) => [c.id, c.kind, c.amount, c.includedIn]), [["dep-1", "depreciation", "100000", ""], ["fac-1", "facility", "35000", ""], ["ops-in-fac", "operations", "5000", "fac-1"], ["pw-1", "power", "20001", ""]]);
  assert.equal(v.components[3].power?.grade, "estimated");
  assert.deepEqual(v.figures && [v.figures.total, v.figures.idle, v.figures.unattributed, v.figures.byBearer.msp, v.figures.poolLevel], ["155001", "31001", "15500", "31001", "55001"]);
  assert.deepEqual(v.shares.map((s) => [s.target, s.amount, s.idle]), [["demo-fintech", "31000", false], ["demo-retail", "77500", false], ["msp-spare", "31001", true], ["unmapped-vms", "15500", false]]);
  assert.equal(v.approval?.approver, "sample-admin-2");
  assert.equal(d.registered[0].approved?.approver, "sample-admin-2");
  assert.equal(d.registered[0].pending, null);
  const blocked = detailOf(clone(busanBlocked), "dc-busan").version;
  assert.deepEqual(blocked.calculation.reasons, ["basis_not_set", "total_not_multiple_of_quantum", "power_scope_missing"]);
  assert.equal(blocked.figures, null);
  assert.equal(detailOf(clone(busanBlocked), "dc-busan").registered[0].pending?.author, "sample-admin");
  const draft = detailOf(clone(seoulDraft), "dc-seoul").version;
  assert.deepEqual([draft.version, draft.supersedes, draft.calculation.reasons], [2, 1, ["approval_not_recorded"]]);
  const gone = detailOf(clone(daejeonWithdrawn), "dc-daejeon").version;
  assert.deepEqual([gone.state, gone.withdrawnBy, gone.withdrawReason, gone.calculation.reasons], ["withdrawn", "sample-admin", "entered_in_error", ["withdrawn"]]);
});

test("a detail refuses another pool, an unlisted version, a calculation that contradicts the state and a malformed amount", () => {
  assert.throws(() => detailOf(clone(seoulApproved), "dc-busan"), /pool\.id/);
  const unlisted = clone(seoulApproved);
  unlisted.pool.version.version = 9;
  assert.throws(() => detailOf(unlisted, "dc-seoul"), /pool\.version\.version/);
  const state = clone(seoulApproved);
  state.pool.version.calculation.state = "not_ready";
  assert.throws(() => detailOf(state, "dc-seoul"), /calculation\.state/);
  const amount = clone(seoulApproved);
  (amount.pool.version.figures as Record<string, unknown>).idle = "1e3";
  assert.throws(() => detailOf(amount, "dc-seoul"), /figures\.idle/);
});

test("reads name the list cursor and the version only when asked", async () => {
  const paths: string[] = [];
  const reader: Reader = { read: async (path) => { paths.push(path); return path.startsWith("/cost-pools/") ? clone(seoulApproved) : clone(listBody); } };
  await loadPools(reader);
  await loadPools(reader, "dc-busan");
  await loadPool(reader, "dc-seoul");
  await loadPool(reader, "dc-seoul", 1);
  assert.deepEqual(paths, ["/cost-pools", "/cost-pools?after=dc-busan", "/cost-pools/dc-seoul", "/cost-pools/dc-seoul?version=1"]);
});

test("the list and the detail refuse a missing writers, provenance, current_approved or blockers field", () => {
  const current = clone(listBody);
  delete (current.pools[2] as Record<string, unknown>).current_approved;
  assert.throws(() => pageOf(current), (e: unknown) => e instanceof Malformed && /current_approved/.test(e.where));
  const writers = clone(seoulApproved);
  delete (writers.pool.version as Record<string, unknown>).writers;
  assert.throws(() => detailOf(writers, "dc-seoul"), (e: unknown) => e instanceof Malformed && /writers/.test(e.where));
  const provenance = clone(seoulApproved);
  delete ((provenance.pool.version as Record<string, unknown>).basis as Record<string, unknown>).provenance;
  assert.throws(() => detailOf(provenance, "dc-seoul"), (e: unknown) => e instanceof Malformed && /provenance/.test(e.where));
  const blockers = clone(seoulApproved);
  delete ((blockers.pool.version as Record<string, unknown>).calculation as Record<string, unknown>).blockers;
  assert.throws(() => detailOf(blockers, "dc-seoul"), (e: unknown) => e instanceof Malformed && /blockers/.test(e.where));
});

test("the detail captures the revision before reading the pool and refuses an empty revision", async () => {
  const order: string[] = [];
  const reader: Reader = { read: async (path) => { order.push(path); return clone(seoulApproved); } };
  const loaded = await loadPoolAt(reader, async () => { order.push("revision"); return "rev-7"; }, "dc-seoul", 1);
  assert.deepEqual(order, ["revision", "/cost-pools/dc-seoul?version=1"]);
  assert.equal(loaded.revision, "rev-7");
  assert.equal(loaded.detail.id, "dc-seoul");
  await assert.rejects(loadPoolAt(reader, async () => "", "dc-seoul"), (e: unknown) => e instanceof Malformed && e.where === "revision");
});
