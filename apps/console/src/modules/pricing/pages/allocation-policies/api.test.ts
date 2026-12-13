import assert from "node:assert/strict";
import test from "node:test";
import { detailOf, loadPool, loadPoolAt, loadPools, Malformed, pageOf, runToShow, type Reader } from "./api";
import { licencesHeld, listBody, networkReview, platformLatest, platformPublished, platformReview, supportStaging, supportWithdrawn } from "./fixtures";

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));
type Body = Record<string, unknown>;
const pool = (b: unknown) => (b as { pool: Body }).pool;
const run = (b: unknown) => pool(b).run as Body;

test("the list keeps the latest version, its runs and every published chargeback with its conservation as exact decimal strings", () => {
  const page = pageOf(clone(listBody));
  assert.deepEqual(page.pools.map((p) => [p.id, p.latest.version, p.latest.approval, p.runs.map((r) => r.state), p.chargebacks.length]), [
    ["shared-licences", 1, "approved", ["held"], 0],
    ["shared-network", 1, "approved", ["sealed"], 0],
    ["shared-platform", 2, "approved", ["sealed"], 1],
    ["shared-support", 1, "awaiting_approval", ["staging", "withdrawn"], 0],
  ]);
  const cb = page.pools[2].chargebacks[0];
  assert.deepEqual([cb.version, cb.run, cb.conservation.total, cb.conservation.allocated, cb.conservation.unallocated, cb.conservation.balanced], [1, "chargeback-2026-10", "4500.00", "3802.5", "697.5", true]);
  assert.deepEqual(cb.conservation.byBearer, { msp: "697.5", organization: "3622.5", unattributed: "180" });
  assert.equal(page.pools[3].latest.approver, "");
  assert.equal(page.next, "");
});

test("the list refuses a chargeback without conservation, amounts as numbers, a calculation that contradicts the run state and conservation on a list run", () => {
  const missing = clone(listBody) as Body;
  ((missing.pools as Body[])[2].chargebacks as Body[])[0].conservation = null;
  assert.throws(() => pageOf(missing), (e: unknown) => e instanceof Malformed && /chargebacks\[0\]\.conservation/.test(e.where));
  const number = clone(listBody) as Body;
  (((number.pools as Body[])[2].chargebacks as Body[])[0].conservation as Body).unallocated = 697.5;
  assert.throws(() => pageOf(number), /conservation\.unallocated/);
  const calc = clone(listBody) as Body;
  (((calc.pools as Body[])[1].runs as Body[])[0].calculation as Body).state = "ready";
  assert.throws(() => pageOf(calc), /calculation\.state/);
  const listed = clone(listBody) as Body;
  ((listed.pools as Body[])[1].runs as Body[])[0].conservation = (((listed.pools as Body[])[2].chargebacks as Body[])[0].conservation);
  assert.throws(() => pageOf(listed), /runs/);
  const approver = clone(listBody) as Body;
  ((approver.pools as Body[])[3].latest as Body).approver = "sample-admin";
  assert.throws(() => pageOf(approver), /latest\.approver/);
  const schema = clone(listBody) as Body;
  schema.schema = 2;
  assert.throws(() => pageOf(schema), /schema/);
});

test("a published chargeback parses its basis, shares, totals, review and publisher; the residual share is marked", () => {
  const d = detailOf(clone(platformPublished) as Body, "shared-platform");
  assert.deepEqual([d.version.version, d.version.denominator, d.version.capacity, d.version.residualBearer, d.version.quantum], [1, "capacity", "100", "msp", "0.01"]);
  const r = d.run!;
  assert.deepEqual([r.id, r.state, r.calculation.state, r.publisher, r.residualReason, r.residual], ["chargeback-2026-10", "published", "ready", "sample-admin-2", "below_capacity", "697.5"]);
  assert.deepEqual(r.shares.filter((s) => s.residual).map((s) => [s.target, s.bearer, s.amount]), [[":residual", "msp", "697.5"]]);
  assert.equal(r.totals.length, 5);
  assert.equal(r.review?.reviewer, "sample-admin-2");
  assert.equal(r.digest, r.review?.digest);
});

test("a sealed chargeback carries its review digest, the current chargeback and per-target differences, including targets absent on either side", () => {
  const r = detailOf(clone(platformReview) as Body, "shared-platform", "chargeback-2026-10-r2").run!;
  assert.equal(r.calculation.state, "review");
  assert.deepEqual(r.calculation.reasons, ["review_pending"]);
  assert.equal(r.review?.reviewer, "");
  assert.deepEqual(r.review?.current, { version: 1, run: "chargeback-2026-10" });
  assert.deepEqual(r.review?.differences.find((x) => x.target === "demo-media"), { target: "demo-media", amount: "", current: "697.5", difference: "-697.5" });
  assert.deepEqual(r.review?.differences.find((x) => x.target === "demo-north"), { target: "demo-north", amount: "480", current: "", difference: "480" });
  assert.equal(detailOf(clone(networkReview) as Body, "shared-network").run?.review?.current, null);
});

test("held, staging and withdrawn runs carry no conservation and their reasons", () => {
  const held = detailOf(clone(licencesHeld) as Body, "shared-licences").run!;
  assert.deepEqual([held.state, held.hold, held.conservation, held.calculation.reasons, held.pending?.proposer], ["held", "zero_denominator", null, ["zero_denominator", "settlement_pending"], "sample-admin"]);
  const staging = detailOf(clone(supportStaging) as Body, "shared-support").run!;
  assert.deepEqual([staging.staged, staging.declared, staging.calculation.reasons], [1, 2, ["chunks_missing"]]);
  const gone = detailOf(clone(supportWithdrawn) as Body, "shared-support").run!;
  assert.deepEqual([gone.state, gone.withdrawReason, gone.withdrawer, gone.calculation.state], ["withdrawn", "entered_in_error", "sample-admin-3", "withdrawn"]);
});

test("a detail refuses another pool, an unlisted version or run, conservation in another currency or total, shares without conservation and a malformed amount", () => {
  assert.throws(() => detailOf(clone(platformPublished) as Body, "shared-network"), /pool\.id/);
  const version = clone(platformPublished);
  (pool(version).version as Body).version = 9;
  assert.throws(() => detailOf(version as Body, "shared-platform"), /pool\.version\.version/);
  const unlisted = clone(platformPublished);
  run(unlisted).id = "other-run";
  assert.throws(() => detailOf(unlisted as Body, "shared-platform"), /pool\.run\.id/);
  const currency = clone(platformPublished);
  (run(currency).conservation as Body).currency = "EUR";
  assert.throws(() => detailOf(currency as Body, "shared-platform"), /conservation\.currency/);
  const total = clone(platformPublished);
  (run(total).conservation as Body).total = "4600.00";
  assert.throws(() => detailOf(total as Body, "shared-platform"), /conservation\.total/);
  const shares = clone(platformPublished);
  run(shares).shares = [];
  assert.throws(() => detailOf(shares as Body, "shared-platform"), /pool\.run\.shares/);
  const amount = clone(platformPublished);
  ((run(amount).shares as Body[])[0]).amount = "1e3";
  assert.throws(() => detailOf(amount as Body, "shared-platform"), /shares\[0\]\.amount/);
  assert.throws(() => detailOf(clone(platformPublished) as Body, "shared-platform", "another"), /pool\.run$/);
});

test("reads name the cursor, the version and the run only when asked", async () => {
  const paths: string[] = [];
  const reader: Reader = { read: async (path) => { paths.push(path); return path.startsWith("/shared-pools/") ? clone(platformPublished) as Body : clone(listBody) as Body; } };
  await loadPools(reader);
  await loadPools(reader, "shared-network");
  await loadPool(reader, "shared-platform", 1);
  await loadPool(reader, "shared-platform", 1, "chargeback-2026-10");
  assert.deepEqual(paths, ["/shared-pools", "/shared-pools?after=shared-network", "/shared-pools/shared-platform?version=1", "/shared-pools/shared-platform?version=1&run=chargeback-2026-10"]);
});

test("the detail captures the revision first; when the server names no run it reads the run most in need of attention", async () => {
  const order: string[] = [];
  const reader: Reader = { read: async (path) => { order.push(path); return clone(path.includes("run=") ? platformReview : platformLatest) as Body; } };
  const loaded = await loadPoolAt(reader, async () => { order.push("revision"); return "rev-7"; }, "shared-platform");
  assert.deepEqual(order, ["revision", "/shared-pools/shared-platform", "/shared-pools/shared-platform?version=2&run=chargeback-2026-10-r2"]);
  assert.deepEqual([loaded.revision, loaded.chosen, loaded.detail.run?.id], ["rev-7", true, "chargeback-2026-10-r2"]);
  const named: string[] = [];
  const direct: Reader = { read: async (path) => { named.push(path); return clone(platformPublished) as Body; } };
  const one = await loadPoolAt(direct, async () => "rev-8", "shared-platform", 1);
  assert.deepEqual([named, one.chosen], [["/shared-pools/shared-platform?version=1"], false]);
  await assert.rejects(loadPoolAt(direct, async () => "", "shared-platform"), (e: unknown) => e instanceof Malformed && e.where === "revision");
  const support = detailOf(clone(supportStaging) as Body, "shared-support").version;
  assert.equal(runToShow(support), "simulation-a");
});
