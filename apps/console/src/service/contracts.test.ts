import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError, adminClient } from "./admin";
import { actionKeys, contractDetailOf, contractsPageOf, policyPageOf } from "./contracts";

function fake(status: number, body: unknown) {
  const calls: string[] = [];
  const f = (async (url: string) => {
    calls.push(url);
    return new Response(JSON.stringify(body), { status });
  }) as unknown as typeof fetch;
  return { f, calls };
}

test("contracts list parses rows and keeps missing numbers as null", async () => {
  const r = fake(200, {
    revision: "r9",
    on: "2026-11-16",
    today: "2026-11-16",
    impact: { money: "not_computed", proration: "" },
    contracts: [{ id: "c1", state: "active", lifecycle_revision: 2, sequence: 3, open_gaps: 0, start: "2026-01-01" }, null, { id: "c2", open_gaps: "1", lifecycle_revision: null }, [1]],
  });
  const got = await adminClient("t", r.f).contracts({ on: "2026-11-16" });
  assert.equal(r.calls[0], "/api/v1/contracts?on=2026-11-16");
  assert.equal(got.revision, "r9");
  assert.deepEqual(got.impact, { money: "not_computed", proration: "unknown", publication: "unknown", erp: "unknown", final_amount_decision: "unknown" });
  assert.equal(got.contracts.length, 2);
  assert.deepEqual([got.next, got.count, got.buyers, got.scan_stopped, got.scan_budget], ["", null, null, false, 0], "missing paging fields read as no more and unknown");
  assert.deepEqual([got.contracts[0].lifecycle_revision, got.contracts[0].sequence, got.contracts[0].open_gaps], [2, 3, 0]);
  assert.deepEqual([got.contracts[1].open_gaps, got.contracts[1].lifecycle_revision, got.contracts[1].sequence, got.contracts[1].end], [null, null, null, ""]);
  const bare = await adminClient("t", fake(200, {}).f).contracts();
  assert.deepEqual(bare.contracts, []);
  assert.equal(contractsPageOf({ contracts: "x" }).contracts.length, 0);
});

test("contract detail parses every part and fails hints closed", async () => {
  const body = {
    revision: "r4",
    today: "2026-11-16",
    from: "2026-11-01",
    until: "2026-12-01",
    contract: { id: "c1", name: "C1" },
    terms: [{ revision: 1, customer: "le", seller: "", path: "direct", components: [{ id: "x", kind: "provider_charge", seller_billable: false }, { id: "y" }, null] }],
    events: [{ id: "e1", kind: "start", from: "2026-01-01", revision: 1, withdraw_blocked: "not_withdrawable", cancel_required: false }, { id: "e2", kind: "end" }],
    segments: [{ from: "2026-11-01", until: "2026-12-01", days: 30, state: "active", revision: 0 }, { from: "a" }],
    reopenings: 1,
    evidence: [{ sequence: 2, write: "cw-1", kind: "missing", resolves: ["a", 3], resolved: "yes" }],
    records: [{ sequence: 1, at: "2026-11-16T09:00:00Z", added: ["e1"], withdrawn: null, actor: "seed" }],
    actions: {
      "contract.suspend": { allowed: true, blocked: "", earliest: "2026-11-16" },
      "contract.resume": { allowed: false, blocked: "not_suspended" },
      "contract.renew": { allowed: false, blocked: "" },
      "contract.end": { allowed: true, blocked: "ended", earliest: "2026-11-16" },
    },
  };
  const r = fake(200, body);
  const got = await adminClient("t", r.f).contract("c 1", "2026-11-01", "2026-12-01");
  assert.equal(r.calls[0], "/api/v1/contracts/c%201?from=2026-11-01&until=2026-12-01");
  assert.notEqual(got, "missing");
  if (got === "missing") return;
  assert.equal(got.terms[0].components.length, 2);
  assert.deepEqual(got.terms[0].components[1], { id: "y", kind: "", provider_payment_responsible: "", seller_billable: null });
  assert.equal(got.terms[0].components[0].seller_billable, false);
  assert.deepEqual(got.events[1], { id: "e2", kind: "end", from: "", revision: null, withdraw_blocked: "missing", cancel_required: false });
  assert.deepEqual([got.segments[0].days, got.segments[0].revision, got.segments[1].days], [30, 0, null]);
  assert.deepEqual([got.evidence[0].resolves, got.evidence[0].resolved], [["a"], false]);
  assert.deepEqual([got.records[0].withdrawn, got.records[0].actor_login, got.reopenings, got.earlier_records], [[], "", 1, null]);
  assert.deepEqual(got.actions["contract.suspend"], { allowed: true, blocked: "", earliest: "2026-11-16" });
  assert.deepEqual(got.actions["contract.resume"], { allowed: false, blocked: "not_suspended", earliest: "" });
  assert.equal(got.actions["contract.renew"].blocked, "unknown");
  assert.deepEqual(got.actions["contract.end"], { allowed: false, blocked: "ended", earliest: "" });
  assert.deepEqual(got.actions["contract.reopen"], { allowed: false, blocked: "missing", earliest: "" });
  assert.equal(Object.keys(got.actions).length, actionKeys.length);
  const empty = contractDetailOf({});
  assert.deepEqual([empty.terms, empty.events, empty.contract.id, empty.reopenings], [[], [], "", null]);
  const q = fake(200, body);
  await adminClient("t", q.f).contract("c1");
  assert.equal(q.calls[0], "/api/v1/contracts/c1");
});

test("an unknown contract read is missing; other failures still throw", async () => {
  assert.equal(await adminClient("t", fake(404, { code: "unsupported_command" }).f).contract("nope"), "missing");
  await assert.rejects(adminClient("t", fake(404, {}).f).contract("x"), (e: AdminError) => e.failure === "unavailable" && e.code === "");
  await assert.rejects(adminClient("t", fake(403, { code: "permission_denied" }).f).contract("x"), (e: AdminError) => e.failure === "denied" && e.code === "permission_denied");
  await assert.rejects(adminClient("t", fake(500, { code: "internal_error" }).f).contracts(), (e: AdminError) => e.failure === "unavailable" && e.code === "internal_error");
});

test("contract commands post the envelope and a resend reuses the attempt identity", async () => {
  const bodies: Record<string, unknown>[] = [];
  const urls: string[] = [];
  const f = (async (url: string, init: RequestInit) => {
    urls.push(url);
    bodies.push(JSON.parse(String(init.body)));
    return new Response(JSON.stringify({ code: "dependency_unavailable" }), { status: 503 });
  }) as unknown as typeof fetch;
  const api = adminClient("t", f);
  const tried = { request: "req-a", key: "key-a" };
  await assert.rejects(api.command("contract.suspend", "sample-contract-01", "r7", "why", { from: "2026-12-01" }, tried), (e: AdminError) => e.failure === "busy");
  await assert.rejects(api.command("contract.suspend", "sample-contract-01", "r7", "why", { from: "2026-12-01" }, tried), (e: AdminError) => e.failure === "busy");
  assert.equal(urls[0], "/api/v1/commands/contract.suspend");
  assert.deepEqual(bodies[0], { request_id: "req-a", target_id: "sample-contract-01", idempotency_key: "key-a", expected_revision: "r7", rationale: "why", body: { from: "2026-12-01" } });
  assert.deepEqual(bodies[1], bodies[0]);
  const ok = (async () => new Response(JSON.stringify({ business_state: "pending_final", fields: { write: "cw-1", sequence: 4 } }), { status: 200 })) as unknown as typeof fetch;
  const out = await adminClient("t", ok).command("contract.evidence", "c3", "r8", "why", { kind: "secured", reference: "x", covered_until: "2026-10-01" }, tried);
  assert.deepEqual({ state: out.state, fields: out.fields }, { state: "pending_final", fields: { write: "cw-1", sequence: "4" } });
});

test("the contracts read sends the filters and the cursor and reads the paging fields", async () => {
  const r = fake(200, { revision: "r9", contracts: [], next: "abcd.c9", count: { value: 12, certainty: "lower_bound" }, buyers: ["le-1", 3, ""], scan_stopped: true, scan_budget: 100 });
  const got = await adminClient("t", r.f).contracts({ on: "2026-11-16", state: "active", buyer: "le-1", after: "abcd.c3", limit: 50 });
  assert.equal(r.calls[0], "/api/v1/contracts?on=2026-11-16&state=active&buyer=le-1&after=abcd.c3&limit=50");
  assert.deepEqual([got.next, got.count, got.buyers, got.scan_stopped, got.scan_budget], ["abcd.c9", { value: 12, certainty: "lower_bound" }, ["le-1"], true, 100]);
});

test("contract detail reads the reader's rights and the proposals and fails both closed", () => {
  const got = contractDetailOf({
    viewer_rights: { operate_contract_lifecycle: true, approve_contract_changes: 1, record_contract_evidence: false },
    proposals: [{ kind: "settle", state: "proposed", digest: "d", proposer: "u1", proposer_login: "a@x", viewer_may_approve: true, viewer_may_withdraw: "yes",
      settle: { contract_sequence: 3, as_of: "2026-11-30" } }, null, { kind: "policy", settle: [1] }],
  });
  assert.deepEqual(got.viewer_rights, { operate_contract_lifecycle: true });
  assert.equal(got.proposals.length, 2);
  assert.deepEqual(got.proposals[0], { kind: "settle", state: "proposed", digest: "d", proposer: "u1", proposer_login: "a@x", viewer_may_approve: true,
    viewer_may_withdraw: false, terms: { revision: null, customer: "", seller: "", path: "", previous_revision: null, previous_seller: "", previous_path: "", components: [] },
    start: null, change: null, policy: null, settle: { contract_sequence: 3, as_of: "2026-11-30" } });
  assert.equal(got.proposals[1].settle, null);
  const empty = contractDetailOf({});
  assert.deepEqual([empty.viewer_rights, empty.proposals], [{}, []]);
});

test("contract detail reads the step 9 members and fails each closed", () => {
  const got = contractDetailOf({
    contract: { id: "c1", voided: true }, term_end: "2027-06-01", binding: { state: "broken", rule: "invoice_parties" },
    actions: { "contract.end": { allowed: true, blocked: "", earliest: "2026-12-01", hint: "end_or_extend_needed" }, "contract.settle": { allowed: false, blocked: "grace_period", grace_until: "2027-01-30" },
      "contract.void": { allowed: true, blocked: "" } },
    evidence: [{ kind: "secured", reference_standing: "not_held", coverage: "not_checked" }, { kind: "missing", owner_standing: "lost", follow_up_standing: "unverified" }],
    proposals: [{ kind: "change", state: "proposed", digest: "d1", change: { contract_sequence: 4, from: "2026-12-07", revision: 2, term_end: "", event_kind: "change" },
      terms: { revision: 2, previous_revision: 1, components: [{ id: "x", kind: "provider_charge", change: "gained", proposed: true }, "bad"] } },
    { kind: "policy", state: "proposed", digest: "d2", policy: { contract_sequence: 4, policy: { from: "2027-01-01", billing_cycle: "quarterly", grace_days: 30 } } }],
  });
  assert.deepEqual([got.contract.voided, got.term_end, got.binding], [true, "2027-06-01", { state: "broken", rule: "invoice_parties" }]);
  assert.deepEqual(got.actions["contract.end"], { allowed: true, blocked: "", earliest: "2026-12-01", hint: "end_or_extend_needed" });
  assert.deepEqual(got.actions["contract.settle"], { allowed: false, blocked: "grace_period", earliest: "", grace_until: "2027-01-30" });
  assert.equal(got.actions["contract.void"].allowed, true);
  assert.deepEqual([got.evidence[0].reference_standing, got.evidence[0].coverage, got.evidence[1].owner_standing, got.evidence[1].follow_up_standing], ["not_held", "not_checked", "lost", "unverified"]);
  assert.deepEqual(got.proposals[0].change, { contract_sequence: 4, from: "2026-12-07", revision: 2, term_end: "", event_kind: "change" });
  assert.deepEqual([got.proposals[0].terms.previous_revision, got.proposals[0].terms.components.length, got.proposals[0].terms.components[0].change], [1, 1, "gained"]);
  assert.deepEqual(got.proposals[1].policy, { contract_sequence: 4, policy: { from: "2027-01-01", day_basis: "", suspended: "", remainder: "", grace_days: 30, billing_cycle: "quarterly" } });
  const empty = contractDetailOf({ binding: { state: "maybe" } });
  assert.deepEqual([empty.contract.voided, empty.term_end, empty.binding.state], [null, "", "unknown"], "an absent voided flag is unknown, never false");
});

test("the policy read sends no extra parameter and reads the versions", async () => {
  const r = fake(200, { revision: "r3", contract: "c1", today: "2026-11-16", at: "2026-11-16", contract_sequence: 2, voided: false, count: 2, next: "abcdabcdabcdabcd.1",
    in_force: { from: "", billing_cycle: "monthly", in_force: true }, versions: [{ from: "", until: "2027-01-01", billing_cycle: "monthly", grace_days: 60, in_force: true }, null] });
  const got = await adminClient("t", r.f).contractPolicy("c 1");
  assert.equal(r.calls[0], "/api/v1/contracts/c%201/policy");
  assert.deepEqual([got !== "missing" && got.versions.length, got !== "missing" && got.versions[0].until, got !== "missing" && got.in_force?.in_force, got !== "missing" && got.next], [1, "2027-01-01", true, "abcdabcdabcdabcd.1"]);
  await adminClient("t", r.f).contractPolicy("c1", "abcdabcdabcdabcd.1");
  assert.equal(r.calls[1], "/api/v1/contracts/c1/policy?after=abcdabcdabcdabcd.1", "only after, never at or limit");
  const missing = fake(404, { code: "unsupported_command" });
  assert.equal(await adminClient("t", missing.f).contractPolicy("gone"), "missing");
  assert.deepEqual(policyPageOf({}).in_force, null);
  const conflict = fake(409, { code: "revision_conflict", fields: ["after"] });
  await assert.rejects(adminClient("t", conflict.f).contractPolicy("c1", "x.1"), (e: unknown) => e instanceof AdminError && e.code === "revision_conflict" && e.fields.includes("after"));
});
