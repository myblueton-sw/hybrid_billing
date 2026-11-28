import { test } from "node:test";
import assert from "node:assert/strict";
import { scopeSignature } from "./scope-signature";

const q = (s: string) => new URLSearchParams(s);

test("every declared scope key and the fixed scope keys change the signature, and language does not", () => {
  const base = "scope=a&le=L1&customer=C1&contract=K1&period=2026-10&ccy=USD&asof=2026-10-31&profile=p&mode=synthetic&lang=en";
  const sig = scopeSignature("B08", ["scope", "le", "customer", "contract", "period", "ccy", "asof"], q(base));
  for (const [k, v] of [["customer", "C2"], ["contract", "K2"], ["asof", "2026-11-30"], ["le", "L2"], ["period", "2026-11"], ["ccy", "KRW"], ["scope", "b"]]) {
    const changed = q(base);
    changed.set(k, v);
    assert.notEqual(scopeSignature("B08", ["scope", "le", "customer", "contract", "period", "ccy", "asof"], changed), sig, k);
  }
  const lang = q(base);
  lang.set("lang", "ko");
  assert.equal(scopeSignature("B08", [], lang), scopeSignature("B08", [], q(base)));
  assert.equal(scopeSignature("B08", ["lang"], lang), scopeSignature("B08", ["lang"], q(base)));
});

test("unrelated parameters do not change the signature, and screen-specific aliases are canonical", () => {
  assert.equal(scopeSignature("B08", [], q("le=L1&view=runs&acc_after=x")), scopeSignature("B08", [], q("le=L1")));
  assert.equal(scopeSignature("U01", [], q("overview-period=2026-10")), scopeSignature("U01", [], q("period=2026-10")));
  assert.equal(scopeSignature("X", ["tenant"], q("tenant=t1")) === scopeSignature("X", ["tenant"], q("tenant=t2")), false);
});

test("a key a screen uses as its own object selection does not reset that screen", () => {
  assert.equal(scopeSignature("O03", ["contract", "le"], q("contract=K1&le=L1")), scopeSignature("O03", ["contract", "le"], q("contract=K2&le=L1")));
  assert.notEqual(scopeSignature("O03", ["contract", "le"], q("contract=K1&le=L1")), scopeSignature("O03", ["contract", "le"], q("contract=K1&le=L2")));
  assert.notEqual(scopeSignature("B08", ["contract"], q("contract=K1")), scopeSignature("B08", ["contract"], q("contract=K2")));
});

test("a row selection such as the P05 profile is not scope, and mode is keyed separately", () => {
  assert.equal(scopeSignature("P05", [], q("profile=a&le=L1")), scopeSignature("P05", [], q("profile=b&le=L1")));
  assert.equal(scopeSignature("B08", [], q("mode=synthetic")), scopeSignature("B08", [], q("mode=unconnected")));
});
