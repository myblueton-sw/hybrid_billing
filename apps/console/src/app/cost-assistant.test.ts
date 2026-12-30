import test from "node:test";
import assert from "node:assert/strict";
import { checkedAnswer, type Evidence } from "./cost-assistant";

const top = { key: ["Compute"] as [string], sum: "15" };
const e: Evidence = {
  query: {
    connections: ["one"],
    revision: 2,
    time: { from: "start", until: "end" },
    filters: { BillingCurrency: ["USD"], BillingMonth: ["2026-01"] },
  },
  part: { groups: [top], sum: "15", unit: "USD", buckets: [{ sum: "15" }] },
  snapshot: "pin",
};
const response = {
  snapshot: "pin",
  partitions: [e.part],
  releases: [{ connection: "one", revision: 2, start: "start", end: "end" }],
  assistant: {
    month: "2026-01",
    scenario: null,
    top,
    focus: null,
    check: null,
    change: null,
    nextSeven: null,
  },
};

test("source evidence must survive inference intact", () => {
  assert.equal(checkedAnswer(e, response), response.assistant);
  const changes = [
    { snapshot: "old" },
    { releases: [] },
    ...[
      { revision: 1 },
      { connection: "two" },
      { start: "x" },
      { end: "y" },
    ].map((x) => ({ releases: [{ ...response.releases[0], ...x }] })),
    ...[{ unit: "EUR" }, { sum: "0" }, { groups: [] }, { buckets: [] }].map(
      (x) => ({ partitions: [{ ...e.part, ...x }] }),
    ),
    ...[
      { month: "2025-01" },
      { nextSeven: "NaN" },
      { top: { ...top, sum: "20" } },
    ].map((x) => ({ assistant: { ...response.assistant, ...x } })),
  ];
  for (const patch of changes)
    assert.throws(() => checkedAnswer(e, { ...response, ...patch }));
});

import { sample, verifyComparison, checkedUpload } from "./scenario";

test("estimates bind to quoted prices, source digest and three months", () => {
  const offer = { ...sample };
  const item = { hourly: "1", cost: "2208", savings: "-2208" };
  const result = {
    offer,
    hours: 2208,
    baseline: "0",
    avoided: "0",
    unused: "2208",
    ri: item,
    sp: item,
  };
  verifyComparison(offer, result);
  assert.throws(() => verifyComparison({ ...offer, ri: "0.01" }, result));
  assert.throws(() => verifyComparison(offer, { ...result, hours: 0 }));
  assert.throws(() =>
    verifyComparison(offer, { ...result, ri: { ...item, savings: "NaN" } }),
  );
  const summary = {
    rows: 23000,
    months: ["2026-07", "2026-08", "2026-09"],
    total: "15",
    monthly: ["5", "5", "5"],
    affiliates: Array.from({ length: 5 }, (_, i) => ({
      name: String(i),
      amounts: ["1", "1", "1"],
    })),
  };
  const upload = { summary, snapshot: "pin", assistant: response.assistant };
  assert.equal(checkedUpload(upload, "pin").summary.total, "15");
  assert.throws(() => checkedUpload(upload, "stale"));
  assert.throws(() =>
    checkedUpload({ ...upload, summary: { ...summary, rows: 22999 } }, "pin"),
  );
});
