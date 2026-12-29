import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { AccountCost } from "./PortfolioAccountCost";
import type { Account } from "./portfolio-model";

const fact = {
  ServiceProviderName: "Nebius", ServiceName: "GPU Compute", ServiceCategory: "Compute",
  SkuId: "gpu-h100-sxm", ResourceId: "pool-1", BilledCost: 110197725,
  ConsumedQuantity: 400719, ConsumedUnit: "GPU-hour", Tags: { team: "training" },
};
function render(Facts: Account["Facts"], first = false) {
  const row = {
    Account: "G02-nebius", Customer: "Mirae Logistics", Owner: "G02", Service: "Nebius",
    Name: "Nebius", Cost: fact.BilledCost, Prior: 101631750, Reference: "receipt-id",
    Version: "1.2", Facts,
  } as Account;
  return renderToStaticMarkup(
    <AccountCost row={row} t={en => en} month="2026-02" first={first} showProvider />,
  );
}

test("one account shows the total once and retains usage, tags and source", () => {
  const text = render([fact]);
  assert.equal(text.split("1,101,977.25").length, 2);
  assert.equal(text.split("Nebius").length, 2);
  for (const value of ["+85,659.75", "400,719 GPU-hour", "training", "gpu-h100-sxm", "pool-1", "FOCUS 1.2", "receipt-id"])
    assert.ok(text.includes(value), value);
  assert.doesNotMatch(text, /<details open/);
});

test("multiple lines preserve different units, billed amounts and tag states", () => {
  const text = render([
    { ...fact, BilledCost: 110197225, Tags: null },
    { ...fact, ConsumedQuantity: 0.00125, ConsumedUnit: "GB", BilledCost: 500, Tags: {} },
  ], true);
  for (const value of ["400,719 GPU-hour", "0.00125 GB", "1,101,972.25", "5.00", "Tags unavailable", "Untagged"])
    assert.ok(text.includes(value), value);
  assert.doesNotMatch(text, /Previous month|Cost change/);
  assert.match(render([{ ...fact, BilledCost: 505 }]), /5\.05/);
  assert.match(render([]), /No usage details available/);
});
