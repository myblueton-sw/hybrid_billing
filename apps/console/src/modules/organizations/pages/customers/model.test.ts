import { test } from "node:test";
import assert from "node:assert/strict";
import type { Locale } from "../../../../shared/types";
import { AdminError, type AdminFailure, type OrgParty } from "../../../../service/admin";
import { k } from "./copy";
import {
  accountSuggestions, attemptKey, buyerChoices, canAddProfile, canAttribute, checkAttribute, checkParty, checkProfile, customerReads, emptyParty, emptyProfile,
  errorText, issuerChoices, nameProblem, outcomeOf, partiesPageOf, partyValues, payerChoices, planHref, profileValues, profilesPageOf, suggestId,
} from "./model";
import { failureOutcome, nextAttempt } from "./send";

const locales: Locale[] = ["en", "ko", "ar"];
const party = (id: string, kind: OrgParty["kind"] = "legal_entity", parent = "", state = "active"): OrgParty => ({ id, name: id.toUpperCase(), kind, parent, state });
const parties: OrgParty[] = [party("us"), party("acme"), party("beta"), party("old", "legal_entity", "", "suspended"), party("us-ops", "internal_unit", "us"), party("us-dev", "internal_unit", "us"), party("acme-it", "internal_unit", "acme")];
const ids = (rows: OrgParty[]) => rows.map((p) => p.id);

test("an ID is suggested from an English name and left empty for other scripts", () => {
  assert.equal(suggestId("Acme Corp. (Korea)"), "acme-corp-korea");
  assert.equal(suggestId("  --Beta__Ltd--  "), "beta-ltd");
  assert.equal(suggestId("에이씨엠이"), "");
  assert.equal(suggestId("شركة"), "");
  assert.ok(suggestId("a ".repeat(80)).length <= 64);
  assert.ok(!suggestId("a ".repeat(80)).endsWith("-"));
});

test("names follow the server rule: 1 to 120 bytes and no control characters", () => {
  assert.equal(nameProblem(""), true);
  assert.equal(nameProblem("   "), true);
  assert.equal(nameProblem("Acme\nCorp"), true);
  assert.equal(nameProblem("Acme\u0085"), true);
  assert.equal(nameProblem("가".repeat(40)), false);
  assert.equal(nameProblem("가".repeat(41)), true);
  assert.equal(nameProblem("Acme Corp"), false);
});

test("a party needs a kind, a valid unused ID, a name and an active legal-entity parent for a unit", () => {
  assert.deepEqual(checkParty(emptyParty, parties), { kind: "kind", name: "name", id: "id" });
  assert.deepEqual(checkParty({ ...emptyParty, kind: "legal_entity", name: "Gamma", id: "gamma" }, parties), {});
  assert.deepEqual(checkParty({ ...emptyParty, kind: "legal_entity", name: "Acme", id: "acme" }, parties), { id: "idUsed" });
  assert.deepEqual(checkParty({ ...emptyParty, kind: "legal_entity", name: "X", id: "bad id" }, parties), { id: "id" });
  assert.deepEqual(checkParty({ ...emptyParty, kind: "internal_unit", name: "Ops", id: "ops", parent: "" }, parties), { parent: "parent" });
  assert.deepEqual(checkParty({ ...emptyParty, kind: "internal_unit", name: "Ops", id: "ops", parent: "old" }, parties), { parent: "parent" });
  assert.deepEqual(checkParty({ ...emptyParty, kind: "internal_unit", name: "Ops", id: "ops", parent: "us-ops" }, parties), { parent: "parent" });
  assert.deepEqual(checkParty({ ...emptyParty, kind: "internal_unit", name: "Ops", id: "ops", parent: "acme" }, parties), {});
  assert.deepEqual(partyValues({ ...emptyParty, kind: "legal_entity", name: "G", id: "g", parent: "acme" }), { id: "g", kind: "legal_entity", name: "G" });
  assert.deepEqual(partyValues({ ...emptyParty, kind: "internal_unit", name: "G", id: "g", parent: "acme" }), { id: "g", kind: "internal_unit", name: "G", parent: "acme" });
});

test("profile choices offer only what the server accepts", () => {
  assert.deepEqual(ids(issuerChoices("external_invoice", parties)), ["us", "acme", "beta"]);
  assert.deepEqual(ids(issuerChoices("internal_chargeback", parties)), ["us", "acme", "beta", "us-ops", "us-dev", "acme-it"]);
  assert.deepEqual(ids(buyerChoices("external_invoice", "us", parties)), ["acme", "beta"]);
  assert.deepEqual(ids(buyerChoices("internal_chargeback", "us-ops", parties)), ["us", "us-dev"]);
  assert.deepEqual(ids(buyerChoices("internal_chargeback", "acme", parties)), ["acme-it"]);
  assert.deepEqual(ids(payerChoices("us", parties)), ["acme", "beta"]);
  assert.equal(canAddProfile([party("a")]), false);
  assert.equal(canAddProfile([party("a"), party("b", "legal_entity", "", "suspended")]), false);
  assert.equal(canAddProfile([party("a"), party("b")]), true);
  assert.equal(canAttribute([party("u", "internal_unit", "x")]), false);
  assert.equal(canAttribute([party("a")]), true);
});

test("a profile mirrors the server's path rules", () => {
  const ext = { ...emptyProfile, path: "external_invoice" as const, name: "Acme USD", id: "acme-usd", issuer: "us", buyer: "acme", payer: "acme", currency: "USD" };
  assert.deepEqual(checkProfile(ext, parties), {});
  assert.deepEqual(checkProfile({ ...ext, buyer: "us" }, parties), { buyer: "buyer" });
  assert.deepEqual(checkProfile({ ...ext, payer: "us" }, parties), { payer: "payer" });
  assert.deepEqual(checkProfile({ ...ext, payer: "" }, parties), { payer: "payer" });
  assert.deepEqual(checkProfile({ ...ext, issuer: "us-ops" }, parties), { issuer: "issuer" });
  assert.deepEqual(checkProfile({ ...ext, recipient: "us" }, parties), { recipient: "recipient" });
  assert.deepEqual(checkProfile({ ...ext, recipient: "beta" }, parties), {});
  assert.deepEqual(checkProfile({ ...ext, currency: "usd" }, parties), { currency: "currency" });
  assert.deepEqual(checkProfile({ ...ext, currency: "US" }, parties), { currency: "currency" });
  assert.deepEqual(checkProfile({ ...ext, id: "us" }, parties), { id: "idUsed" });
  const cb = { ...emptyProfile, path: "internal_chargeback" as const, name: "Ops", id: "ops-cb", issuer: "us", buyer: "us-ops", currency: "KRW" };
  assert.deepEqual(checkProfile(cb, parties), {});
  assert.deepEqual(checkProfile({ ...cb, buyer: "acme-it" }, parties), { buyer: "buyer" });
  assert.deepEqual(profileValues({ ...cb, payer: "acme", recipient: "beta" }), { id: "ops-cb", name: "Ops", path: "internal_chargeback", issuer: "us", buyer: "us-ops", currency: "KRW" });
  assert.deepEqual(profileValues(ext), { id: "acme-usd", name: "Acme USD", path: "external_invoice", issuer: "us", buyer: "acme", payer: "acme", currency: "USD" });
  assert.deepEqual(profileValues({ ...ext, recipient: "beta" }).recipient, "beta");
  assert.deepEqual(checkProfile(emptyProfile, parties), { path: "path", name: "name", id: "id" });
});

test("an attribution needs a new account ID, an active legal entity and a start of today or later", () => {
  const today = "2026-12-06";
  const ok = { member: " 123456789012 ", target: "acme", from: today, reason: "r" };
  assert.deepEqual(checkAttribute(ok, parties, today), {});
  assert.deepEqual(checkAttribute({ ...ok, member: "has space" }, parties, today), { member: "member" });
  assert.deepEqual(checkAttribute({ ...ok, member: "acme" }, parties, today), { member: "memberParty" });
  assert.deepEqual(checkAttribute({ ...ok, target: "us-ops" }, parties, today), { target: "target" });
  assert.deepEqual(checkAttribute({ ...ok, target: "old" }, parties, today), { target: "target" });
  assert.deepEqual(checkAttribute({ ...ok, from: "2026-12-05" }, parties, today), { from: "from" });
  assert.deepEqual(checkAttribute({ ...ok, from: "2026-02-30" }, parties, today), { from: "from" });
  assert.deepEqual(checkAttribute({ ...ok, from: "2027-01-01" }, parties, today), {});
});

const each = (form: "party" | "profile" | "attribute", failure: AdminFailure | "failed", fields: string[] = [], op = "", retry = "") =>
  locales.map((l) => [l, outcomeOf(l, form, failure, fields, op, retry)] as const);

test("every server refusal maps to a field error or a notice with a next action", () => {
  for (const [, out] of each("party", "invalid", ["name", "parent"])) assert.deepEqual(out, { errors: { name: "name", parent: "parent" }, notice: null, reload: true });
  for (const [, out] of each("profile", "invalid", ["currency"])) assert.deepEqual(out, { errors: { currency: "currency" }, notice: null, reload: false });
  for (const [, out] of each("attribute", "invalid", ["member"])) assert.deepEqual(out.errors, { member: "memberKnown" });
  for (const [, out] of each("attribute", "invalid", ["target"])) assert.deepEqual(out, { errors: { target: "target" }, notice: null, reload: true });
  for (const [, out] of each("party", "invalid", ["rationale"])) assert.deepEqual(out.errors, { reason: "invalid" });
  for (const [, out] of each("party", "invalid")) assert.deepEqual(out.errors, { reason: "invalid" });
  for (const [, out] of each("profile", "stage")) assert.deepEqual(out, { errors: { id: "idUsed" }, notice: null, reload: true });
  const cases: [AdminFailure | "failed", "party" | "attribute", (l: Locale) => string, boolean][] = [
    ["stage", "attribute", k.stageAttribute, true],
    ["refused", "attribute", k.limitAttribute, true],
    ["refused", "party", k.limitOther, true],
    ["conflict", "party", k.conflict, true],
    ["denied", "party", k.denied, false],
    ["busy", "party", k.busy, false],
    ["unavailable", "attribute", k.unreachable, false],
    ["stale", "party", k.renew, false],
    ["failed", "party", k.failed, false],
    ["wrong", "party", k.failed, false],
  ];
  for (const [failure, form, text, reload] of cases) {
    for (const [l, out] of each(form, failure)) {
      assert.deepEqual(out.errors, {}, failure);
      assert.equal(out.notice?.text, text(l), `${failure} ${l}`);
      assert.equal(out.notice?.alert, true);
      assert.equal(out.reload, reload, failure);
    }
  }
  for (const [l, out] of each("party", "partial", [], "op-1")) assert.equal(out.notice?.text, k.partial(l, "op-1"));
  for (const [, out] of each("party", "unauthenticated")) assert.equal(out.notice?.signin, true);
  for (const [, out] of each("party", "limited", [], "", "wait 60")) assert.equal(out.notice?.text, "wait 60");
  for (const [, out] of each("party", "reauth_cancelled", [], "", "again")) assert.equal(out.notice?.text, "again");
});

test("failureOutcome reads the shared wait and reauthentication sentences", () => {
  const limited = failureOutcome("en", "party", new AdminError("limited", [], 30));
  assert.ok(limited.notice && limited.notice.text.length > 0 && limited.notice.text !== k.failed("en"));
  const reauth = failureOutcome("ko", "profile", new AdminError("reauth_cancelled"));
  assert.ok(reauth.notice && reauth.notice.text.length > 0);
  assert.equal(failureOutcome("ar", "attribute", new Error("x")).notice?.text, k.failed("ar"));
});

test("every error code has words in every locale", () => {
  for (const l of locales) {
    for (const code of ["kind", "parent", "name", "id", "idUsed", "path", "issuer", "buyer", "payer", "recipient", "currency", "member", "memberParty", "memberKnown", "target", "from", "invalid"]) {
      assert.ok(errorText(l, code).length > 10, `${l} ${code}`);
    }
  }
  assert.notEqual(errorText("ko", "idUsed"), errorText("en", "idUsed"));
});

test("an attempt is reused only for the same command, target, reason and values", () => {
  let n = 0;
  const fresh = () => ({ request: `r${++n}`, key: `k${n}` });
  const a = attemptKey("organization.party_create", "organizations", "why", { id: "g", name: "G", kind: "legal_entity" });
  const b = attemptKey("organization.party_create", "organizations", "why", { kind: "legal_entity", name: "G", id: "g" });
  assert.equal(a, b);
  const first = nextAttempt(undefined, a, "r7", fresh);
  assert.equal(nextAttempt(first, b, "r9", fresh), first);
  const changed = nextAttempt(first, attemptKey("organization.party_create", "organizations", "why", { id: "g", name: "H", kind: "legal_entity" }), "r9", fresh);
  assert.notEqual(changed.tried.request, first.tried.request);
  assert.equal(changed.expected, "r9");
});

test("the paged reads ask for bounded pages and refuse malformed rows", async () => {
  const asked: string[] = [];
  const api = { read: async (path: string) => { asked.push(path); return path.includes("parties") ? { parties: [party("a")], next: "a" } : { profiles: [], next: "" }; } };
  const reads = customerReads(api);
  assert.deepEqual(await reads.parties(""), { rows: [party("a")], next: "a", stopped: false });
  assert.deepEqual(await reads.profiles("p-1"), { rows: [], next: "", stopped: false });
  assert.deepEqual(asked, ["/organizations/parties?limit=50", "/organizations/billing-profiles?limit=50&after=p-1"]);
  assert.throws(() => partiesPageOf({ parties: [{ id: "a" }], next: "" }));
  assert.throws(() => partiesPageOf({ parties: [{ ...party("a"), kind: "account" }], next: "" }));
  assert.throws(() => profilesPageOf({ profiles: "none", next: "" }));
});

test("account suggestions skip organizations, repeats and invalid IDs", () => {
  const runs = [
    { scope: "111", provider: "aws", period: "2026-11" },
    { scope: "111", provider: "aws", period: "2026-10" },
    { scope: "acme", provider: "aws", period: "2026-11" },
    { scope: "", provider: "aws", period: "2026-11" },
    { scope: "bad scope", provider: "x", period: "2026-11" },
    { scope: "sub-2", provider: "azure", period: "2026-11" },
  ];
  assert.deepEqual(accountSuggestions(runs, parties).map((s) => s.scope), ["111", "sub-2"]);
});

test("the plan link opens the approval view of Organization changes", () => {
  assert.equal(planHref("plan-1a", "ar"), "#/organization-changes?view=approval&plan=plan-1a&lang=ar");
  assert.equal(planHref("plan-1a", ""), "#/organization-changes?view=approval&plan=plan-1a");
});
