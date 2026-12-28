import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { b, k } from "./copy";
import { example } from "./examples";
import { choose, consumedOnFocus, costColumns, defaultPicks, emptyPicks, mergeSpec, optionsFor, picksFromSpec, parses, picksProblem, readTargets, targetFor, targetOf, versionLabel, versionsOf, type Target } from "./target-fields";

const text = ["class"];
const focusBody = {
  schema: 1, read_only: true, target: "focus-1.2-subset", source_versions: ["focus-1.2-export"], currency: "billing_currency",
  fields: [
    { name: "billed_cost", kind: "cost", cost: "billed", roles: ["cost_basis"] },
    { name: "effective_cost", kind: "cost", cost: "effective", roles: ["cost_basis"] },
    { name: "billing_currency", kind: "currency", roles: ["currency"] },
    { name: "charge_category", kind: "text", roles: ["class", "sku", "service", "group", "usage", "outcome"] },
    { name: "sku_price_id", kind: "text", roles: ["class", "sku", "service", "group", "usage", "outcome"] },
    { name: "service_name", kind: "text", roles: ["class", "sku", "service", "group", "usage", "outcome"] },
    { name: "consumed_quantity", kind: "quantity", roles: ["quantity"] },
    { name: "pricing_quantity", kind: "quantity", roles: ["quantity"] },
    { name: "list_unit_price", kind: "quantity", roles: [] },
    { name: "contracted_unit_price", kind: "quantity", roles: [] },
    { name: "charge_period_start", kind: "time", roles: [] },
  ],
};
const syntheticBody = {
  schema: 1, read_only: true, target: "synthetic-charge-target", source_versions: ["synthetic-cloud", "synthetic-source-v1"], currency: "currency",
  fields: [{ name: "billed", kind: "cost", cost: "billed", roles: ["cost_basis"] }, { name: "currency", kind: "currency", roles: ["currency"] }, { name: "class", kind: "text", roles: [...text, "sku", "service", "group", "usage", "outcome"] }, { name: "service", kind: "text", roles: ["class", "sku", "service", "group", "usage", "outcome"] }],
};
const targets: Target[] = [targetOf(focusBody, "focus-1.2-subset"), targetOf(syntheticBody, "synthetic-charge-target")];
const focus = targets[0];

test("each role offers only the fields whose roles include it", () => {
  assert.deepEqual(optionsFor(focus, "class"), ["charge_category", "sku_price_id", "service_name"]);
  assert.deepEqual(optionsFor(focus, "cost_basis"), ["billed_cost", "effective_cost"]);
  assert.deepEqual(optionsFor(focus, "currency"), ["billing_currency"]);
  assert.deepEqual(costColumns(focus), [["billed_cost", "billed"], ["effective_cost", "effective"]]);
  assert.deepEqual(optionsFor(targets[1], "quantity"), []);
  assert.deepEqual(optionsFor(null, "class"), []);
});

test("the FOCUS quantity offers only the usage columns, never the price columns", () => {
  assert.deepEqual(optionsFor(focus, "quantity"), ["consumed_quantity", "pricing_quantity"]);
  for (const price of ["list_unit_price", "contracted_unit_price"]) assert.ok(!optionsFor(focus, "quantity").includes(price));
  const picks = { ...emptyPicks("focus-1.2-export"), class: "charge_category", quantity: "list_unit_price" };
  assert.equal(picksProblem(targets, picks), "quantity");
  assert.equal(picksProblem(targets, { ...picks, quantity: "pricing_quantity" }), "");
  for (const l of ["en", "ko", "ar"] as const) assert.ok(k.quantityHint(l).length > 10);
  assert.equal(k.quantityHint("en"), "On FOCUS, choose pricing_quantity. consumed_quantity is refused for runs with credit rows, because each row's quantity sign must match its cost sign.");
  assert.equal(new Set((["en", "ko", "ar"] as const).map((l) => k.quantityHint(l))).size, 3);
});

test("the source version selects the target, and swapping it resets every pick", () => {
  assert.deepEqual(versionsOf(targets), ["focus-1.2-export", "synthetic-cloud", "synthetic-source-v1"]);
  assert.equal(targetFor(targets, "synthetic-cloud")?.id, "synthetic-charge-target");
  assert.equal(targetFor(targets, "other"), null);
  const picked = { ...emptyPicks("focus-1.2-export"), class: "charge_category", quantity: "pricing_quantity", usage: "sku_price_id" };
  assert.deepEqual(choose(picked, "version", "synthetic-source-v1"), emptyPicks("synthetic-source-v1"));
  assert.equal(choose(picked, "version", "focus-1.2-export"), picked);
  assert.deepEqual(choose(picked, "sku", "sku_price_id").sku, "sku_price_id");
  assert.equal(picksProblem(targets, emptyPicks()), "missing_version");
  assert.equal(picksProblem(targets, emptyPicks("synthetic-source-v1")), "missing_class");
});

test("a failed or denied read blocks the picks instead of falling back to free text", async () => {
  assert.equal(picksProblem(null, { ...emptyPicks("synthetic-source-v1"), class: "class" }), "loading");
  await assert.rejects(readTargets({ read: async () => { throw new AdminError("denied", [], 0, "", "permission_denied", "r"); } }), (e: unknown) => e instanceof AdminError && e.code === "permission_denied");
  await assert.rejects(readTargets({ read: async (p) => (p.includes("focus") ? focusBody : { ...syntheticBody, target: "other" }) }));
  await assert.rejects(readTargets({ read: async () => ({ ...focusBody, fields: [{ name: "x" }] }) }));
  const seen: string[] = [];
  const got = await readTargets({ read: async (p) => { seen.push(p); if (p.includes("1.5")) throw new AdminError("refused", [], 0, "", "unsupported_command", "r"); return p.includes("focus") ? focusBody : syntheticBody; } });
  assert.deepEqual(seen, ["/normalization/targets/focus-1.2-subset/fields", "/normalization/targets/synthetic-charge-target/fields", "/normalization/targets/focus-1.5-subset/fields"]);
  assert.equal(got.length, 2);
});

test("sample usage requires a supported target and leaves the legacy default intact", async () => {
  const usage = { ...focusBody, target: "focus-1.5-subset", source_versions: ["focus-1.5-usage"], fields: focusBody.fields.filter(f => f.name !== "sku_price_id") };
  const read = async (p: string) => p.includes("1.5") ? usage : p.includes("focus") ? focusBody : syntheticBody;
  const all = await readTargets({ read });
  assert.equal(defaultPicks(all).version, "focus-1.2-export");
  const target = targetFor(all, "focus-1.5-usage");
  assert.equal(target?.id, usage.target);
  assert.ok(!optionsFor(target, "sku").includes("sku_price_id"));
  await assert.rejects(readTargets({ read: async p => {
    if (p.includes("1.5")) throw new AdminError("denied", [], 0, "", "permission_denied", "r");
    return read(p);
  } }), (e: unknown) => e instanceof AdminError && e.code === "permission_denied");
});

test("picks replace the binding members in the JSON and are read back from a mapping", () => {
  const spec = JSON.stringify({ customer: "c", source_version: "typed", fields: { class: "typed", quantity: "list_unit_price" }, usage: "old", classes: { a: "csp_usage" } });
  const picks = { ...emptyPicks("focus-1.2-export"), class: "charge_category", quantity: "pricing_quantity" };
  const merged = JSON.parse(mergeSpec(spec, picks));
  assert.deepEqual(merged, { customer: "c", source_version: "focus-1.2-export", fields: { class: "charge_category", quantity: "pricing_quantity" }, classes: { a: "csp_usage" } });
  assert.deepEqual(picksFromSpec(JSON.stringify(merged), targets), picks);
  assert.deepEqual(picksFromSpec(spec, targets), emptyPicks());
  assert.deepEqual(picksFromSpec(JSON.stringify({ ...merged, fields: { class: "charge_category", quantity: "list_unit_price" } }), targets), { ...picks, quantity: "" });
  assert.equal(mergeSpec("{bad", picks), "{bad");
  assert.deepEqual(defaultPicks(targets), { ...emptyPicks("focus-1.2-export"), class: "charge_category", quantity: "pricing_quantity", sku: "sku_price_id", service: "service_name", usage: "sku_price_id" });
  assert.deepEqual(defaultPicks([targets[1]]), { ...emptyPicks("synthetic-source-v1"), class: "class" });
  assert.deepEqual(JSON.parse(example("binding", "w", true)).classes, { Usage: "csp_usage" });
  assert.deepEqual(JSON.parse(example("binding", "w")).classes, { compute: "csp_usage" });
  assert.ok(parses(mergeSpec(example("binding", "w"), picks)) && !parses("{bad") && !parses("[]"));
});

test("the record view warns only for a FOCUS binding that uses consumed_quantity, and versions name their target", () => {
  assert.equal(consumedOnFocus("focus-1.2-export", { class: "charge_category", quantity: "consumed_quantity" }), true);
  assert.equal(consumedOnFocus("focus-1.2-export", { class: "charge_category", quantity: "pricing_quantity" }), false);
  assert.equal(consumedOnFocus("focus-1.2-export", { class: "charge_category" }), false);
  assert.equal(consumedOnFocus("synthetic-cloud", { quantity: "consumed_quantity" }), false);
  for (const l of ["en", "ko", "ar"] as const) {
    assert.ok(k.consumedFact(l).includes("pricing_quantity") && k.quantityHint(l).includes("pricing_quantity"));
    assert.notEqual(k.blockedLoading(l), k.blockedFailed(l));
  }
  assert.equal(new Set((["en", "ko", "ar"] as const).map((l) => k.blockedFailed(l))).size, 3);
  assert.equal(versionLabel(targets, "focus-1.2-export"), "focus-1.2-export · FOCUS 1.2");
  assert.equal(versionLabel(targets, "synthetic-cloud"), "synthetic-cloud · synthetic-charge-target");
  assert.equal(k.basis("ko", "billed"), "청구 비용");
  assert.equal(k.basis("ar", "effective"), "التكلفة الفعلية");
  assert.equal(k.basis("en", "list"), "list");
  assert.ok(!b.specHint("en", "binding").includes("pricing_quantity"));
  assert.equal(b.specHint("ar", "binding").includes("consumed_quantity"), false);
});

test("the FOCUS examples match the demo file period and the server's FOCUS rating profile; the synthetic examples are unchanged", () => {
  const policy = JSON.parse(example("policy", "ws", true));
  assert.equal(policy.From, "2027-01-01T00:00:00Z");
  assert.equal(policy.To, "2027-04-01T00:00:00Z");
  assert.deepEqual(policy.Profile, { ID: "focus-rating", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 80 });
  assert.equal(policy.Limits.Intermediate, 80);
  assert.equal(policy.Scope.Workspace, "ws");
  const synthetic = JSON.parse(example("policy", "ws"));
  assert.equal(synthetic.From, "2027-01-01T00:00:00Z");
  assert.equal(synthetic.To, "2027-04-01T00:00:00Z");
  assert.equal(synthetic.Profile.ID, "synthetic-charge");
  assert.equal(synthetic.Limits.Intermediate, 60);
  assert.deepEqual({ ...policy, From: synthetic.From, To: synthetic.To, Profile: synthetic.Profile, Limits: synthetic.Limits }, synthetic);
  const template = JSON.parse(example("template", "ws", true));
  assert.deepEqual(template, JSON.parse(example("template", "ws")));
  const binding = JSON.parse(mergeSpec(example("binding", "ws", true), defaultPicks(targets)));
  assert.deepEqual([binding.from, binding.to, binding.accounts, binding.source_version, binding.classes], ["2027-01-01", "2027-02-01", ["synthetic-account-a"], "focus-1.2-export", { Usage: "csp_usage" }]);
  assert.deepEqual(binding.fields, { class: "charge_category", quantity: "pricing_quantity", sku: "sku_price_id", service: "service_name" });
  assert.equal(binding.usage, "sku_price_id");
  const plain = JSON.parse(example("binding", "ws"));
  assert.deepEqual([plain.from, plain.to, plain.accounts, plain.source_version], ["2027-01-01", "2027-02-01", ["acct-a"], "synthetic-source-v1"]);
  assert.equal(JSON.parse(example("template", "ws")).From, "2026-10-01T00:00:00Z");
  for (const text of [example("policy", "ws"), example("policy", "ws", true), example("binding", "ws"), example("binding", "ws", true)]) {
    const o = JSON.parse(text);
    assert.ok(String(o.From ?? o.from) > "2026-12-31", "every policy and binding example starts after the demo day");
  }
  for (const l of ["en", "ko", "ar"] as const) {
    assert.ok(b.afterToday(l).includes("UTC") && b.exampleFocus(l).includes("demo-1.2-2027-01.csv") && b.exampleFocusHint(l).includes("2027"));
    assert.ok(b.exampleData(l).length > 3 && b.exampleFollows(l).length > 10 && b.exampleSyntheticHint(l).includes("2026"));
  }
  assert.equal(b.exampleData("ko"), "예시 데이터");
  assert.equal(b.exampleData("ar"), "بيانات المثال");
  assert.ok(b.exampleFocus("ar").includes("ملف تجريبي"));
  assert.equal(b.exampleSynthetic("en"), "Synthetic source rows (change the dates)");
});

test("sample usage target and version are exclusive and version ownership is unique", async () => {
  assert.throws(() => targetOf({ ...focusBody, source_versions: ["focus-1.5-usage"] }, focusBody.target));
  const target = "focus-1.5-subset";
  assert.throws(() => targetOf({ ...focusBody, target }, target));
  assert.throws(() => targetOf({ ...focusBody, target, source_versions: ["focus-1.5-usage", "other"] }, target));
  await assert.rejects(readTargets({ read: async p => p.includes("1.5") ? { ...focusBody, target, source_versions: ["focus-1.5-usage"] } :
    p.includes("focus") ? focusBody : { ...syntheticBody, source_versions: focusBody.source_versions } }));
});
