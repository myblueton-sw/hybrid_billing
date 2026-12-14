import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { f } from "./copy";
import { appliedEntry, converted, offsetText, postingAmounts, problemOf, quantumOf, viewOf, views, type Problem } from "./model";
import { entry, posting, rawCandidate, rawFx, snapshot } from "./fixtures";
import { convertedOf, recordedFxOf } from "./conversion-api";
import { componentsOf, fxReasons, shownCode, shownOf, totalsOf } from "./conversion-model";
import { cv } from "./conversion-copy";

const err = (code: string, failure = "unavailable") => new AdminError(failure as never, [], 0, "", code, "req-1");

test("every FX read refusal maps to one problem with a next action in en, ko and ar", () => {
  const cases: [unknown, Problem][] = [
    [err("unauthenticated", "unauthenticated"), "signed_out"], [err("csrf_refused"), "signed_out"], [err("permission_denied", "denied"), "denied"],
    [err("unsupported_command"), "not_found"], [err("invalid_request", "invalid"), "invalid"], [err("dependency_unavailable", "busy"), "stopped"],
    [err("authority_unavailable"), "authority"], [err("rate_limited", "limited"), "limited"], [err(""), "unavailable"], [new Error("x"), "unavailable"],
  ];
  for (const [e, want] of cases) assert.equal(problemOf(e), want);
  for (const p of new Set(cases.map((c) => c[1]))) {
    const texts = (["en", "ko", "ar"] as const).map((l) => f.problem(l, p));
    assert.equal(new Set(texts).size, 3, p);
    assert.ok(texts.every((s) => s.length > 20 && s !== p), p);
  }
});

test("the applied rate is the one billing rate entry for the customer and pair", () => {
  const one = appliedEntry(snapshot(), "USD", "KRW", "acme");
  assert.equal(one.state, "one");
  assert.equal(one.state === "one" && one.entry.salesRate, "1364.0050");
  const noise = [entry({}, { id: "acct", purpose: "accounting" }), entry({ kind: "held", reason: "no_rate_recorded" }, { id: "held", customer: "other" }), entry({}, { id: "jpy", source: "JPY" }), entry()];
  assert.equal(appliedEntry(snapshot(noise), "USD", "KRW", "acme").state, "one");
  assert.deepEqual(appliedEntry(snapshot([entry(), entry({}, { id: "n2", contract: "c2" })]), "USD", "KRW", "acme"), { state: "several", count: 2 });
  assert.deepEqual(appliedEntry(snapshot([entry({ kind: "held" })]), "USD", "KRW", "acme"), { state: "none" });
  assert.deepEqual(appliedEntry(snapshot(), "USD", "KRW", "other"), { state: "none" });
});

test("each posting line amount carries its own currency", () => {
  const p = posting();
  assert.deepEqual(postingAmounts(p, p.lines[0]), [
    { part: "source", currency: "USD", amount: "900.00" },
    { part: "billing", currency: "KRW", amount: "1215000" },
    { part: "accounting", currency: "EUR", amount: "840.12" },
  ]);
  assert.equal(converted(p), true);
  assert.equal(converted({ ...p, sourceCurrency: "KRW" }), false);
});

test("helpers keep exact strings and stable views", () => {
  assert.deepEqual(quantumOf(["KRW:1", "USD:0.01"]), [{ currency: "KRW", quantum: "1" }, { currency: "USD", quantum: "0.01" }]);
  assert.equal(offsetText(540), "UTC+09:00");
  assert.equal(offsetText(-210), "UTC-03:30");
  assert.equal(offsetText(0), "UTC+00:00");
  assert.equal(viewOf("postings"), "postings");
  assert.equal(viewOf("bogus"), "overview");
  assert.equal(viewOf(null), "overview");
  for (const v of views) assert.equal(new Set((["en", "ko", "ar"] as const).map((l) => f.view(l, v))).size, 3);
});

const charge = convertedOf(rawCandidate())!;

test("rated and billed are two labelled totals, each in its own currency, never summed (Q8)", () => {
  const [rated, billed] = totalsOf(charge);
  assert.deepEqual(rated, { part: "rated", amount: "900.00", currency: "USD" });
  assert.deepEqual(billed, { part: "billed", amount: "1215045", currency: "KRW" });
  assert.equal(totalsOf(charge).length, 2);
  for (const l of ["en", "ko", "ar"] as const) {
    assert.notEqual(cv.rated(l), cv.billed(l, "msp"), l);
    assert.notEqual(cv.billed(l, "msp"), cv.billed(l, "single_enterprise"), l);
    assert.ok(!cv.lead(l).includes("+"), l);
  }
});

test("spread, fee and rounding are three separate figures, none netted (Q1)", () => {
  const e = snapshot().entries[0];
  const k = componentsOf(charge, e, recordedFxOf(rawFx()));
  assert.deepEqual(k.spread, { quoted: "1350.50", sales: "1364.0050", spread: "0.0100", unit: 1, from: "USD", to: "KRW" });
  assert.deepEqual(k.fee, { rate: "0.001", total: { amount: "45", currency: "KRW" } });
  assert.deepEqual(k.rounding, { mode: "half_up", quantum: "1", amounts: { amount: "1", currency: "KRW" }, fees: { amount: "0", currency: "KRW" } });
  const withoutRun = componentsOf(charge, e, null);
  assert.deepEqual([withoutRun.fee.total, withoutRun.rounding.amounts, withoutRun.rounding.fees], [null, null, null]);
  assert.equal(withoutRun.fee.rate, "0.001");
  const fromRecord = componentsOf(charge, null, recordedFxOf(rawFx()));
  assert.equal(fromRecord.spread?.spread, "");
  assert.equal(fromRecord.spread?.sales, "1364.0050");
  assert.deepEqual(componentsOf(charge, null, null).spread, null);
});

test("every FX refusal reason, including mixed source currencies, has its own plain explanation and next step", () => {
  assert.ok(fxReasons.includes("source_currency_mixed"));
  for (const r of fxReasons) {
    const texts = (["en", "ko", "ar"] as const).map((l) => cv.reasonNext(l, r));
    assert.equal(new Set(texts).size, 3, r);
    assert.ok(texts.every((x) => x.length > 40), r);
  }
  assert.equal(new Set(fxReasons.map((r) => cv.reasonNext("en", r))).size, fxReasons.length);
  const mixed = cv.reasonNext("en", "source_currency_mixed");
  assert.match(mixed, /more than one currency/);
  assert.match(mixed, /Next: give each source currency its own pricing scope/);
  assert.deepEqual(fxReasons.map(shownCode), ["source_currency_mixed", "evidence_stale", "fx_snapshot_ambiguous", "fx_line_held", "unapproved_feed_rate"]);
  assert.ok(!/v10|fx_with/i.test(fxReasons.map((r) => cv.reasonNext("en", r)).join(" ")));
});

test("the charge list shows pages of fifty and says where it ends", () => {
  assert.deepEqual([shownOf(0, 1), shownOf(30, 1), shownOf(120, 1), shownOf(120, 3)], [0, 30, 50, 120]);
  assert.match(cv.shown("en", 50, false), /more below/);
  assert.match(cv.shown("en", 30, true), /end of list/);
});
