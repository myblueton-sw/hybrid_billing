import { test } from "node:test";
import assert from "node:assert/strict";
import { AdminError } from "../../../../service/admin";
import { f } from "./copy";
import { appliedEntry, converted, offsetText, postingAmounts, problemOf, quantumOf, viewOf, views, type Problem } from "./model";
import { entry, posting, snapshot } from "./fixtures";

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
