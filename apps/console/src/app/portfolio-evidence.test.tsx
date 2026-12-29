import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { AllocationAmounts, CostEvidence } from "./PortfolioEvidence";
import type { Panel, View } from "./portfolio-model";

const row = { Account: "a", Contract: "c", Cost: 50553, Charge: 57125 };
const meter = {
  Direct: 45958,
  Shared: 4595,
  Rate: 0,
  Product: "Functions",
  Unit: "calls",
  Linked: "sub",
  Tag: "",
  Used: 193508,
  SharedUnits: 19348,
  Manual: false,
};
function render(extra: Partial<View>) {
  const p: Panel = {
    names: {},
    params: new URLSearchParams(),
    href: () => "",
    screen: "S04",
    t: (en: string) => en,
    data: { Profile: "msp", Phase: "open", ...extra } as View,
  };
  return renderToStaticMarkup(
    <>
      <AllocationAmounts p={p} row={row} />
      <CostEvidence p={p} row={row} />
    </>,
  );
}

test("allocation detail keeps source, charge, cost, monthly policy and zero rate distinct", () => {
  const text = render({
    SourceAccounts: { a: "parent" },
    Policy: "usage",
    Evidence: { a: meter },
  });
  for (const value of [
    "Allocated cost",
    "505.53",
    "Calculated charges",
    "571.25",
    "459.58",
    "45.95",
    "By usage",
    "Monthly default",
    "parent",
    "0%",
  ])
    assert.ok(text.includes(value), value);
});

test("scoped evidence takes precedence and missing evidence is not inferred", () => {
  const scoped = render({
    Policy: "usage",
    Evidence: { a: { ...meter, Method: "equal", Scope: "line" } },
  });
  assert.match(scoped, /Equal per customer · Service in contract/);
  assert.doesNotMatch(scoped, /Monthly default/);
  assert.doesNotMatch(
    render({ Policy: "usage" }),
    /Direct cost|Shared cost|By usage/,
  );
  assert.doesNotMatch(
    render({ Profile: "personal" }),
    /571.25|Calculated charges/,
  );
});

test("the allocation calculation shows each total once and treats issued adjustments separately", () => {
  const data = { Evidence: { a: { ...meter, Rate: 13 } } };
  const open = render(data);
  assert.equal(open.split("505.53").length, 2);
  assert.equal(open.split("571.25").length, 2);
  assert.match(open, /Contract markup.*13%.*\+65\.72/);
  const issued = render({ ...data, Phase: "issued" });
  assert.match(issued, /Markup and corrections.*\+65\.72/);
  assert.doesNotMatch(issued, /Calculated charges/);
});
