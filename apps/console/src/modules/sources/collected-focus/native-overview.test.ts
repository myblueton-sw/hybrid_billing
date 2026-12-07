import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { validOverview, type OverviewData } from "./api";

type Captured = { cases: { query: string; body: OverviewData }[] };

const captured: Captured = JSON.parse(
  readFileSync(new URL("./native-overview.fixture.json", import.meta.url), "utf8"),
);

test("the Go API's native overview passes the console's own overview parser", () => {
  assert.equal(captured.cases.length, 2);
  for (const { query, body } of captured.cases)
    assert.equal(validOverview(body, new URLSearchParams(query)), true, query);
  const [first, second] = captured.cases;
  assert.equal(first.body.amounts[0].billed_cost.coefficient, "200000000000000028");
  assert.equal(first.body.rows.length, 25);
  assert.equal(second.body.rows.length, 5);
  assert.equal(second.body.snapshot, first.body.snapshot);
});

test("the same parser refuses a captured response with one changed coefficient or echo", () => {
  const { query, body } = captured.cases[0];
  const changed: OverviewData = structuredClone(body);
  changed.amounts[0].billed_cost.coefficient = "200000000000000027";
  assert.equal(validOverview(changed, new URLSearchParams(query)), false);
  const second = captured.cases[1];
  const moved = new URLSearchParams(second.query);
  moved.set("snapshot", "0".repeat(64));
  assert.equal(validOverview(second.body, moved), false);
});
