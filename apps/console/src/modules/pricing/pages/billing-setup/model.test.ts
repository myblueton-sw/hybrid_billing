import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { detailOf, kinds, pricingReads, summaryOf, type Summary } from "./api";
import { b, members, problemText } from "./copy";
import { example } from "./examples";
import { canApprove, commandOf, dayProblem, jsonPosition, linkableRuns, periodStartOf, preparedOf, proposeValues, refusalOf, specFrom, specProblem, suggestedId, type Refusal, type RunRow } from "./model";

const err = (code: string, fields: string[] = []) => new AdminError("invalid", fields, 0, "", code, "req-1");
const digest = "a".repeat(64);
const row = (over: Record<string, unknown> = {}) => ({ id: "p1", kind: "policy", family: "fam", version: 2, state: "pending", from: "2026-12-01", to: "2027-12-01", digest, proposed_by: "maker", proposed_at: "2026-12-01T00:00:00Z", ...over });
const summary = (over: Record<string, unknown> = {}): Summary => summaryOf(row(over));

test("every pricing refusal code maps to a next action in en, ko and ar", () => {
  const cases: [string, string[], Refusal][] = [
    ["invalid_request", [], "invalid"], ["invalid_request", ["inclusion_overlap"], "overlap"], ["evidence_stale", [], "stale"], ["permission_denied", [], "denied"],
    ["self_approval_denied", [], "self"], ["prerequisite_failed", [], "prerequisite"], ["prerequisite_failed", ["source_currency_mixed"], "mixed"], ["dependency_unavailable", [], "busy"], ["revision_conflict", [], "conflict"], ["unsupported_capability", [], "unsupported"],
  ];
  for (const [code, fields, want] of cases) {
    assert.equal(refusalOf(err(code, fields)), want, code);
    const texts = (["en", "ko", "ar"] as const).map((l) => b.refusal(l, want));
    assert.equal(new Set(texts).size, 3, want);
    assert.ok(texts.every((s) => s.length > 30), want);
  }
  assert.equal(refusalOf(new Error("x")), "");
  assert.equal(refusalOf(err("rate_limited")), "");
});

test("a mixed-currency refusal on propose or approve names the cause and the next step", () => {
  assert.equal(refusalOf(err("prerequisite_failed", ["source_currency_mixed"])), "mixed");
  assert.match(b.refusal("en", "mixed"), /more than one currency/);
  assert.match(b.refusal("en", "mixed"), /Next: give each source currency its own pricing scope/);
  assert.notEqual(b.refusal("en", "mixed"), b.refusal("en", "prerequisite"));
});

test("charge link refusals explain the link-specific cause", () => {
  for (const key of ["stale", "prerequisite", "conflict"]) {
    assert.notEqual(b.linkRefusal("en", key), b.refusal("en", key), key);
    assert.ok(b.linkRefusal("ar", key).length > 30, key);
  }
  assert.equal(b.linkRefusal("ko", "denied"), b.refusal("ko", "denied"));
});

test("the specification is checked as one JSON object within 4096 bytes", () => {
  assert.equal(specProblem("  ").kind, "missing");
  assert.equal(specProblem("[1]").kind, "json");
  assert.equal(specProblem("{bad").kind, "json");
  assert.equal(specProblem(`{"a":"${"가".repeat(1400)}"}`).kind, "long");
  assert.equal(specProblem('{"Policy":{"Rules":[{"Rate":"0.20"}]}}').kind, "");
});

test("a JSON error names its line and column", () => {
  assert.deepEqual(jsonPosition("Unexpected token } in JSON at position 9", '{\n  "a": }'), { line: 2, column: 8 });
  assert.deepEqual(jsonPosition("Expected property name at position 3 (line 2 column 1)", "x"), { line: 2, column: 1 });
  assert.deepEqual(jsonPosition("JSON Parse error", "x"), { line: 0, column: 0 });
  const p = specProblem('{\n  "a": 1,\n}');
  assert.equal(p.kind, "json");
  assert.ok(p.line >= 2, String(p.line));
  for (const l of ["en", "ko", "ar"] as const) assert.match(problemText(l, p) ?? "", new RegExp(`${p.line}.*${p.column}`));
  assert.equal(problemText("en", { kind: "json", line: 0, column: 0 }), b.specJson("en"));
});

test("a policy without a capitalised UTC From is refused before sending", () => {
  assert.equal(specProblem('{"from":"2026-10-01T00:00:00Z"}', "policy").kind, "from");
  assert.equal(specProblem('{"From":"2026-10-01"}', "policy").kind, "from");
  assert.equal(specProblem('{"From":"2026-10-01T00:00:00+09:00"}', "policy").kind, "from");
  assert.equal(specProblem('{"From":"2026-02-30T00:00:00Z"}', "policy").kind, "from");
  assert.equal(specProblem('{"From":"2026-10-01T00:00:00Z"}', "policy").kind, "");
  assert.equal(specProblem("{}", "template").kind, "");
  for (const l of ["en", "ko", "ar"] as const) assert.match(b.specFrom(l), /"From"/);
});

test("examples follow the server test fixtures and pass the local checks", () => {
  const policy = JSON.parse(example("policy", "ws-1"));
  assert.equal(policy.Scope.Workspace, "ws-1");
  assert.equal(policy.Scope.Contract, "sample-contract-01");
  assert.deepEqual([policy.From, policy.To, policy.Policy.ID, policy.Policy.Quantum, policy.Profile.ID, policy.Limits.Lines], ["2027-01-01T00:00:00Z", "2027-04-01T00:00:00Z", "http-policy", "0.01", "synthetic-charge", 1000]);
  const template = JSON.parse(example("template", "ws-1"));
  assert.deepEqual([template.Scope.Customer, template.To, template.Policy.Rules[0].ID], ["", "2027-10-01T00:00:00Z", "template-default"]);
  const binding = JSON.parse(example("binding", "ws-1"));
  assert.deepEqual([binding.source_version, binding.fields, binding.classes], ["synthetic-source-v1", { class: "class" }, { compute: "csp_usage" }]);
  for (const k of kinds) assert.equal(specProblem(example(k, "ws-1"), k).kind, "", k);
  for (const k of kinds) for (const l of ["en", "ko", "ar"] as const) assert.ok(members(l, k).length >= 5, `${k} ${l}`);
  assert.ok(members("en", "policy").some(([n, d]) => n === "From, To" && d.includes('"From", not "from"')));
});

test("only counted runs of the binding's provider and source version are offered, with the period prefilled", () => {
  const run = (over: Partial<RunRow>): RunRow => ({ run: "r", provider: "p", source_version: "v", period: "2026-12", scope: "acct", counted: true, evicted: false, ...over });
  const rows = [run({ run: "a" }), run({ run: "b", provider: "q" }), run({ run: "c", source_version: "w" }), run({ run: "d", counted: false }), run({ run: "e", evicted: true })];
  assert.deepEqual(linkableRuns(rows, "p", "v").map((r) => r.run), ["a"]);
  assert.equal(periodStartOf("2026-12"), "2026-12-01");
  assert.equal(periodStartOf("2026-13"), "");
  assert.equal(periodStartOf("2026-12-05"), "");
});

test("command ids follow the record kind", () => {
  assert.deepEqual(kinds.map((k) => commandOf(k, "prepare")), ["pricing_template.prepare", "pricing_policy.prepare", "charge_binding.prepare"]);
  assert.equal(commandOf("binding", "approve"), "charge_binding.approve");
});

test("a prepared policy carries its target evidence and start date into propose", () => {
  const spec = '{"From":"2026-12-01T00:00:00Z","Policy":{}}';
  assert.equal(specFrom(spec), "2026-12-01");
  assert.equal(specFrom("{}"), "");
  assert.equal(preparedOf("policy", "p2", "{}", { policy: "p2", preparation_digest: digest, contract_revision: "3", billing_revision: "4", target_fingerprint: "f" }), null);
  const fields = { mode: "synthetic", policy: "p2", preparation_digest: digest, contract_revision: "3", billing_revision: "4", target_fingerprint: "f".repeat(64) };
  const p = preparedOf("policy", "p2", spec, fields);
  assert.ok(p);
  assert.equal(preparedOf("policy", "other", spec, fields), null);
  assert.equal(preparedOf("policy", "p2", spec, { ...fields, contract_revision: "" }), null);
  assert.equal(preparedOf("policy", "p2", spec, { ...fields, preparation_digest: "x" }), null);
  const values = proposeValues(p!, { supersedes: summary({ id: "p1" }), template: summary({ id: "t1", kind: "template", digest: "b".repeat(64) }) });
  assert.deepEqual(values, {
    spec, preparation_digest: digest, contract_revision: "3", billing_revision: "4", target_fingerprint: "f".repeat(64), supersedes: "p1", supersedes_digest: digest, from: "2026-12-01", template: "t1", template_digest: "b".repeat(64),
  });
});

test("templates and bindings propose with their own field and no target evidence", () => {
  const t = preparedOf("template", "t1", "{}", { template: "t1", preparation_digest: digest });
  assert.deepEqual(proposeValues(t!, { supersedes: null, template: summary() }), { spec: "{}", preparation_digest: digest });
  const k = preparedOf("binding", "b1", '{"fields":{"quantity":"pricing_quantity"}}', { binding: "b1", preparation_digest: digest });
  assert.deepEqual(proposeValues(k!, { supersedes: null, template: null }), { binding: '{"fields":{"quantity":"pricing_quantity"}}', preparation_digest: digest });
  assert.equal(preparedOf("binding", "b1", "{}", { policy: "b1", preparation_digest: digest }), null);
});

test("approval is offered only to a second person while pending", () => {
  assert.equal(canApprove(summary(), "checker"), "offer");
  assert.equal(canApprove(summary(), "maker"), "self");
  assert.equal(canApprove(summary({ state: "approved" }), "checker"), "decided");
});

test("suggested ids and dates follow the server rules", () => {
  assert.match(suggestedId("binding", new Date("2026-12-06T10:00:00Z"), () => 0.5), /^binding-20261206-iiii$/);
  assert.equal(dayProblem("2026-12-01"), false);
  assert.equal(dayProblem("2026-02-30"), true);
  assert.equal(dayProblem("2026-12"), true);
});

test("reads parse lists, details, mappings and links and refuse malformed rows", async () => {
  const seen: string[] = [];
  const reads = pricingReads({
    read: async (path) => {
      seen.push(path);
      if (path.startsWith("/charge-bindings/")) {
        return { record: { ...row({ id: "b 1", kind: "binding", state: "approved" }), mapping: { provider: "focus", source_version: "1.2", mapping_revision: "7", accounts: ["acct"], fields: { class: "charge_category", quantity: "pricing_quantity", n: 3 }, classes: { usage: "csp_usage" }, usage: "" },
          links: [{ run: "r1", account: "acct", from: "2026-12-01", to: "2027-01-01", binding_version: 1, binding_digest: digest, actor: "linker", at: "2026-12-02T00:00:00Z" }], approval: { actor: "checker", reason: "ok", at: "2026-12-01T00:00:00Z" } } };
      }
      return { records: [row()], next: "c2" };
    },
  });
  const page = await reads.list("policy")("c1");
  assert.equal(seen[0], "/pricing-policies?limit=50&after=c1");
  assert.deepEqual([page.rows[0].id, page.next], ["p1", "c2"]);
  const d = await reads.detail("binding", "b 1")();
  assert.equal(seen[1], "/charge-bindings/b%201");
  assert.deepEqual(d.mapping?.fields, { class: "charge_category", quantity: "pricing_quantity" });
  assert.equal(d.links[0].bindingVersion, 1);
  assert.equal(d.approval?.actor, "checker");
  assert.equal(d.revocation, null);
  assert.throws(() => summaryOf(row({ state: "unknown" })));
  assert.throws(() => detailOf({ record: { id: "" } }));
  await assert.rejects(pricingReads({ read: async () => ({ records: "x" }) }).list("template")(""));
});

test("table headings and approve actions name what they show", () => {
  assert.equal(b.ruleCols("en")[3], "Source");
  assert.deepEqual(b.linkCols("en").slice(2, 4), ["From (UTC)", "Until (UTC, exclusive)"]);
  assert.match(b.linkRefusal("en", "conflict"), /See Linked runs above\.$/);
  assert.deepEqual(kinds.map((k) => b.approveKind("en", k)), ["Approve this pricing template", "Approve this pricing policy", "Approve this charge binding"]);
  for (const l of ["en", "ko", "ar"] as const) assert.equal(new Set(kinds.map((k) => b.approveKind(l, k))).size, 3);
});
