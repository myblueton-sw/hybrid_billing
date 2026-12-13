import assert from "node:assert/strict";
import test from "node:test";
import { AdminError } from "../../../../service/admin";
import { detailOf, Malformed } from "./api";
import { assetGate, bearerOrder, carriedQuery, controlsOf, decimalSum, finerThan, inclusions, kindOrder, landingOf, periodText, poolHref, problemOf, refusalCode, retentionProblem, stamp, tabOf } from "./model";
import { busanBlocked, daejeonWithdrawn, seoulApproved, seoulDraft } from "./fixtures";

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));
const detail = (body: unknown, id: string) => detailOf(clone(body) as Record<string, unknown>, id);

test("the route opens the list, a pool, or a pool version; a malformed link falls back to the list", () => {
  assert.deepEqual(landingOf(new URLSearchParams("")), { kind: "list" });
  assert.deepEqual(landingOf(new URLSearchParams("pool=dc-seoul")), { kind: "pool", id: "dc-seoul", version: 0 });
  assert.deepEqual(landingOf(new URLSearchParams("pool=dc-seoul&version=2")), { kind: "pool", id: "dc-seoul", version: 2 });
  for (const q of ["pool=dc%20seoul", "pool=", "pool=dc-seoul&version=0", "pool=dc-seoul&version=01", "pool=dc-seoul&version=x"]) assert.deepEqual(landingOf(new URLSearchParams(q)), { kind: "unknown" }, q);
  assert.deepEqual(["summary", "costs", "products", "approvals", "", "other"].map(tabOf), ["summary", "costs", "products", "approvals", "summary", "summary"]);
});

test("links keep language, service mode and tab and replace the pool and version", () => {
  const query = carriedQuery(new URLSearchParams("lang=ko&service=api&view=costs&pool=old&version=3&focus-period=2026-10"));
  assert.equal(query.toString(), "lang=ko&service=api&view=costs");
  assert.equal(poolHref(query, "dc-seoul"), "#/cost-pools?lang=ko&service=api&view=costs&pool=dc-seoul");
  assert.equal(poolHref(query, "dc-seoul", 1), "#/cost-pools?lang=ko&service=api&view=costs&pool=dc-seoul&version=1");
  assert.equal(poolHref(new URLSearchParams()), "#/cost-pools");
});

test("a whole calendar month reads as the month; any other period shows both ends with the end excluded", () => {
  assert.deepEqual(periodText("2026-10-01T00:00:00Z", "2026-11-01T00:00:00Z"), { month: "2026-10" });
  assert.deepEqual(periodText("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z"), { month: "2026-12" });
  assert.deepEqual(periodText("2026-10-01T00:00:00Z", "2026-12-01T00:00:00Z"), { from: "2026-10-01", to: "2026-12-01" });
  assert.deepEqual(periodText("2026-10-15T06:30:00Z", "2026-11-01T00:00:00Z"), { from: "2026-10-15 06:30 UTC", to: "2026-11-01" });
  assert.equal(stamp("2026-12-13T15:46:25.673475333Z"), "2026-12-13 15:46 UTC");
  assert.equal(stamp(""), "—");
});

test("four-eyes: the opener and every writer are refused approval with a reason; another administrator may approve a ready draft", () => {
  const draft = detail(seoulDraft, "dc-seoul").version;
  assert.deepEqual(controlsOf(draft, "sample-admin"), { approve: { allowed: false, reason: "you_opened" }, withdraw: { allowed: true }, involved: "opener" });
  const written = { ...draft, opener: "someone-else", writers: ["sample-admin-3"] };
  assert.deepEqual(controlsOf(written, "sample-admin-3").approve, { allowed: false, reason: "you_wrote" });
  assert.deepEqual(controlsOf(draft, "sample-admin-2"), { approve: { allowed: true }, withdraw: { allowed: true }, involved: "" });
  assert.deepEqual(controlsOf(draft, "").approve, { allowed: false, reason: "viewer_unknown" });
});

test("a blocked draft cannot be approved by anyone; approved versions only withdraw; a withdrawn version has no action; shares in use block withdrawal", () => {
  const blocked = detail(busanBlocked, "dc-busan").version;
  assert.deepEqual(controlsOf(blocked, "sample-admin-2").approve, { allowed: false, reason: "not_ready" });
  assert.deepEqual(controlsOf(blocked, "sample-admin").approve, { allowed: false, reason: "you_opened" });
  const approved = detail(seoulApproved, "dc-seoul").version;
  assert.deepEqual(controlsOf(approved, "sample-admin-2"), { approve: null, withdraw: { allowed: true }, involved: "" });
  const used = { ...approved, uses: [{ target: "demo-retail", consumerKind: "charge_basis", consumerId: "c-1", sequence: 1, actor: "x", taken: "2026-12-13T00:00:00Z" }] };
  assert.deepEqual(controlsOf(used, "sample-admin-2").withdraw, { allowed: false, reason: "share_in_use" });
  const gone = detail(daejeonWithdrawn, "dc-daejeon").version;
  assert.deepEqual(controlsOf(gone, "sample-admin-2"), { approve: null, withdraw: null, involved: "" });
});

test("an asset revision waiting for approval cannot be approved by its author", () => {
  const [pending] = detail(busanBlocked, "dc-busan").registered;
  assert.deepEqual(assetGate(pending, "sample-admin"), { allowed: false, reason: "you_registered" });
  assert.deepEqual(assetGate(pending, "sample-admin-2"), { allowed: true });
  assert.deepEqual(assetGate(pending, ""), { allowed: false, reason: "viewer_unknown" });
  assert.equal(assetGate(detail(seoulApproved, "dc-seoul").registered[0], "sample-admin-2"), null);
});

test("the document must be kept at least the final retention days after the period end", () => {
  const end = "2026-11-01T00:00:00Z";
  assert.equal(retentionProblem("2027-11-01T00:00:00Z", end, "365"), "");
  assert.equal(retentionProblem("2027-10-31T23:59:00Z", end, "365"), "short");
  assert.equal(retentionProblem("2027-10-31T23:59:00Z", end, "x"), "");
  assert.equal(retentionProblem("not a date", end, "10"), "");
});

test("included items list what they are included in and whether it exists in the version; bearers and kinds keep a stable order", () => {
  assert.deepEqual(inclusions(detail(seoulApproved, "dc-seoul")), [{ item: "ops-in-fac", kind: "operations", amount: "5000", into: "fac-1", known: true }]);
  assert.deepEqual(bearerOrder(["unattributed", "zeta", "msp", "organization"]), ["organization", "msp", "unattributed", "zeta"]);
  assert.deepEqual(kindOrder(["power", "operations", "depreciation"]), ["depreciation", "power", "operations"]);
});

test("read failures map to signed out, denied, missing or failed with a reference; refusals read their reason", () => {
  assert.deepEqual(problemOf(new AdminError("unauthenticated")), { kind: "signed-out" });
  assert.equal(problemOf(new AdminError("denied", [], 0, "", "permission_denied")).kind, "denied");
  assert.deepEqual(problemOf(new AdminError("refused", [], 0, "", "unsupported_command")), { kind: "missing" });
  assert.deepEqual(problemOf(new Malformed("pools[0].total")), { kind: "failed", code: "invalid_response:pools[0].total" });
  assert.deepEqual(problemOf(new Error("x")), { kind: "failed", code: "unavailable" });
  assert.equal(refusalCode(new AdminError("refused", ["document_retention_short"], 0, "", "prerequisite_failed")), "document_retention_short");
  assert.equal(refusalCode(new AdminError("self", [], 0, "", "self_approval_denied")), "self_approval_denied");
  assert.equal(refusalCode(new Error("x")), "");
});

test("the exact sum keeps the largest scale of its inputs, trailing zeros included, and handles negatives, zero and large integers", () => {
  assert.equal(decimalSum(["0.05", "0.05"]), "0.10");
  assert.equal(decimalSum(["100.50", "1"]), "101.50");
  assert.equal(decimalSum(["1.5", "0.25", "2"]), "3.75");
  assert.equal(decimalSum(["-1.25", "0.5"]), "-0.75");
  assert.equal(decimalSum(["-3", "1"]), "-2");
  assert.equal(decimalSum(["0", "0.00"]), "0.00");
  assert.equal(decimalSum([]), "0");
  assert.equal(decimalSum(["123456789012345678901234567890", "1"]), "123456789012345678901234567891");
});

test("an amount is marked like the server does: when its scale is finer than the rounding unit's scale", () => {
  assert.equal(finerThan("100.50", "0.1"), true);
  assert.equal(finerThan(decimalSum(["0.05", "0.05"]), "0.1"), true);
  assert.equal(finerThan("100.5", "0.1"), false);
  assert.equal(finerThan("9000.5", "1"), true);
  assert.equal(finerThan("-0.25", "0.01"), false);
  assert.equal(finerThan("-0.255", "0.01"), true);
  assert.equal(finerThan("0", "1"), false);
  assert.equal(finerThan("123456789012345678901234567890", "1"), false);
});
