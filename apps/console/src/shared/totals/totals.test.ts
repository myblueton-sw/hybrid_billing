import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { totalsView, type RangeTotal } from "./totals-model";

const usd = (display: string) => ({ currency: "USD", amount: { meaning: "sales-final" as const, currency: "USD", value: { kind: "decimal" as const, display, rounded: false }, exactPermitted: false as const } });
const krw = (display: string) => ({ currency: "KRW", amount: { meaning: "sales-final" as const, currency: "KRW", value: { kind: "decimal" as const, display, rounded: false }, exactPermitted: false as const } });

test("page and selection totals stay separate ranges and each currency keeps its own line", () => {
  const v = totalsView([
    { range: "page", state: "ready", revision: "r7", audience: "internal", rows: 50, lines: [usd("10.00"), krw("1,000")] },
    { range: "selection", state: "ready", revision: "r7", audience: "internal", rows: 1200, lines: [usd("990.00")] },
  ]);
  assert.deepEqual(v.ranges.map((r) => [r.total.range, r.lines.map((x) => x.currency)]), [["page", ["USD", "KRW"]], ["selection", ["USD"]]]);
  assert.equal(v.separated, false);
});

test("a range whose aggregation is not ready is waiting and carries no amount", () => {
  const v = totalsView([{ range: "matching", state: "waiting" }]);
  assert.equal(v.ranges[0].total.state, "waiting");
  assert.deepEqual(v.ranges[0].lines, []);
});

test("a duplicated or mismatched currency withholds the range's lines", () => {
  const dup = totalsView([{ range: "page", state: "ready", revision: "r", audience: "a", rows: 2, lines: [usd("1.00"), usd("2.00")] }]);
  assert.deepEqual([dup.ranges[0].problems, dup.ranges[0].lines], [["duplicate-currency"], []]);
  const mis = totalsView([{ range: "page", state: "ready", revision: "r", audience: "a", rows: 1, lines: [{ ...usd("1.00"), currency: "EUR" }] }]);
  assert.deepEqual([mis.ranges[0].problems, mis.ranges[0].lines], [["currency-mismatch"], []]);
});

test("ranges on different revisions or disclosure scopes are marked as shown separately", () => {
  const base: RangeTotal = { range: "page", state: "ready", revision: "r1", audience: "internal", rows: 1, lines: [usd("1.00")] };
  assert.equal(totalsView([base, { ...base, range: "selection", revision: "r2" }]).separated, true);
  assert.equal(totalsView([base, { ...base, range: "selection", audience: "customer" }]).separated, true);
  assert.equal(totalsView([base, { range: "selection", state: "waiting" }]).separated, false);
});

test("the totals code does no arithmetic on amounts", () => {
  for (const file of ["totals-model.ts", "Totals.tsx"]) {
    const src = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.equal(/\breduce\(|parseFloat|Number\(|\+=|Math\./.test(src), false, file);
  }
});

test("currency codes compare without case or spaces", () => {
  const v = totalsView([{ range: "page", state: "ready", revision: "r", audience: "a", rows: 2, lines: [usd("1.00"), { ...usd("2.00"), currency: " usd" }] }]);
  assert.deepEqual(v.ranges[0].problems, ["duplicate-currency"]);
  const blank = totalsView([{ range: "page", state: "ready", revision: "r", audience: "a", rows: 1, lines: [{ ...krw("1"), currency: "" , amount: { ...krw("1").amount, currency: undefined } }] }]);
  assert.deepEqual(blank.ranges[0].problems, ["missing-currency"]);
});
