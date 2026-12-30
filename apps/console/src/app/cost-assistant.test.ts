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
