import { test } from "node:test";
import assert from "node:assert/strict";
import type { Explanation } from "../../../calculation/pages/billing-runs/explain-api";
import type { Detail } from "./adjustments-api";
import { postingScope, quoteEdit } from "./scoped-edit";

test("discount, charge, line target and account percentage keep exact signed changes", () => {
  const total = "9007199254740993.25";
  assert.deepEqual(quoteEdit("discount", "10", false, "100", total, "100", 2), {
    delta: "-10",
    after: "90",
    net: "9007199254740983.25",
  });
  assert.equal(
    quoteEdit("once", "1.25", false, "100", total, "100", 2)?.net,
    "9007199254740994.5",
  );
  assert.equal(
    quoteEdit("target_total", "97", false, "100", total, "100", 2)?.delta,
    "-3",
  );
  assert.equal(
    quoteEdit("discount", "2.5", true, "100", total, "200", 2)?.delta,
    "-5",
  );
  assert.equal(quoteEdit("once", "10", true, "10", "15", "10", 0)?.net, "16");
  for (const v of ["", "0", "-10", "100", "99.999", "100.01", "1e2"])
    assert.equal(quoteEdit("discount", v, false, "100", total, "100", 2), null);
  assert.equal(
    quoteEdit("discount", "5", true, "2.01", total, "2.01", 2),
    null,
  );
});

test("the posting scope binds the source and revision, excludes fee principal and never invents a service for a bundle", () => {
  const d = {
    period: "2027-01",
    contract: "contract",
    customer: "buyer",
    candidate: "run",
    candidate_digest: "hash",
    currency: "USD",
    source: "40",
    total: "39",
    lines: [
      { id: "one", amount: "15", adjusted: "14" },
      { id: "monthly-service-fee", amount: "25", adjusted: "25" },
    ],
  } as Detail;
  const layer = {
    candidate: "run",
    provider: "oci",
    account: "a",
    providerName: "Oracle",
  };
  const data = {
    period: d.period,
    top: {
      customer: d.customer,
      contract: d.contract,
      candidates: [{ id: "run", digest: "hash", total: "40", currency: "USD" }],
    },
    layers: [layer],
    bounds: { linesTruncated: [] },
    lines: {
      items: [{ ...layer, id: "one", service: "Compute" }],
      totals: { complete: true, count: 1 },
    },
  } as unknown as Explanation;
  assert.equal(postingScope(d, data)?.subtotal, "14");
  assert.equal(postingScope(d, data)?.rows.length, 1);
  for (const change of [
    { customer: "b" },
    { contract: "x" },
    { period: "2027-02" },
    { candidate_digest: "y" },
    { currency: "EUR" },
    { total: "38" },
  ])
    assert.equal(postingScope({ ...d, ...change }, data), null);
  assert.equal(postingScope(d, { ...data, withheld: true }), null);
  assert.equal(
    postingScope(d, {
      ...data,
      layers: [{ ...data.layers[0], account: "foreign" }],
    }),
    null,
  );
  d.lines[0].id = "bundle";
  assert.equal(postingScope(d, data), null);
  d.lines[0].charge = "monthly-bundle";
  assert.equal(postingScope(d, data)?.rows[0].bundle, true);
});

test("percentage uses the source and pinned rounding for each entry",()=>{
  assert.deepEqual(quoteEdit("discount","10",true,"79338.86","79338.86","79338.86",2,"half_even"),{delta:"-7933.89",after:"71404.97",net:"71404.97"});
  assert.equal(quoteEdit("discount","5",true,"71404.97","71404.97","79338.86",2,"half_even")?.delta,"-3966.94");
  assert.equal(quoteEdit("discount","10",true,"2.05","2.05","2.05",2,"half_even")?.delta,"-0.2");
  assert.equal(quoteEdit("discount","10",true,"2.05","2.05","2.05",4,"half_even")?.delta,"-0.205");
});
