import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { AllocationAmounts, CostEvidence } from "./PortfolioEvidence";
import { invoiceForLine, type Line, type Panel, type View } from "./portfolio-model";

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
function render(extra: Partial<View>, base?: number) {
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
      <AllocationAmounts p={p} row={row} base={base} />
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

test("only the issued base and applied total determine the displayed correction", () => {
  const data = { Phase: "issued", Evidence: { a: meter } };
  assert.match(render(data, 57225), /Original charge.*572.25.*Applied correction.*−1.00.*571.25/);
  assert.doesNotMatch(render(data, row.Charge), /Applied correction|Original charge/);
});

test("one contract with multiple invoices binds only the matching settlement line", () => {
  const line = { ...row, ID: "AI", Owner: "customer" } as Line;
  const doc = { Month: "2026-01", Account: row.Account, Contract: row.Contract,
    Customer: line.Owner, Number: "doc-a", Digest: "a", Service: line.ID, Total: row.Charge };
  const view = { Month: doc.Month, Detail: { ID: line.Owner }, Invoices: [
    { ...doc, Account: "b", Number: "doc-b" }, doc
  ] } as View;
  assert.equal(invoiceForLine(view, line)?.Number, "doc-a");
  assert.equal(invoiceForLine(view, { ...line, Account: "b" })?.Number, "doc-b");
  for (const change of [{ Owner: "other" }, { ID: "GPU" }, { Contract: "other" }, { Charge: 300 }])
    assert.equal(invoiceForLine(view, { ...line, ...change }), undefined);
  assert.equal(invoiceForLine({ ...view, Month: "2026-02" }, line), undefined);
  assert.equal(invoiceForLine({ ...view, Invoices: [...view.Invoices!, ...view.Invoices!] }, line), undefined);
});
