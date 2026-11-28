import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

test("the exact value is absent from the markup unless permitted, and marks replace missing values", async () => {
  const { Amount } = await import("./Amount");
  const exact = "12.3456789";
  const leaky = (exactPermitted: unknown) => renderToStaticMarkup(createElement(Amount, { l: "en", input: { meaning: "internal-cost", currency: "USD", value: { kind: "decimal", display: "12.35", rounded: true }, exactPermitted, exact } as never }));
  const hidden = leaky(false);
  for (const flag of [false, "false", 1, "true", undefined]) assert.equal(leaky(flag).includes(exact), false, String(flag));
  assert.match(hidden, /exact value in permitted detail/);
  const shown = renderToStaticMarkup(createElement(Amount, { l: "en", input: { meaning: "internal-cost", currency: "USD", value: { kind: "decimal", display: "12.35", rounded: true }, exactPermitted: true, exact } }));
  assert.ok(shown.includes(exact));
  const marked = renderToStaticMarkup(createElement(Amount, { l: "ar", input: { meaning: "allocation", currency: "KRW", value: { kind: "mark", mark: "not-aggregated" }, exactPermitted: false } }));
  assert.match(marked, /data-mark="not-aggregated"/);
  assert.equal(/>0</.test(marked), false);
  const negative = renderToStaticMarkup(createElement(Amount, { l: "ar", input: { meaning: "sales-final", currency: "USD", value: { kind: "decimal", display: "-1,200.50", rounded: false }, exactPermitted: false } }));
  assert.match(negative, /<bdi dir="ltr" class="amount-value">-1,200.50<\/bdi>/);
});
