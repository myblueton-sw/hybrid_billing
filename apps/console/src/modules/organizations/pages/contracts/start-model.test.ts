import { test } from "node:test";
import assert from "node:assert/strict";
import type { OrgProfile } from "../../../../service/admin";
import { ks, startTables } from "./start-copy";
import {
  chargeableProfiles, componentProblem, componentsText, defaultComponents, knownTerms, partiesCheck, recalled, refusalOf, rememberTerms, startBody, startCommand, startDefaults,
  startOffer, startProblems, termsBody, termsCommand, termsDefaults, termsOffer, termsProblems, unstartedDetail, unstartedOf, withProfile, forgetTerms, proposalsPath, withNextPage, type StartValues,
} from "./start-model";
import { startFacts } from "./start-facts";
import { contractDetailOf } from "../../../../service/contracts";

const profile = (over: Partial<OrgProfile> = {}): OrgProfile => ({
  id: "p-retail", name: "Retail invoices", issuer: "le-seller", buyer: "le-retail", payer: "le-retail", recipient: "", path: "external_invoice", currency: "USD", state: "active", ...over,
});
const profiles = [profile(), profile({ id: "p-off", state: "retired" }), profile({ id: "p-none", path: "none" }), profile({ id: "p-noissuer", issuer: "" }), profile({ id: "p-chargeback", path: "internal_chargeback" })];
const today = "2026-12-12";

test("the parties check compares the contract customer and seller with the profile's buyer and issuer", () => {
  assert.equal(partiesCheck(profile(), "le-retail", "le-seller"), "match");
  assert.equal(partiesCheck(profile(), "le-other", "le-seller"), "customer");
  assert.equal(partiesCheck(profile(), "le-retail", "le-other"), "seller");
  assert.equal(partiesCheck(profile(), "le-other", ""), "both", "an empty seller never matches: capture needs the seller to be the issuer");
  assert.equal(partiesCheck(undefined, "le-retail", "le-seller"), "no_profile");
  assert.equal(partiesCheck(profile({ state: "retired" }), "le-retail", "le-seller"), "inactive");
  assert.equal(partiesCheck(profile({ path: "none" }), "le-retail", "le-seller"), "path");
  assert.equal(partiesCheck(profile({ issuer: "" }), "le-retail", ""), "no_issuer");
  assert.equal(partiesCheck(profile({ path: "internal_chargeback" }), "le-retail", "le-seller"), "path", "internal chargeback is not supported by this flow yet");
  assert.equal(partiesCheck(profile(), "", "le-seller"), "no_customer");
  assert.deepEqual(chargeableProfiles(profiles).map((p) => p.id), ["p-retail"]);
});

test("choosing a billing profile fills in its buyer and issuer as customer and seller", () => {
  const v = withProfile(termsDefaults(undefined), profile());
  assert.equal(v.customer, "le-retail");
  assert.equal(v.seller, "le-seller");
  assert.deepEqual(termsProblems({ ...v, provider_ref: "ref-1", rationale: "x" }, profiles), {});
});

test("terms refuse a customer or seller that the billing profile does not name, before sending", () => {
  const v = { ...withProfile(termsDefaults(undefined), profile()), provider_ref: "ref-1" };
  assert.equal(termsProblems({ ...v, customer: "le-other" }, profiles).parties, "customer");
  assert.equal(termsProblems({ ...v, seller: "le-other" }, profiles).parties, "seller");
  assert.equal(termsProblems({ ...v, seller: "le-retail" }, profiles).seller, "same");
  assert.equal(termsProblems({ ...v, profile: "p-off" }, profiles).parties, "inactive");
  assert.equal(termsProblems({ ...v, profile: "" }, profiles).parties, "no_profile");
  assert.equal(termsProblems({ ...v, provider_ref: "has space" }, profiles).provider_ref, "id");
  assert.equal(termsProblems({ ...v, components: [] }, profiles).components, "none");
});

test("component rules follow the organization registry", () => {
  const seen = new Set<string>();
  assert.equal(componentProblem({ id: "cloud", kind: "provider_charge", payer: "seller", billable: true }, "resale", seen), "");
  assert.equal(componentProblem({ id: "cloud", kind: "provider_charge", payer: "customer", billable: true }, "resale", seen), "billable_payer");
  assert.equal(componentProblem({ id: "cloud", kind: "provider_charge", payer: "none", billable: false }, "resale", seen), "payer_missing");
  assert.equal(componentProblem({ id: "cloud", kind: "provider_charge", payer: "seller", billable: false }, "direct", seen), "direct_payer");
  assert.equal(componentProblem({ id: "cloud", kind: "provider_charge", payer: "customer", billable: true }, "direct", seen), "direct_billable");
  assert.equal(componentProblem({ id: "cloud", kind: "provider_charge", payer: "customer", billable: false }, "direct", seen), "");
  assert.equal(componentProblem({ id: "fee", kind: "seller_service", payer: "customer", billable: false }, "resale", seen), "");
  assert.equal(componentProblem({ id: "a,b", kind: "seller_service", payer: "none", billable: true }, "resale", seen), "id");
  assert.equal(componentProblem({ id: "x", kind: "other", payer: "none", billable: true }, "resale", seen), "kind");
  assert.equal(componentProblem({ id: "cloud", kind: "seller_service", payer: "none", billable: true }, "resale", new Set(["cloud"])), "repeated");
});

test("the terms payload uses the server's component tuples", () => {
  const v = { ...withProfile(termsDefaults(undefined), profile()), provider_ref: "ref-1", rationale: "r" };
  assert.equal(componentsText(v), "cloud-usage,provider_charge,le-seller,true;managed-service,seller_service,,true");
  assert.deepEqual(termsBody("ct-retail", v), {
    contract: "ct-retail", provider_ref: "ref-1", customer: "le-retail", seller: "le-seller", path: "resale",
    components: "cloud-usage,provider_charge,le-seller,true;managed-service,seller_service,,true",
  });
  const direct = { ...v, path: "direct", components: [{ id: "cloud", kind: "provider_charge", payer: "customer" as const, billable: false }] };
  assert.equal(componentsText(direct), "cloud,provider_charge,le-retail,false");
  assert.equal(defaultComponents().length, 2);
});

const start = (over: Partial<StartValues> = {}): StartValues => ({ ...startDefaults(today, "p-retail"), name: "Retail managed cloud", rationale: "start", ...over });

test("the start checks known terms against the chosen billing profile before sending", () => {
  const known = { customer: "le-retail", seller: "le-seller", source: "pending_terms" as const };
  assert.deepEqual(startProblems(start(), today, profiles, known), {});
  assert.equal(startProblems(start(), today, profiles, { ...known, customer: "le-other" }).parties, "customer");
  assert.equal(startProblems(start(), today, profiles, { ...known, seller: "" }).parties, "seller");
  assert.equal(startProblems(start({ profile: "p-off" }), today, profiles, known).parties, "inactive");
});

test("without readable terms the proposer confirms the profile's buyer and issuer", () => {
  assert.equal(startProblems(start(), today, profiles, null).confirmed, "confirm");
  assert.deepEqual(startProblems(start({ confirmed: true }), today, profiles, null), {});
  assert.equal(startProblems(start({ profile: "p-noissuer", confirmed: true }), today, profiles, null).parties, "no_issuer");
});

test("start dates, term and name follow the server's rules", () => {
  const known = { customer: "le-retail", seller: "le-seller", source: "proposed_here" as const };
  assert.equal(startProblems(start({ from: "2026-12-11" }), today, profiles, known).from, "past");
  assert.equal(startProblems(start({ from: "2026-13-01" }), today, profiles, known).from, "format");
  assert.equal(startProblems(start({ from: "2040-01-01" }), today, profiles, known).from, "horizon");
  assert.equal(startProblems(start({ continuation: "fixed_term", term_end: "2026-12-12" }), today, profiles, known).term_end, "order");
  assert.equal(startProblems(start({ continuation: "fixed_term", term_end: "" }), today, profiles, known).term_end, "format");
  assert.equal(startProblems(start({ name: " " }), today, profiles, known).name, "missing");
  assert.equal(startProblems(start({ name: "x".repeat(121) }), today, profiles, known).name, "long");
  assert.equal(startProblems(start({ name: "a\nb" }), today, profiles, known).name, "control");
  assert.equal(startProblems(start({ rationale: "" }), today, profiles, known).rationale, "missing");
  assert.equal(startProblems(start({ profile: "" }), today, profiles, known).profile, "choose");
});

test("the start payload names the profile and sends a term end only for a fixed term", () => {
  assert.deepEqual(startBody("ct-retail", start()), { contract: "ct-retail", name: "Retail managed cloud", profile: "p-retail", from: today, continuation: "until_ended", billing_cycle: "monthly" });
  assert.equal(startBody("ct-retail", start({ continuation: "fixed_term", term_end: "2027-12-01" })).term_end, "2027-12-01");
  assert.equal(startBody("ct-retail", start({ term_end: "2027-12-01" })).term_end, undefined);
});

const termsRow = (over: Record<string, unknown> = {}) => ({ kind: "terms", state: "proposed", digest: "d1", proposer: "u1", terms: { revision: 1, customer: "le-retail", seller: "le-seller" }, ...over });

test("an unstarted contract read gives proposals, rights and the known terms", () => {
  const u = unstartedOf({ revision: "41", lifecycle: false, viewer_rights: { operate_contract_lifecycle: true, approve_contract_changes: false }, proposals: [termsRow()] });
  assert.equal(u.state, "open");
  assert.deepEqual(knownTerms(u, undefined), { customer: "le-retail", seller: "le-seller", source: "pending_terms" });
  assert.equal(termsOffer(u), "pending");
  assert.equal(startOffer(u), "terms_first", "a first terms revision must be approved before a start");
  const d = unstartedDetail("ct-retail", today, u);
  assert.equal(d.contract.id, "ct-retail");
  assert.equal(d.revision, "41");
  assert.equal(d.proposals.length, 1);
  assert.equal(d.viewer_rights.approve_contract_changes, undefined);
  assert.equal(unstartedOf({ lifecycle: true, revision: "1" }).state, "started");
});

test("offers follow rights, pending proposals and whether the contract exists", () => {
  const open = unstartedOf({ revision: "1", viewer_rights: { operate_contract_lifecycle: true }, proposals: [] });
  assert.equal(termsOffer(open), "offered");
  assert.equal(startOffer(open), "offered");
  const viewer = unstartedOf({ revision: "1", viewer_rights: {}, proposals: [] });
  assert.equal(termsOffer(viewer), "no_right");
  assert.equal(startOffer(viewer), "no_right");
  const missing = { state: "missing" as const, revision: "1" };
  assert.equal(termsOffer(missing), "offered");
  assert.equal(startOffer(missing), "terms_first");
  const waiting = unstartedOf({ revision: "1", viewer_rights: { operate_contract_lifecycle: true }, proposals: [termsRow({ kind: "start", start: { profile: "p-retail", from: today } })] });
  assert.equal(startOffer(waiting), "pending");
  assert.equal(termsOffer(waiting), "start_pending", "new terms while a start waits would make the start stale");
  assert.deepEqual(knownTerms(waiting, undefined)?.source, "pending_start");
  const amend = unstartedOf({ revision: "1", viewer_rights: { operate_contract_lifecycle: true }, proposals: [termsRow({ terms: { revision: 2, customer: "le-retail", seller: "le-seller" } })] });
  assert.equal(startOffer(amend), "offered");
  assert.equal(startOffer(unstartedOf({ lifecycle: true })), "started");
  assert.equal(termsOffer(unstartedOf({ lifecycle: true })), "started");
});

test("terms proposed in this session are remembered per user and contract", () => {
  forgetTerms();
  rememberTerms("ws\u0000u1", "ct-retail", { customer: "le-retail", seller: "le-seller", profile: "p-retail" });
  assert.equal(recalled("ws\u0000u2", "ct-retail"), undefined);
  const kept = recalled("ws\u0000u1", "ct-retail");
  assert.equal(kept?.profile, "p-retail");
  const empty = unstartedOf({ revision: "1", viewer_rights: {}, proposals: [] });
  assert.deepEqual(knownTerms(empty, kept), { customer: "le-retail", seller: "le-seller", source: "proposed_here" });
  forgetTerms();
  assert.equal(recalled("ws\u0000u1", "ct-retail"), undefined);
});

test("refusals map to plain words, including self-approval", () => {
  assert.equal(refusalOf("contract.start_approve", "self", []), "self");
  assert.equal(refusalOf(startCommand, "refused", []), "terms_first");
  assert.equal(refusalOf(termsCommand, "stage", []), "terms_pending");
  assert.equal(refusalOf(termsCommand, "refused", []), "terms_limit");
  assert.match(ks.refusal("en", "terms_limit"), /limit/);
  assert.match(ks.refusal("en", "terms_first"), /limit/);
  assert.equal(refusalOf(startCommand, "conflict", []), "changed");
  assert.equal(refusalOf(startCommand, "invalid", ["from"]), "field");
  assert.equal(refusalOf(startCommand, "invalid", []), "reason");
  assert.equal(refusalOf(startCommand, "partial", []), "retry");
  assert.match(ks.refusal("en", "self"), /cannot approve/);
});

test("every copy table has English, Korean and Arabic", () => {
  for (const table of Object.values(startTables)) {
    for (const [key, words] of Object.entries(table)) {
      assert.equal(words.length, 3, key);
      if (key !== "fallback" || words[0]) for (const w of words) assert.ok(w.length > 0, key);
    }
  }
  for (const l of ["en", "ko", "ar"] as const) {
    assert.ok(ks.match(l, "A", "B").includes("A"));
    assert.ok(ks.mismatch(l, "customer", "A", "B").includes("A"));
    assert.ok(ks.proposeStart(l).length > 0);
  }
  assert.equal(ks.proposeStart("en"), "Propose contract start");
});

test("the start approval card shows everything the approval applies", () => {
  const [p] = contractDetailOf({ proposals: [{ kind: "start", state: "proposed", digest: "d", terms: { revision: 1 },
    start: { name: "Retail managed cloud", profile: "p-retail", revision: 1, from: "2027-01-01", continuation: "fixed_term", term_end: "2028-01-01",
      policy: { from: "2027-01-01", day_basis: "actual_days", suspended: "bill_suspended", remainder: "no_refund", grace_days: 60, billing_cycle: "quarterly" } } }] }).proposals;
  const facts = Object.fromEntries(startFacts("en", p));
  assert.equal(facts["Contract name"], "Retail managed cloud");
  assert.equal(facts["Runs"], "Fixed term");
  assert.match(facts["Takes effect"], /2027/);
  assert.match(facts["Term lapses from"], /2028/);
  assert.equal(facts["Billing cycle"], "Quarterly");
  assert.equal(facts["Day basis"], "Actual days");
  assert.ok(facts["Suspended days"] && !facts["Suspended days"].startsWith("Unknown"));
  assert.ok(facts["Unused remainder"] && !facts["Unused remainder"].startsWith("Unknown"));
  assert.equal(facts["Final grace period"], "60 days after the end");
  assert.deepEqual(startFacts("en", { ...p, kind: "terms" }), []);
  for (const l of ["ko", "ar"] as const) assert.equal(startFacts(l, p).length, 9);
});

test("the proposals read follows next pages", () => {
  const first = unstartedOf({ revision: "1", viewer_rights: {}, proposals: [termsRow()], next: "abcdabcdabcdabcd.1" });
  assert.equal(first.state === "open" && first.next, "abcdabcdabcdabcd.1");
  const all = withNextPage(first, unstartedOf({ revision: "1", viewer_rights: {}, proposals: [termsRow({ kind: "start", digest: "d2" })], next: "" }));
  assert.equal(all.state === "open" && all.proposals.length, 2);
  assert.equal(all.state === "open" && all.next, "");
  assert.equal(proposalsPath("c 1", ""), "/contracts/c%201/proposals");
  assert.equal(proposalsPath("c1", "abcdabcdabcdabcd.1"), "/contracts/c1/proposals?after=abcdabcdabcdabcd.1");
});
