import assert from "node:assert/strict";
import test from "node:test";
import { AdminError } from "../../../../service/admin";
import { detailOf, Malformed } from "./api";
import { balanceOf, controlsOf, decimalDiff, decimalEqual, decimalSum, landingOf, poolHref, problemOf, publishFields, refusalCode, rolesOf, tabOf } from "./model";
import { licencesHeld, networkReview, platformPublished, platformReview, supportStaging, supportWithdrawn } from "./fixtures";

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));
const parsed = (b: unknown, id: string) => detailOf(clone(b) as Record<string, unknown>, id);

test("links carry the shell query and name the pool, version and run; a malformed link lands on the list", () => {
  assert.deepEqual(landingOf(new URLSearchParams("")), { kind: "list" });
  assert.deepEqual(landingOf(new URLSearchParams("pool=shared-platform")), { kind: "pool", id: "shared-platform", version: 0, run: "" });
  assert.deepEqual(landingOf(new URLSearchParams("pool=shared-platform&version=2&run=r-1")), { kind: "pool", id: "shared-platform", version: 2, run: "r-1" });
  assert.deepEqual(landingOf(new URLSearchParams("pool=a b")), { kind: "unknown" });
  assert.deepEqual(landingOf(new URLSearchParams("pool=p&version=0")), { kind: "unknown" });
  assert.deepEqual(landingOf(new URLSearchParams("pool=p&run=r")), { kind: "unknown" });
  const query = new URLSearchParams("lang=ko&service=api&view=pools&pool=x");
  assert.equal(poolHref(query, "shared-platform", 1, "chargeback-2026-10"), "#/allocations?lang=ko&service=api&view=pools&pool=shared-platform&version=1&run=chargeback-2026-10");
  assert.equal(poolHref(query), "#/allocations?lang=ko&service=api&view=pools");
  assert.equal(tabOf("comparison"), "comparison");
  assert.equal(tabOf("other"), "policies");
});

test("exact decimals add and compare across scales without floating point", () => {
  assert.equal(decimalSum(["3802.5", "697.5"]), "4500.0");
  assert.ok(decimalEqual("4500.0", "4500.00"));
  assert.ok(!decimalEqual("4500.01", "4500.00"));
  assert.equal(decimalSum(["0.1", "0.2"]), "0.3");
  assert.equal(decimalDiff("4499.99", "4500.00"), "-0.01");
  assert.equal(decimalDiff("100", "-5"), "105");
});

test("balance needs the server flag and the amounts to agree, and names every cause with its exact amount", () => {
  const ok = { currency: "USD", total: "4500.00", allocated: "3802.5", unallocated: "697.5", balanced: true, byBearer: { msp: "697.5", organization: "3622.5", unattributed: "180" } };
  assert.deepEqual(balanceOf(ok), { kind: "balanced" });
  assert.deepEqual(balanceOf({ ...ok, balanced: false }), { kind: "unbalanced", causes: [{ kind: "flag", agree: true }], serverSaid: false });
  assert.deepEqual(balanceOf({ ...ok, unallocated: "697.4" }), { kind: "unbalanced", causes: [{ kind: "parts", gap: "-0.10" }], serverSaid: true });
  assert.deepEqual(balanceOf({ ...ok, byBearer: { msp: "697.5", organization: "3622.5" } }), { kind: "unbalanced", causes: [{ kind: "bearers", sum: "4320.0" }], serverSaid: true });
  assert.deepEqual(balanceOf({ ...ok, unallocated: "697.4", byBearer: { msp: "697.5" }, balanced: false }), { kind: "unbalanced", causes: [{ kind: "parts", gap: "-0.10" }, { kind: "bearers", sum: "697.5" }, { kind: "flag", agree: false }], serverSaid: false });
});

test("version approval is refused to its opener and absent once approved", () => {
  const draft = parsed(supportStaging, "shared-support");
  assert.deepEqual(controlsOf(draft.version, draft.run, "sample-admin-3").approve, { allowed: false, reason: "you_opened" });
  assert.deepEqual(controlsOf(draft.version, draft.run, "sample-admin").approve, { allowed: true });
  assert.deepEqual(controlsOf(draft.version, draft.run, "").approve, { allowed: false, reason: "viewer_unknown" });
  const approved = parsed(platformPublished, "shared-platform");
  assert.equal(controlsOf(approved.version, approved.run, "sample-admin-3").approve, null);
});

test("review and publication of a chargeback are refused to the opener and the starter; publication waits for the review", () => {
  const d = parsed(platformReview, "shared-platform");
  assert.deepEqual(rolesOf(d.version, d.run, "sample-admin-3"), ["opener", "starter"]);
  const own = controlsOf(d.version, d.run, "sample-admin-3");
  assert.deepEqual([own.review, own.publish], [{ allowed: false, reason: "you_opened" }, { allowed: false, reason: "you_opened" }]);
  const other = controlsOf(d.version, d.run, "sample-admin-2");
  assert.deepEqual([other.review, other.publish, other.withdraw], [{ allowed: true }, { allowed: false, reason: "not_reviewed" }, { allowed: true }]);
  const net = parsed(networkReview, "shared-network");
  assert.deepEqual(controlsOf(net.version, net.run, "sample-admin-2").review, { allowed: false, reason: "you_opened" });
  const reviewed = clone(networkReview);
  (reviewed.pool.run.review as Record<string, unknown>).reviewer = "sample-admin";
  const r = parsed(reviewed, "shared-network");
  const after = controlsOf(r.version, r.run, "sample-admin");
  assert.deepEqual([after.review, after.publish], [null, { allowed: true }]);
});

test("a published run offers withdrawal only, blocked while shares are in use; a withdrawn run offers nothing", () => {
  const d = parsed(platformPublished, "shared-platform");
  const gates = controlsOf(d.version, d.run, "sample-admin-3");
  assert.deepEqual([gates.review, gates.publish, gates.settle, gates.withdraw], [null, null, null, { allowed: true }]);
  const used = clone(platformPublished);
  (used.pool.run.uses as unknown[]).push({ target: "demo-retail", consumer_kind: "charge", consumer_id: "c-1", sequence: 1, actor: "sample-admin", taken: "2026-12-13T00:00:00Z" });
  const u = parsed(used, "shared-platform");
  assert.deepEqual(controlsOf(u.version, u.run, "x").withdraw, { allowed: false, reason: "share_in_use" });
  const gone = parsed(supportWithdrawn, "shared-support");
  const none = controlsOf(gone.version, gone.run, "sample-admin");
  assert.deepEqual([none.publish, none.withdraw, none.settle], [null, null, null]);
});

test("a pending settlement is approved by someone other than its proposer", () => {
  const d = parsed(licencesHeld, "shared-licences");
  assert.deepEqual(controlsOf(d.version, d.run, "sample-admin").settle, { allowed: false, reason: "you_proposed_pending" });
  assert.deepEqual(controlsOf(d.version, d.run, "sample-admin-2").settle, { allowed: true });
  assert.equal(controlsOf(d.version, d.run, "sample-admin-2").publish, null);
});

test("publication of a chargeback names the reviewed digest and the same-period chargeback it replaces", () => {
  const d = parsed(platformReview, "shared-platform");
  assert.deepEqual(publishFields(d.version, d.run!), { version: "2", run: "chargeback-2026-10-r2", digest: d.run!.review!.digest, supersedes_version: "1", supersedes_run: "chargeback-2026-10" });
  const n = parsed(networkReview, "shared-network");
  assert.deepEqual(Object.keys(publishFields(n.version, n.run!)), ["version", "run", "digest"]);
  const s = parsed(supportStaging, "shared-support");
  assert.deepEqual(publishFields(s.version, s.run!), { version: "1", run: "simulation-a" });
});

test("read failures map to signed-out, denied, missing and failed; refusals expose the prerequisite reason", () => {
  assert.equal(problemOf(new AdminError("unauthenticated")).kind, "signed-out");
  assert.equal(problemOf(new AdminError("denied", [], 0, "", "permission_denied")).kind, "denied");
  assert.equal(problemOf(new AdminError("refused", [], 0, "", "unsupported_command")).kind, "missing");
  assert.deepEqual(problemOf(new Malformed("pool.id")), { kind: "failed", code: "invalid_response:pool.id" });
  assert.equal(refusalCode(new AdminError("refused", ["review_stale"], 0, "", "prerequisite_failed")), "review_stale");
  assert.equal(refusalCode(new AdminError("self", [], 0, "", "self_approval_denied")), "self_approval_denied");
  assert.equal(refusalCode(new Error("x")), "");
});
