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

import { productSample } from "./product-sample";
import {
  rankingFor,
  drivers,
  peakIndex,
  aggregate,
  checkedReport,
  group,
  micros,
} from "./product-analysis";

test("six-provider CSV has complete daily resource histories", () => {
  const lines = productSample()
    .trimEnd()
    .split("\n")
    .slice(1)
    .map((line) => line.split(","));
  assert.equal(lines.length, 11040);
  assert.equal(new Set(lines.map((r) => r[0])).size, 6);
  assert.equal(new Set(lines.map((r) => r[1])).size, 10);
  assert.equal(new Set(lines.map((r) => r[0] + ":" + r[3])).size, 60);
  assert.equal(new Set(lines.map((r) => r[2] + ":" + r[8])).size, 11040);
  for (const r of lines)
    assert.equal(BigInt(r[11]) * micros(r[12]), micros(r[13]));
});

test("product totals bind to source, dates, exact residual savings and coverage", () => {
  const stream = {
    provider: "AWS",
    affiliate: "A",
    service: "Compute",
    sku: "S",
    resource: "R",
    region: "east",
    unit: "Hours",
    covered: 0,
    coverageChange: false,
    total: "92",
    daily: Array(92).fill("1"),
    monthly: ["31", "31", "30"],
    outlook: {
      month: "2026-10",
      validationMonth: "2026-09",
      validation: "30",
      daily: Array(31).fill("1"),
      total: "31",
      reason: "scope" as const,
      offers: [],
    },
    forecast: "7",
    volume: "1.005",
    rate: "-2",
    savings: "-0.995",
  };
  const r = {
    version: "product-v1",
    snapshot: "pin",
    currency: "USD",
    months: ["2026-07", "2026-08", "2026-09"],
    total: "92",
    streams: [stream],
    assistant: { ...response.assistant, nextSeven: "7" },
  };
  assert.equal(checkedReport(r, "pin"), r);
  const offline = {
    ...r,
    assistant: { ...r.assistant, focus: null, check: null },
  };
  assert.equal(rankingFor(offline, "다음 달 예측"), "forecast");
  assert.equal(rankingFor(offline, "توقع التكلفة"), "forecast");
  assert.equal(rankingFor(offline, "cost change"), "cost");
  assert.equal(rankingFor(offline, "RI and SP"), "commitments");
  assert.equal(
    rankingFor({ ...offline, ranking: "forecast" }, "cost"),
    "forecast",
  );
  assert.equal(
    rankingFor(
      { ...offline, assistant: { ...offline.assistant, focus: "cost" } },
      "forecast",
    ),
    "cost",
  );
  const plan = {
    name: "EC2 RI",
    size: "2",
    unit: "instances" as const,
    discount: 30,
    cost: "24",
    saving: "7",
  };
  const other = {
    name: "Compute SP",
    size: "0.02",
    unit: "budget" as const,
    discount: 22,
    cost: "28",
    saving: "3",
  };
  const eligible = {
    ...stream,
    service: "Amazon EC2",
    region: "ap-northeast-2",
    sku: "AWS-0-01",
    outlook: { ...stream.outlook, reason: null, offers: [plan, other] },
  };
  const included = checkedReport({ ...r, streams: [eligible] }, "pin").streams;
  assert.equal(aggregate(included).commitment, 7000000n);
  assert.equal(aggregate(included).forecast, 31000000n);
  assert.equal(aggregate(included).validation, 30000000n);
  assert.equal(aggregate([...included, stream]).after, 55000000n);
  assert.equal(aggregate([stream]).commitment, null);
  const loss = {
    ...eligible,
    outlook: {
      ...eligible.outlook,
      offers: [{ ...plan, cost: "32", saving: "-1" }],
    },
  };
  assert.equal(aggregate([loss]).commitment, 0n);
  assert.equal(aggregate([loss]).after, 31000000n);
  for (const patch of [
    { covered: 1 },
    { outlook: { ...eligible.outlook, total: "30" } },
    { outlook: { ...eligible.outlook, offers: [plan, plan] } },
    { outlook: { ...eligible.outlook, offers: [{ ...plan, cost: "25" }] } },
    { outlook: { ...eligible.outlook, validationMonth: "2026-10" } },
  ]) {
    assert.throws(() =>
      checkedReport({ ...r, streams: [{ ...eligible, ...patch }] }, "pin"),
    );
  }
  assert.throws(() => checkedReport(r, "stale"));
  for (const patch of [
    { total: "91" },
    { savings: "0.995" },
    { rate: null },
    { forecast: "8" },
    { monthly: ["32", "30", "30"] },
    { daily: [] },
    { provider: "untrusted" },
  ]) {
    assert.throws(() =>
      checkedReport({ ...r, streams: [{ ...stream, ...patch }] }, "pin"),
    );
  }
  assert.throws(() =>
    checkedReport({ ...r, streams: [stream, stream] }, "pin"),
  );
  const items = [
    stream,
    { ...stream, provider: "GCP", savings: null, rate: null },
  ];
  assert.equal(group(items, (s) => s.provider + ":" + s.service).length, 2);
  assert.equal(aggregate(items).savings, null);
  assert.equal(aggregate(items).volume, 2010000n);
  assert.equal(aggregate([stream]).savings, -995000n);
  assert.equal(drivers(aggregate([stream]), 1), null);
  const effects = { ...stream, quantityEffects: ["0", "-1.5"] };
  assert.deepEqual(drivers(aggregate([effects]), 1), {
    usage: -1500000n,
    rate: 500000n,
    delta: -1000000n,
  });
  assert.deepEqual(drivers(aggregate([effects, effects]), 1), {
    usage: -3000000n,
    rate: 1000000n,
    delta: -2000000n,
  });
  for (const quantityEffects of [["0"], ["0", "NaN"]]) {
    assert.throws(() =>
      checkedReport({ ...r, streams: [{ ...stream, quantityEffects }] }, "pin"),
    );
  }
});

test("peak compares exact micros even beyond the safe integer range", () => {
  assert.equal(peakIndex([10n ** 22n, 10n ** 22n + 1n, 10n ** 22n + 1n]), 1);
});
