import assert from "node:assert/strict";
import test from "node:test";
import {
  applicationDetailOf,
  applicationsOf,
  coverageScopes,
  effectiveRevision,
  holdsOf,
  loadTrace,
  pageLimit,
  ReadRefused,
  revisionsOf,
  sourceOf,
  validDecimal,
  type Reader,
} from "./api";
import { application, contractBody, contracts, fakeReader } from "./fixtures";

test("the contract read keeps every revision and component exactly as served, and refuses another contract's body", () => {
  const revisions = revisionsOf(contractBody, "sample-contract-01");
  assert.equal(revisions.length, 1);
  assert.deepEqual(revisions[0].components.map((c) => [c.id, c.billing]), [["cloud-usage", "platform"], ["managed-service", "not_billable"], ["support-plus", "not_billable"]]);
  assert.equal(revisions[0].approved_at, "2026-12-12T12:15:57.604210959Z");
  assert.throws(() => revisionsOf(contractBody, "sample-contract-02"));
  assert.throws(() => revisionsOf({ ...contractBody, read_only: false }, "sample-contract-01"));
  assert.throws(() => revisionsOf({ ...contractBody, schema: 2 }, "sample-contract-01"));
  const broken = structuredClone(contractBody);
  (broken.revisions[0].components[0] as Record<string, unknown>).billable = "yes";
  assert.throws(() => revisionsOf(broken, "sample-contract-01"));
});

test("application, coverage, holds and source reads keep decimal strings unchanged and reject malformed amounts", () => {
  const body = { schema: 1, read_only: true, scope: { contract: "sample-contract-01", component: "cloud-usage", instance: "main" }, applications: [application("app-1")], next: "app-1" };
  const got = applicationsOf(body);
  assert.equal(got.next, "app-1");
  assert.equal(got.rows[0].amount, "123.456");
  assert.equal(got.rows[0].reversals, null);
  assert.throws(() => applicationsOf({ ...body, applications: [application("app-1", { amount: 123.456 })] }));
  assert.throws(() => applicationsOf({ ...body, applications: [application("app-1", { amount: "1e3" })] }));
  assert.deepEqual(applicationsOf({ schema: 1, read_only: true, contract: "c", applications: [] }), { rows: [], next: "" });
  const detail = applicationDetailOf({ schema: 1, read_only: true, application: { ...application("app-1"), reversals: [{ id: "rev-1", application: "app-1", quantity: "1", amount: "12.3456", state: "effective", author: "a", approver: "b", digest: "d", written_at: "2026-12-02T00:00:00Z", approved_at: "2026-12-02T01:00:00Z" }] } }, "app-1");
  assert.equal(detail.reversals?.[0].amount, "12.3456");
  assert.throws(() => applicationDetailOf({ schema: 1, read_only: true, application: application("app-1") }, "app-1"));
  assert.throws(() => applicationDetailOf({ schema: 1, read_only: true, application: { ...application("app-2"), reversals: [] } }, "app-1"));
  const holds = holdsOf({ schema: 1, read_only: true, contract: "c", holds: [{ id: "h1", kind: "claim_conflict", state: "held", scope: { contract: "c", component: "x", instance: "main" }, start: "2026-11-01", end: "2026-12-01", applications: ["app-1"], reason: "already_claimed", count: 2 }] });
  assert.equal(holds.rows[0].count, 2);
  assert.deepEqual(holdsOf({ schema: 1, read_only: true, contract: "c", holds: [] }).rows, []);
  const source = sourceOf({ schema: 1, read_only: true, source: { source: "prepay-1", quantity: "100", amount: "500", currency: "USD", used_quantity: "10", used_amount: "123.456", remaining: [{ application: "app-1", scope: { contract: "c", component: "x", instance: "main" }, quantity: "0", amount: "0" }] } }, "prepay-1");
  assert.equal(source.used_amount, "123.456");
  assert.throws(() => sourceOf({ schema: 1, read_only: true, source: { source: "other", remaining: [] } }, "prepay-1"));
  for (const ok of ["0", "-1.5", "123.456", "1234.56789012"]) assert.equal(validDecimal(ok), true, ok);
  for (const bad of ["01", "1.", ".5", "1e3", "", " 1", "NaN"]) assert.equal(validDecimal(bad), false, bad);
});

test("the effective revision is the approved one in force today, and only billed components ask for coverage", () => {
  const revisions = revisionsOf(contractBody, "sample-contract-01");
  const pending = { ...revisions[0], number: 2, state: "pending" };
  const old = { ...revisions[0], number: 1, effective_to: "2026-06-01" };
  assert.equal(effectiveRevision([revisions[0], pending], "2026-12-12")?.number, 1);
  assert.equal(effectiveRevision([old, { ...revisions[0], number: 2, from: "2026-06-01" }], "2026-12-12")?.number, 2);
  assert.equal(effectiveRevision([{ ...revisions[0], state: "withdrawn" }], "2026-12-12")?.state, "withdrawn");
  assert.deepEqual(coverageScopes("sample-contract-01", revisions[0]), [{ contract: "sample-contract-01", component: "cloud-usage", instance: "main" }]);
  assert.deepEqual(coverageScopes("x", undefined), []);
});

test("loading the demo shape: approved scopes, a contract with no scope, coverage 404 as none applied, empty holds and externals", async () => {
  const calls: string[] = [];
  const reader = fakeReader(
    {
      "/claims/contracts/sample-contract-01": contractBody,
      "/claims/holds?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", holds: [] },
      "/claims/externals?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", applications: [] },
      "/claims/holds?contract=demo-contract-retail": { schema: 1, read_only: true, contract: "demo-contract-retail", holds: [] },
      "/claims/externals?contract=demo-contract-retail": { schema: 1, read_only: true, contract: "demo-contract-retail", applications: [] },
    },
    contracts([{ id: "demo-contract-retail", name: "Demo Retail Co. managed cloud (synthetic)", buyer: "demo-retail" }, { id: "sample-contract-01", name: "North managed cloud (sample)", buyer: "sample-le-north" }]),
    calls,
  );
  const trace = await loadTrace(reader, "2026-12-12");
  assert.equal(trace.contracts.length, 2);
  const [retail, north] = trace.contracts;
  assert.equal(retail.revisions.kind, "none");
  assert.deepEqual(retail.coverage, []);
  assert.equal(north.revisions.kind, "ok");
  assert.equal(north.coverage.length, 1);
  assert.equal(north.coverage[0].read.kind, "none");
  assert.equal(north.contract.buyerName, "North Trading (sample)");
  assert.deepEqual(north.holds, { kind: "ok", value: [] });
  assert.deepEqual(trace.details, []);
  assert.deepEqual(trace.sources, []);
  assert.ok(calls.includes("/claims/coverage?contract=sample-contract-01&component=cloud-usage&instance=main"));
  assert.equal(calls.filter((c) => c.includes("managed-service")).length, 0);
});

test("applied coverage pulls application details for reversals and the sources it draws on; failures stay per read", async () => {
  const coverage = "/claims/coverage?contract=sample-contract-01&component=cloud-usage&instance=main";
  const reader = fakeReader(
    {
      "/claims/contracts/sample-contract-01": contractBody,
      [coverage]: { schema: 1, read_only: true, scope: {}, applications: [application("app-1"), application("app-2", { source: "" , mode: "interval" })] },
      "/claims/applications/app-1": { schema: 1, read_only: true, application: { ...application("app-1"), reversals: [] } },
      "/claims/applications/app-2": Object.assign(new Error("busy"), { failure: "busy", code: "dependency_unavailable" }),
      "/claims/sources/prepay-1": { schema: 1, read_only: true, source: { source: "prepay-1", quantity: "100", amount: "500", currency: "USD", used_quantity: "10", used_amount: "123.456", remaining: [] } },
      "/claims/holds?contract=sample-contract-01": Object.assign(new Error("busy"), { failure: "busy", code: "dependency_unavailable" }),
      "/claims/externals?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", applications: [] },
    },
    contracts([{ id: "sample-contract-01", name: "North managed cloud (sample)", buyer: "sample-le-north" }]),
  );
  const trace = await loadTrace(reader, "2026-12-12");
  assert.equal(trace.contracts[0].coverage[0].read.kind, "ok");
  assert.deepEqual(trace.details.map((d) => [d.id, d.read.kind]), [["app-1", "ok"], ["app-2", "failed"]]);
  assert.deepEqual(trace.sources.map((s) => [s.id, s.read.kind]), [["prepay-1", "ok"]]);
  assert.deepEqual(trace.contracts[0].holds, { kind: "failed", code: "dependency_unavailable" });
});

test("a refused session or permission stops the whole trace instead of showing a partial one", async () => {
  const signedOut = Object.assign(new Error("unauthenticated"), { failure: "unauthenticated", code: "unauthenticated" });
  const denied = Object.assign(new Error("denied"), { failure: "denied", code: "permission_denied" });
  const list = contracts([{ id: "sample-contract-01", name: "North", buyer: "sample-le-north" }]);
  await assert.rejects(loadTrace(fakeReader({ "/claims/contracts/sample-contract-01": denied }, list), "2026-12-12"), (e) => e instanceof ReadRefused && e.failure === "denied");
  await assert.rejects(loadTrace(fakeReader({ "/claims/contracts/sample-contract-01": signedOut }, list), "2026-12-12"), (e) => e instanceof ReadRefused && e.failure === "unauthenticated");
  const failing: Reader = { ...fakeReader({}, list), contracts: async () => { throw Object.assign(new Error("busy"), { failure: "busy", code: "dependency_unavailable" }); } };
  await assert.rejects(loadTrace(failing, "2026-12-12"), (e) => (e as { code?: string }).code === "dependency_unavailable");
});

test("paged reads follow next with after and stop at the page limit, saying more may exist", async () => {
  const base = "/claims/coverage?contract=sample-contract-01&component=cloud-usage&instance=main";
  const routes: Record<string, unknown> = {
    "/claims/contracts/sample-contract-01": contractBody,
    "/claims/holds?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", holds: [] },
    "/claims/externals?contract=sample-contract-01": { schema: 1, read_only: true, contract: "sample-contract-01", applications: [] },
  };
  for (let i = 0; i < pageLimit + 1; i++) {
    routes[i === 0 ? base : `${base}&after=p${i - 1}`] = { schema: 1, read_only: true, scope: {}, applications: [application(`p${i}`, { source: "" })], next: `p${i}` };
  }
  const trace = await loadTrace(fakeReader(routes, contracts([{ id: "sample-contract-01", name: "North", buyer: "sample-le-north" }])), "2026-12-12");
  const cov = trace.contracts[0].coverage[0];
  assert.equal(cov.read.kind === "ok" && cov.read.value.length, pageLimit);
  assert.equal(cov.more, true);
});
