import { test } from "node:test";
import assert from "node:assert/strict";
import { evaluate } from "./rules";
import {
  accountDisplay,
  changePreview,
  cloudHref,
  extractAccountId,
  handoffLink,
  hubStateOf,
  labelProblem,
  previousEntry,
  rules,
  shownEntry,
  stepNumber,
  wizardEntries,
} from "./model";
import { cloudRouteOf } from "./route";
import { resolveRoute, type RouteContext } from "../../../planning/routing";
import { planningScreens } from "../../../planning/registry";

const ev = (answers: Record<string, string>, facts: Record<string, string> = {}) => evaluate(rules, "aws", answers, facts);
const keys = (answers: Record<string, string>, hasAccount = false, whoDone = false) =>
  wizardEntries({ cloud: "aws", evaluation: ev(answers), hasAccount, whoDone }).map((e) => `${e.key}:${e.status}${e.implicit ? ":implicit" : ""}`);

test("the hand-off link keeps the origin and path, adds service=api and carries only the step in the hash", () => {
  const link = handoffLink("https://billing.example.test:8443/console/?scope=sample-b&lang=ko#/x", "setup-7", "account");
  assert.equal(link, "https://billing.example.test:8443/console/?service=api#/connections/cloud/setup-7/setup?step=account");
  const url = new URL(link);
  assert.equal(url.pathname, "/console/");
  assert.deepEqual([...url.searchParams.entries()], [["service", "api"]]);
  const hash = url.hash.slice(1);
  const query = new URLSearchParams(hash.slice(hash.indexOf("?") + 1));
  assert.deepEqual([...query.entries()], [["step", "account"]]);
  assert.ok(!/\d{12}/.test(link));
  assert.ok(!link.includes("scope="));
  assert.equal(handoffLink("https://billing.example.test", "123456789012", "account"), "");
  assert.equal(handoffLink("https://billing.example.test", "setup-1", "step=1&x"), "");
});

test("paste extraction takes 12 digits from an ARN, spaced or hyphenated text and refuses several runs", () => {
  assert.deepEqual(extractAccountId("arn:aws:iam::123456789012:role/Reader-210987654321"), { digits: "123456789012", extracted: true });
  assert.deepEqual(extractAccountId("arn:aws-cn:s3:::bucket"), null);
  assert.deepEqual(extractAccountId("1234 5678 9012"), { digits: "123456789012", extracted: false });
  assert.deepEqual(extractAccountId("1234-5678-9012"), { digits: "123456789012", extracted: false });
  assert.deepEqual(extractAccountId("Account ID: 1234-5678-9012 (prod)"), { digits: "123456789012", extracted: true });
  assert.equal(extractAccountId("123456789012 and 210987654321"), null);
  assert.equal(extractAccountId("1234567890123"), null);
  assert.equal(extractAccountId("12345"), null);
  assert.equal(extractAccountId(""), null);
});

test("a label refuses a run of 12 digits and is 1 to 80 characters", () => {
  assert.equal(labelProblem("AWS"), "");
  assert.equal(labelProblem("Prod 123456789012"), "digits");
  assert.equal(labelProblem("Prod 12345678901"), "");
  assert.equal(labelProblem("Prod 1234 5678 9012"), "digits");
  assert.equal(labelProblem("Prod 1234-5678-9012"), "digits");
  assert.equal(labelProblem("Prod ١٢٣٤٥٦٧٨٩٠١٢"), "digits");
  assert.equal(labelProblem("Prod １２３４５６７８９０１２"), "digits");
  assert.equal(labelProblem("Prod 2024 v2"), "");
  assert.equal(labelProblem("   "), "length");
  assert.equal(labelProblem("x".repeat(80)), "");
  assert.equal(labelProblem("x".repeat(81)), "length");
});

test("the who and account steps follow the payer branch and the walk resumes at the account ID", () => {
  assert.deepEqual(keys({}), ["payer:current", "who:future", "account:future", "recipe:future", "access:future"]);
  assert.deepEqual(keys({ "aws.payer": "direct" }), ["payer:done", "who:current", "account:future", "kind:future", "recipe:future", "access:future"]);
  assert.deepEqual(keys({ "aws.payer": "direct" }, false, true), ["payer:done", "who:done", "account:current", "kind:future", "recipe:future", "access:future"]);
  assert.deepEqual(keys({ "aws.payer": "resell" }), ["payer:done", "resale:current", "who:future", "account:future", "recipe:future", "access:future"]);
  assert.deepEqual(keys({ "aws.payer": "resell", "aws.resale": "transfer" }, true), ["payer:done", "resale:done", "who:done", "account:done", "kind:current", "recipe:future", "access:future"]);
  assert.deepEqual(keys({ "aws.payer": "direct", "aws.kind": "standalone" }), ["payer:done", "who:done", "account:current", "kind:done", "scope:done:implicit", "basis:done:implicit", "destination:future", "recipe:future", "access:future"]);
});

test("implicit steps are not screens, the recipe is current at the end and access never is", () => {
  const answers = { "aws.payer": "direct", "aws.kind": "standalone", "aws.destination": "new_bucket" };
  const entries = wizardEntries({ cloud: "aws", evaluation: ev(answers), hasAccount: true, whoDone: false });
  assert.deepEqual(entries.map((e) => `${e.key}:${e.status}`), ["payer:done", "who:done", "account:done", "kind:done", "scope:done", "basis:done", "destination:done", "recipe:current", "access:future"]);
  const recipe = shownEntry(entries, null);
  assert.equal(recipe.key, "recipe");
  assert.deepEqual(stepNumber(entries, recipe), { n: 6, total: 7 });
  assert.equal(previousEntry(entries, recipe)?.key, "destination");
  assert.equal(shownEntry(entries, "access").key, "recipe");
  assert.equal(shownEntry(entries, "scope").key, "recipe");
  assert.equal(shownEntry(entries, "payer").key, "payer");
});

test("outcomes map to not-supported, conflict and cannot-show steps and never guess", () => {
  assert.deepEqual(keys({ "aws.payer": "partner_bills_us" }), ["payer:done", "unsupported:current"]);
  const conflict = wizardEntries({ cloud: "aws", evaluation: ev({ "aws.payer": "direct", "aws.kind": "member" }, { "aws.account_kind": "standalone" }), hasAccount: true, whoDone: true });
  assert.equal(conflict[conflict.length - 1].key, "conflict");
  assert.equal(conflict[conflict.length - 1].status, "current");
  for (const evaluation of [null, ev({ "aws.payer": "Bad Value" }), evaluate(rules, "gcp", {}, {})])
    assert.deepEqual(wizardEntries({ cloud: "aws", evaluation, hasAccount: false, whoDone: false }).map((e) => e.key), ["error"]);
});

test("a changed earlier answer previews the later answers it drops", () => {
  const answers = { "aws.payer": "direct", "aws.kind": "management", "aws.scope": "organization", "aws.destination": "new_bucket" };
  assert.deepEqual(changePreview("aws", answers, {}, "aws.kind", "member"), ["aws.scope"]);
  assert.deepEqual(changePreview("aws", answers, {}, "aws.payer", "partner_bills_us"), ["aws.destination", "aws.kind", "aws.scope"]);
  assert.deepEqual(changePreview("aws", answers, {}, "aws.kind", "management"), []);
});

test("hub states come from the row's state, question and outcome", () => {
  const row = (state: string, question: string | null, outcome: string | null, cloudRemoved = false) => hubStateOf({ state, question, outcome, cloudRemoved });
  assert.equal(row("open", "aws.payer", null), "choosing");
  assert.equal(row("open", null, "aws.billed"), "listed");
  assert.equal(row("open", null, "aws.billed_kms"), "listed");
  assert.equal(row("open", null, "aws.bill_source"), "unsupported");
  assert.equal(row("open", null, "aws.kind_conflict"), "conflict");
  assert.equal(row("retired", "aws.payer", null), "retired");
  assert.equal(row("open", null, "aws.unknown"), "unknown");
  assert.equal(row("open", "aws.payer", null, true), "unknown");
});

test("the account display comes from the server value and only a full value is copyable", () => {
  assert.deepEqual(accountDisplay("123456789012", false), { text: "123456789012", copyable: true });
  assert.deepEqual(accountDisplay("********9012", true), { text: "••9012", copyable: false });
  assert.deepEqual(accountDisplay("123456789012", true), { text: "••9012", copyable: false });
  assert.equal(accountDisplay("", false), null);
});

test("cloud hrefs keep only the language and service parameters", () => {
  const params = new URLSearchParams({ lang: "ar", service: "local", scope: "sample-b", view: "security", step: "kind" });
  assert.equal(cloudHref(params, "/connections/cloud/setup-2/setup", { step: "payer" }), "#/connections/cloud/setup-2/setup?lang=ar&service=local&step=payer");
  assert.equal(cloudHref(new URLSearchParams(), "/connections"), "#/connections");
});

const admin: RouteContext = { audience: "admin", viewable: new Set(planningScreens.map((s) => s.id)), assistant: true, designTools: true };

test("the router matches cloud routes first and keeps UUID connections as object IDs", () => {
  assert.deepEqual(cloudRouteOf(["new"]), { kind: "new" });
  assert.deepEqual(cloudRouteOf(["setup-12"]), { kind: "detail", id: "setup-12" });
  assert.deepEqual(cloudRouteOf(["setup-12", "setup"]), { kind: "wizard", id: "setup-12" });
  for (const bad of [[], ["setup-0"], ["11111111-2222-3333-4444-555555555555"], ["setup-1", "edit"], ["setup-1", "setup", "x"]]) assert.equal(cloudRouteOf(bad), null);
  const wizard = resolveRoute("#/connections/cloud/setup-3/setup?step=kind&lang=en", admin);
  assert.equal(wizard.screen?.id, "S01");
  assert.deepEqual(wizard.cloud, { kind: "wizard", id: "setup-3" });
  assert.equal(wizard.objectId, undefined);
  assert.equal(wizard.query.get("step"), "kind");
  assert.deepEqual(resolveRoute("#/connections/cloud/new", admin).cloud, { kind: "new" });
  assert.deepEqual(resolveRoute("#/connections/%63loud/setup-4", admin).cloud, { kind: "detail", id: "setup-4" });
  const uuid = "11111111-2222-3333-4444-555555555555";
  const local = resolveRoute(`#/connections/${uuid}`, admin);
  assert.equal(local.objectId, uuid);
  assert.equal(local.cloud, undefined);
  assert.notEqual(resolveRoute("#/connections/cloud", admin).screen?.id, "S01");
  assert.notEqual(resolveRoute("#/connections/cloud/123456789012", admin).screen?.id, "S01");
});
