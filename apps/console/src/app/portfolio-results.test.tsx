import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup as render } from "react-dom/server";
import { chargeLabel, labels } from "./portfolio-model";
import { Summary } from "./PortfolioFacts";
import type { Panel } from "./portfolio-model";
import { Grid, num } from "./PortfolioTable";
import { DetailDrawer } from "./PortfolioWorkspace";

const t = (label: string) => label;
function results(ids: string[], total?: number) {
  return render(<Grid t={t} title="Accounts" head={["Account", "2026-02 USD"]}
    rows={ids.map(id => ({ id, cells: [<a href={"#" + id}>{id}</a>, num(12345)] }))}
    total={total}
  />);
}

test("a single result retains the action, field labels and original currency", () => {
  const html = results(["G02"]);
  assert.match(html, /<dl class="pf-record"/);
  assert.match(html, /href="#G02"/);
  assert.match(html, /2026-02 USD/);
  assert.match(html, /123.45/);
  assert.doesNotMatch(html, /<table/);
});

test("empty, comparison and last-page results keep distinct semantics", () => {
  assert.match(results([]), /role="status"/);
  assert.match(results(["C1", "C2"]), /<table/);
  assert.match(results(["C21"], 21), /<table/);
});

test("one document shows its own details without opening a modal", () => {
  const html = render(<DetailDrawer title="INV-3" subtitle="Contract 1" t={t}>
    <details><summary>History</summary></details>
  </DetailDrawer>);
  assert.match(html, /INV-3/);
  assert.match(html, /Contract 1/);
  assert.doesNotMatch(html, /<dialog|<aside|<button|details open/);
});

test("settlement and invoice status preserve the scope of customer charges", () => {
  assert.equal(labels("msp", t).B08, "Monthly settlement");
  assert.equal(labels("msp", t).open, "Not settled");
  assert.equal(chargeLabel(t, "open"), "Calculated charges");
  assert.equal(chargeLabel(t, "settled", true), "Calculated charges in scope");
  assert.equal(chargeLabel(t, "issued", true), "Matching charges");
  assert.equal(chargeLabel(t, "issued"), "Charges");
});

test("list search uses matching amounts while customer detail keeps the full margin", () => {
  const p = {
    t, screen: "O03", params: new URLSearchParams("manager=OPS-01"),
    data: {
      Profile: "msp", Phase: "open", Month: "2026-02",
      Summary: { Cost: 80000, Charge: 90000 },
      Filtered: { Cost: 30000, Charge: 32000 },
    },
  } as unknown as Panel;
  const list = render(<Summary {...p} />);
  assert.match(list, /320\.00/);
  assert.match(list, /20\.00 /);
  assert.doesNotMatch(list, /900\.00/);
  const detail = render(<Summary {...p} data={{...p.data, Detail: {
    Cost: 53406, Charge: 57612, Prior: 46579,
  } as Panel["data"]["Detail"]}} />);
  assert.match(detail, /576\.12/);
  assert.match(detail, /42\.06/);
  assert.match(detail, /465\.79/);
  assert.doesNotMatch(detail, /320\.00/);
});
