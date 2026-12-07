import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import {
  canonical,
  evaluate,
  goBack,
  parseGuides,
  parseRules,
  shippedRules,
  useDetected,
  type Result,
  type Rules,
} from "./rules";

const contract = (name: string) =>
  readFileSync(
    new URL(`../../../../../../packages/contracts/onboarding/${name}`, import.meta.url),
  );
const rulesBytes = contract("csp-rules.json");
const guidesBytes = contract("csp-guides.json");
const rawRules = () => JSON.parse(rulesBytes.toString("utf8"));
const rawGuides = () => JSON.parse(guidesBytes.toString("utf8"));

type Vector = {
  cloud: string;
  answers: Record<string, string>;
  facts: Record<string, string>;
  exit?: "use_detected" | "go_back";
  output: string;
};

function run(r: Rules, v: Vector): Result {
  if (!v.exit) return evaluate(r, v.cloud, v.answers, v.facts);
  const first = evaluate(r, v.cloud, v.answers, v.facts);
  assert.ok(first.next && "outcome" in first.next);
  const outcome = first.next.outcome;
  const answers =
    v.exit === "use_detected"
      ? useDetected(r, outcome, v.answers, v.facts)
      : goBack(r, outcome, v.answers);
  return evaluate(r, v.cloud, answers, v.facts);
}

test("the shipped rule and guide files parse, from the bundle import and from disk", () => {
  const shipped = shippedRules();
  assert.equal(shipped.schema, 1);
  assert.equal(shipped.clouds.aws.start, "aws.payer");
  assert.deepEqual(parseRules(rawRules(), rawGuides()), shipped);
  assert.equal(parseGuides(rawGuides())["aws.data_export"][0].labels.ko, null);
});

test("every golden vector replays to the same canonical bytes as the Go evaluator", () => {
  const file = JSON.parse(contract("vectors.json").toString("utf8")) as {
    digest: string;
    schema: number;
    vectors: Vector[];
  };
  assert.equal(file.digest, createHash("sha256").update(rulesBytes).digest("hex"));
  assert.equal(file.schema, 1);
  assert.ok(file.vectors.length > 100);
  const r = shippedRules();
  for (const [i, v] of file.vectors.entries())
    assert.equal(canonical(run(r, v)), v.output, `vector ${i}: ${JSON.stringify(v)}`);
});

type Raw = Record<string, any>;
const question = (root: Raw, id: string): Raw =>
  root.clouds.aws.questions.find((q: Raw) => q.id === id);
const option = (root: Raw, q: string, id: string): Raw =>
  question(root, q).options.find((o: Raw) => o.id === id);

test("the rule parser fails closed", () => {
  const cases: [string, (r: Raw) => void, RegExp][] = [
    ["unknown root key", (r) => (r.extra = 1), /unknown key "extra"/],
    ["schema 2", (r) => (r.schema = 2), /schema must be 1/],
    ["duplicate question", (r) => (question(r, "aws.resale").id = "aws.payer"), /duplicate question/],
    ["ID shared across kinds", (r) => (question(r, "aws.resale").id = "aws.billed"), /is both/],
    ["unresolved question", (r) => (option(r, "aws.payer", "direct").next = { question: "aws.nope" }), /unknown question/],
    ["unresolved outcome", (r) => (option(r, "aws.payer", "direct").next = { outcome: "aws.nope" }), /unknown outcome/],
    ["next with both tags", (r) => (option(r, "aws.payer", "direct").next = { question: "aws.kind", outcome: "aws.billed" }), /exactly one of question or outcome/],
    ["next to a conflict", (r) => (option(r, "aws.payer", "direct").next = { outcome: "aws.kind_conflict" }), /only through its confirm question/],
    ["when without disabled", (r) => delete option(r, "aws.scope", "organization").disabled, /needs disabled and next/],
    ["always disabled with next", (r) => (option(r, "aws.basis", "pro_forma").next = { outcome: "aws.billed" }), /cannot lead anywhere/],
    ["unknown mode", (r) => (question(r, "aws.payer").mode = "detect"), /mode must be ask or confirm/],
    ["confirm options differ from values", (r) => question(r, "aws.kind").options.pop(), /options must equal the values/],
    ["U without fallback", (r) => delete option(r, "aws.kms", "kms_cmk").fallback, /needs a fallback/],
    ["unresolved fallback", (r) => (option(r, "aws.kms", "kms_cmk").fallback = "aws.nope"), /unknown fallback guide/],
    ["unresolved recipe guide", (r) => (r.outcomes["aws.billed"] = { recipe: { id: "aws.billed", guides: ["aws.nope"] } }), /unknown guide/],
    ["orphan conflict", (r) => (r.outcomes["aws.other_conflict"] = { conflict: { fact: "aws.account_kind", question: "aws.kind" } }), /names this conflict/],
    ["condition without in", (r) => (option(r, "aws.scope", "billing_group").when = { answer: "aws.resale" }), /missing "in"/],
    ["condition value not an option", (r) => (option(r, "aws.scope", "billing_group").when = { answer: "aws.resale", in: ["nope"] }), /is not an option/],
    ["unknown condition", (r) => (option(r, "aws.scope", "billing_group").when = { equals: "x" }), /not a condition/],
    ["cycle", (r) => (option(r, "aws.kms", "sse_s3").next = { question: "aws.payer" }), /cycle/],
  ];
  for (const [name, mutate, want] of cases) {
    const root = rawRules();
    mutate(root);
    assert.throws(() => parseRules(root, rawGuides()), want, name);
  }
});

test("the guide parser fails closed", () => {
  const step = (g: Raw) => g.guides["aws.stack"][0];
  const cases: [string, (g: Raw) => void, RegExp][] = [
    ["unknown language", (g) => (step(g).labels.fr = null), /unknown key "fr"/],
    ["missing language", (g) => delete step(g).labels.ko, /missing "ko"/],
    ["impossible date", (g) => (step(g).checked = "2026-02-30"), /not a date/],
    ["plain http source", (g) => (step(g).source = "http://example.com"), /not an https URL/],
  ];
  for (const [name, mutate, want] of cases) {
    const root = rawGuides();
    mutate(root);
    assert.throws(() => parseRules(rawRules(), root), want, name);
  }
});

test("a question with no enabled option is an error", () => {
  const root = rawRules();
  for (const o of question(root, "aws.payer").options) {
    o.when = { fact: "aws.account_kind", in: ["member"] };
    o.disabled = { reason: "a.b", alternative: "a.c" };
  }
  const r = parseRules(root, rawGuides());
  const res = evaluate(r, "aws", {}, {});
  assert.equal(res.error, "no_enabled_option");
  assert.equal(res.current?.question, "aws.payer");
  assert.equal(evaluate(r, "aws", {}, { "aws.account_kind": "member" }).error, null);
});

test("evaluation does not change its inputs and both conflict exits leave the caller's answers alone", () => {
  const r = shippedRules();
  const answers = { "aws.payer": "direct", "aws.kind": "management" };
  const facts = { "aws.account_kind": "member" };
  const res = evaluate(r, "aws", answers, facts);
  assert.deepEqual(res.next, { outcome: "aws.kind_conflict" });
  useDetected(r, "aws.kind_conflict", answers, facts);
  goBack(r, "aws.kind_conflict", answers);
  assert.deepEqual(answers, { "aws.payer": "direct", "aws.kind": "management" });
});
