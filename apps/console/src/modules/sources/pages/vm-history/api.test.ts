import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { assetDetailOf, checkpointsOf, sourcesOf, usageOf, usesOf, vmReads } from "./api";
import { assetBody, checkpointsBody, sourcesBody, usageBody, usesBody } from "./fixtures";
import { failureOf, hashWith, summaryOf, tabOf } from "./model";

test("the sources read keeps the zone, the synthetic mark and both rights, and refuses a missing right", () => {
  const s = sourcesOf(sourcesBody);
  assert.equal(s.sources[0].synthetic, true);
  assert.equal(s.sources[1].synthetic, false);
  assert.equal(s.billingZone, "UTC");
  assert.deepEqual(s.billingZoneNext, { zone: "Asia/Seoul", from: "2026-12-10T15:00:00Z" });
  assert.deepEqual(s.rights, { approve: true, record: false });
  assert.equal(sourcesOf({ ...sourcesBody, billing_zone_next: {} }).billingZoneNext, null);
  assert.throws(() => sourcesOf({ ...sourcesBody, rights: { approve_vm_history_changes: true } }), AdminError);
  assert.throws(() => sourcesOf({ ...sourcesBody, billing_zone: "" }), AdminError);
});

test("checkpoints keep an unread stream distinct from one with no windows at risk", () => {
  const c = checkpointsOf(checkpointsBody);
  assert.equal(c.streams[1].checkpoint, null);
  assert.equal(c.streams[1].atRisk, null);
  assert.equal(c.streams[2].atRisk?.windows, 4);
  assert.equal(c.streams[2].expiredLatest.length, 1);
});

test("asset detail and usage keep exact strings and the entry without an organisation key", () => {
  const d = assetDetailOf(assetBody);
  assert.equal(d.asset.origins, 1);
  assert.equal(d.spans.more, true);
  const u = usageOf(usageBody);
  assert.equal(u.configuration.entries[0].memory.integral, "371085174374400");
  assert.equal(u.configuration.none?.seconds, 3600);
  assert.equal(u.energy.joules, "1234567.5");
  assert.equal(u.energy.counters[1].joules, "");
  assert.throws(() => usageOf({ result: { ...usageBody.result, configuration: { ...usageBody.result.configuration, covered: 1.5 } } }), AdminError);
});

test("reads go to the vm history paths with encoded ids and parse failures become invalid", async () => {
  const asked: string[] = [];
  const reads = vmReads({ read: async (path: string) => { asked.push(path); return path.endsWith("/checkpoints") ? { streams: "x" } : path.includes("/usage") ? usageBody : path.includes("/assets/") ? assetBody : sourcesBody; } });
  await reads.sources();
  await reads.assets("synthetic-vcenter:lab", "vm/1");
  await reads.asset("a", "vm-1", { spans_after: "2026-11-01T00:00:00Z", placements_after: "", counters_after: "" });
  await reads.usage("a", "vm-1", "2026-12-03T00:00:00Z", "2026-12-04T00:00:00Z");
  await assert.rejects(reads.checkpoints("a"), (e: unknown) => e instanceof AdminError && e.failure === "invalid");
  assert.deepEqual(asked.slice(0, 4), [
    "/vmhistory/sources",
    "/vmhistory/sources/synthetic-vcenter%3Alab/assets?limit=25&after=vm%2F1",
    "/vmhistory/sources/a/assets/vm-1?limit=25&spans_after=2026-11-01T00%3A00%3A00Z",
    "/vmhistory/sources/a/assets/vm-1/usage?from=2026-12-03T00%3A00%3A00Z&to=2026-12-04T00%3A00%3A00Z",
  ]);
});

test("the work summary counts per source and says why a count is not available", () => {
  const s = sourcesOf(sourcesBody).sources[0];
  const full = summaryOf(s, checkpointsOf(checkpointsBody), usesOf(usesBody));
  assert.deepEqual(full, { windows: { kind: "count", n: 4 }, proposals: { kind: "count", n: 3 }, waiting: { kind: "count", n: 1 }, stale: { kind: "count", n: 1 } });
  const unknown = summaryOf(s, null, null);
  assert.deepEqual(unknown.windows, { kind: "unknown", reason: "checkpointsUnread" });
  assert.deepEqual(unknown.waiting, { kind: "unknown", reason: "usesUnread" });
  const partial = summaryOf(s, null, usesOf({ ...usesBody, unreconciled_total: 150 }));
  assert.deepEqual(partial.stale, { kind: "unknown", reason: "usesPartial", n: 3 });
});

test("tabs, deep links and failures map as the plan says", () => {
  assert.equal(tabOf(new URLSearchParams("")), "collection");
  assert.equal(tabOf(new URLSearchParams("view=gaps")), "assets");
  assert.equal(tabOf(new URLSearchParams("view=meters")), "assets");
  assert.equal(tabOf(new URLSearchParams("view=statements")), "statements");
  assert.equal(tabOf(new URLSearchParams("view=nope")), "collection");
  assert.equal(hashWith("#/meters?view=assets&asset=vm-1", { asset: "", view: "collection" }), "#/meters?view=collection");
  assert.equal(failureOf(new AdminError("denied")), "permission");
  assert.equal(failureOf(new AdminError("unauthenticated")), "session");
  assert.equal(failureOf(new AdminError("unavailable", [], 0, "", "unsupported_command")), "notFound");
  assert.equal(failureOf(new AdminError("busy", [], 0, "", "dependency_unavailable")), "unavailable");
  assert.equal(failureOf(new AdminError("stage", [], 0, "", "invalid_stage")), "rejected");
  assert.equal(failureOf(new Error("x")), "unavailable");
});

test("a host counter inside its current state envelope keeps its measurement fields", () => {
  const host = assetDetailOf({...assetBody, counters:{items:[{counter:{id:"east-energy",unit:"J",quantity:"energy",interval:300},state:"live"}]}});
  assert.equal(host.counters.items[0].id,"east-energy");
  assert.equal(host.counters.items[0].interval,300);
});
