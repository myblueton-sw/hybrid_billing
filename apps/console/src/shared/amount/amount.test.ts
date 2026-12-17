import { test } from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { amountText, normalizeDisplay, plausibleRounding, representationEqual, zeroEquivalent, type AmountInput, type Axes } from "./amount-model";
import { bases, meanings, words } from "./copy";

test("nine meanings and four cost bases are distinct in every language", () => {
  for (const i of [0, 1, 2] as const) {
    assert.equal(new Set(Object.values(meanings).map((w) => w[i])).size, 9);
    assert.equal(new Set(Object.values(bases).map((w) => w[1])).size, 4);
  }
});

// @ts-expect-error a cost basis is valid only on a provider meaning
const wrongAxis: Axes = { meaning: "sales-final", costBasis: "billed" };
const rightAxis: Axes = { meaning: "provider-final", costBasis: "effective" };

test("the cost basis is typed to provider meanings", () => {
  assert.ok(wrongAxis && rightAxis);
});

test("representation equivalence compares strings, never numbers", () => {
  assert.equal(representationEqual("0.10", "0.1"), true);
  assert.equal(representationEqual("1,234.50", "1234.5"), true);
  assert.equal(representationEqual("١٬٢٣٤٫٥٠", "1234.5"), true);
  assert.equal(representationEqual("1.234,50", "1234.5", true), true);
  assert.equal(representationEqual("-0", "0"), true);
  assert.equal(representationEqual("12.35", "12.346"), false);
  assert.deepEqual(normalizeDisplay("0.00"), { negative: false, int: "0", frac: "" });
  assert.equal(zeroEquivalent("0.00"), true);
  assert.equal(zeroEquivalent("-0"), true);
});

test("a plausible rounding is truncation or one unit up, by string increment", () => {
  assert.equal(plausibleRounding("12.35", "12.346"), true);
  assert.equal(plausibleRounding("12.34", "12.346"), true);
  assert.equal(plausibleRounding("99.99", "99.989"), true);
  assert.equal(plausibleRounding("100.00", "99.996"), true);
  assert.equal(plausibleRounding("12.36", "12.346"), false);
  assert.equal(plausibleRounding("98.1", "12.35"), false);
  assert.equal(plausibleRounding("12.3460", "12.346"), false);
  assert.equal(plausibleRounding("-12.35", "12.346"), false);
  assert.equal(plausibleRounding("12.35", "12.34"), false);
  assert.equal(plausibleRounding("13", "12"), false);
  assert.equal(plausibleRounding("12.35", "12.3400"), false);
  assert.equal(representationEqual("1.234٫5", "1234.5", true), true);
});

const base = (value: AmountInput["value"], extra: Partial<AmountInput> = {}): AmountInput => ({ meaning: "internal-cost", currency: "USD", value, exactPermitted: false, ...extra }) as AmountInput;

test("rounding is stated only from the service flag, and a disagreement is a mismatch", () => {
  assert.equal(amountText(base({ kind: "decimal", display: "12.35", rounded: false }), "en").notes.join(), "");
  assert.equal(amountText(base({ kind: "decimal", display: "12.35", rounded: true }), "en").notes.join(), "rounded-hidden");
  const permitted = (display: string, rounded: boolean, exact: string) => amountText({ meaning: "internal-cost", currency: "USD", value: { kind: "decimal", display, rounded }, exactPermitted: true, exact }, "en").notes.join();
  assert.equal(permitted("12.35", true, "12.346"), "rounded");
  assert.equal(permitted("12.35", false, "12.346"), "mismatch");
  assert.equal(permitted("0.10", true, "0.1"), "mismatch");
  assert.equal(permitted("98.1", true, "12.35"), "mismatch");
  assert.equal(permitted("12.35", false, "12.35"), "");
});

test("a zero without its basis is never shown as a plain zero, and missing pieces are named", () => {
  for (const z of ["0", "0.00", "-0"]) assert.equal(amountText(base({ kind: "decimal", display: z, rounded: false }), "en").notes.join(), "zero-unverified");
  assert.equal(amountText(base({ kind: "verified-zero", display: "12.50", basis: "b" }), "en").notes.join(), "mismatch");
  assert.equal(amountText(base({ kind: "verified-zero", display: "0", basis: "b" }), "en").verifiedBasis, "b");
  assert.equal(amountText({ meaning: "internal-cost", currency: "USD", value: { kind: "verified-zero", display: "0", basis: "b" }, exactPermitted: true, exact: "5" }, "en").notes.join(), "mismatch");
  assert.equal(amountText({ meaning: "internal-cost", currency: "USD", value: { kind: "verified-zero", display: "0", basis: "b" }, exactPermitted: true, exact: "0.000" }, "en").verifiedBasis, "b");
  assert.ok(/(?:^|[=(,:?[!&|{;]|\breturn)\s*\+\s*[A-Za-z_(]/m.test("  return +x;"));
  assert.equal(amountText(base({ kind: "decimal", display: "0.00", rounded: true }), "en").notes.join(), "zero-unverified,rounded-hidden");
  const p = (display: string, rounded: boolean, exact: string) => amountText({ meaning: "internal-cost", currency: "USD", value: { kind: "decimal", display, rounded }, exactPermitted: true, exact }, "en").notes.join();
  assert.equal(p("0", true, "12.5"), "mismatch");
  assert.equal(p("0.00", true, "0.004"), "rounded");
  const t = amountText({ value: { kind: "decimal", display: "5", rounded: false }, exactPermitted: false }, "en");
  assert.equal(t.meaning, words.noMeaning[0]);
  assert.equal(t.currency, words.noCurrency[0]);
});

test("a conversion missing any piece hides the converted value and names the missing pieces", () => {
  const full = { from: "USD", to: "KRW", rate: "1300.00", rateDate: "2026-10-31", snapshot: "FX-2026-10-31-01", value: "1,234,000", valueCurrency: "KRW" };
  const ok = amountText(base({ kind: "decimal", display: "949.23", rounded: false }, { conversion: full }), "en").conversion;
  assert.ok(ok && "line" in ok && ok.line.includes("1 USD = 1300.00 KRW"));
  for (const key of ["from", "to", "rate", "rateDate", "snapshot", "value"] as const) {
    const c = amountText(base({ kind: "decimal", display: "1", rounded: false }, { conversion: { ...full, [key]: undefined } }), "en").conversion;
    assert.ok(c && "missing" in c, key);
    assert.equal(JSON.stringify(c).includes("1,234,000") && key !== "value", false, key);
  }
  const crossed = amountText(base({ kind: "decimal", display: "1", rounded: false }, { conversion: { ...full, from: "EUR" } }), "en").conversion;
  assert.ok(crossed && "missing" in crossed);
  const noValueCurrency = amountText(base({ kind: "decimal", display: "1", rounded: false }, { conversion: { ...full, valueCurrency: undefined } }), "en").conversion;
  assert.ok(noValueCurrency && "missing" in noValueCurrency);
});

test("every digit run in the output comes from the input or the fixed copy, for varied input", () => {
  let seed = 7;
  const rand = (n: number) => ((seed = (seed * 1103515245 + 12345) % 2147483648), seed % n);
  const dec = () => `${rand(2) ? "-" : ""}${rand(99999)}.${rand(999)}`;
  for (let n = 0; n < 400; n++) {
    const input = { meaning: rand(3) ? "provider-final" : undefined, costBasis: rand(2) ? "billed" : undefined, currency: rand(5) ? "USD" : undefined, value: rand(4) === 0 ? { kind: "mark", mark: "not-aggregated" } : { kind: "decimal", display: dec(), rounded: rand(2) === 0 }, exactPermitted: rand(2) === 0, exact: dec(), conversion: rand(2) ? { from: "USD", to: "KRW", rate: dec(), rateDate: rand(3) ? "2026-10-31" : undefined, snapshot: "FX-1", value: dec(), valueCurrency: "KRW" } : undefined } as unknown as AmountInput;
    const given = JSON.stringify(input);
    for (const l of ["en", "ko", "ar"] as const) {
      const t = amountText(input, l);
      const out = JSON.stringify(t);
      for (const run of out.match(/\d+/g) ?? []) assert.ok(given.includes(run), `invented ${run}`);
    }
  }
});

test("no arithmetic is applied to amounts in the amount folder", async () => {
  for (const f of ["amount-model.ts", "Amount.tsx", "copy.ts"]) {
    const src = await readFile(new URL("./" + f, import.meta.url), "utf8");
    assert.equal(/\bNumber\(|parseFloat|parseInt|Math\.|Intl\.NumberFormat|toFixed/.test(src), false, f);
    assert.equal(/(?:^|[=(,:?[!&|{;]|\breturn)\s*\+\s*[A-Za-z_(]/m.test(src), false, f + " unary plus");
  }
});
