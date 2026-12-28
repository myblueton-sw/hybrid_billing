import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { compareHeader, datasets, digest } from "./focus-header";
import { conditionLabel } from "./focus-conditions";

test("S03 reads the pinned 1.5 catalogue and localizes operating conditions", () => {
  const file = readFileSync(new URL("../../../../../../../packages/contracts/focus/1.5.json", import.meta.url));
  assert.equal(createHash("sha256").update(file).digest("hex"), digest);
  assert.deepEqual(
    datasets.filter((d) => d.preview).map((d) => d.id),
    ["SkuPrice"],
  );
  for (const d of datasets) {
    for (const key of [d.requires, ...d.columns.flatMap((c) => c.when)].filter(Boolean)) {
      for (const l of ["ko", "en", "ar"] as const) assert.ok(conditionLabel(l, key));
    }
    const result = compareHeader(d, d.columns.map((c) => c.id).join("\t"), {});
    assert.deepEqual(result, {
      observed: d.columns.length,
      duplicates: 0,
      unsupported: 0,
      extensions: 0,
      mandatory: [],
      required: [],
      unresolved: [],
    });
  }
});
test("conditional obligations distinguish unknown from false and require joint conditions", () => {
  const d = datasets[0];
  const check = (flags: Record<string, boolean>) => compareHeader(d, "BilledCost", flags)!;
  const ids = (cols: typeof d.columns) => cols.map((c) => c.id);
  assert.equal(check({}).mandatory.length, 20);
  assert.ok(ids(check({}).unresolved).includes("PrincipalId"));
  assert.ok(!ids(check({ RequesterAttribution: false }).unresolved).includes("PrincipalId"));
  assert.ok(ids(check({ RequesterAttribution: true }).required).includes("PrincipalId"));
  assert.ok(!ids(check({ ConsumptionCurrency: true }).required).includes("PricingCurrencyListUnitPrice"));
  assert.ok(ids(check({ ConsumptionCurrency: true, UnitPricing: true }).required).includes("PricingCurrencyListUnitPrice"));
  assert.ok(!ids(check({}).mandatory).includes("AvailabilityZone"));
});
test("private names stay out of diagnostics and input has a finite bound", () => {
  for (const raw of [
    "",
    "  ",
    "BillingAccountId\nBilledCost",
    "A\rB",
    "A,,B",
    "A, B",
    "x".repeat(129),
    "A,".repeat(256) + "B",
    "a".repeat(16385),
  ])
    assert.equal(compareHeader(datasets[0], raw, {}), null);
  const r = compareHeader(datasets[0], "BilledCost,BilledCost,privateName,x_internal", {})!;
  assert.equal(r.duplicates, 1);
  assert.equal(r.extensions, 1);
  assert.equal(r.unsupported, 1);
  assert.doesNotMatch(JSON.stringify(r), /privateName|x_internal/);
});
