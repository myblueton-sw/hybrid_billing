import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { query, valid, type Data } from "./api";

type Captured = { cases: { query: string; body: Data }[] };

const captured: Captured = JSON.parse(
  readFileSync(new URL("./native-commitments.fixture.json", import.meta.url), "utf8"),
);

test("the console's default commitment query is the one the Go API answered", () => {
  assert.equal(query(new URLSearchParams()).toString(), captured.cases[0].query);
});

test("the Go API's native commitments pass the console's own parser", () => {
  assert.equal(captured.cases.length, 2);
  for (const { query: q, body } of captured.cases)
    assert.equal(valid(body, new URLSearchParams(q)), true, q);
  const first = captured.cases[0].body;
  assert.equal(first.identified_rows, 0);
  assert.equal(first.groups.length, 0);
  assert.equal(first.unidentified_rows, 3);
  assert.equal(first.unidentified_reasons.unmapped_version, 3);
  assert.equal(first.unidentified_amounts[0].billed_cost.coefficient, "200000000000000001");
  assert.equal(captured.cases[1].body.snapshot, first.snapshot);
});

test("the same parser refuses a captured response with a changed reason count or echo", () => {
  const { query: q, body } = captured.cases[0];
  const changed: Data = structuredClone(body);
  changed.unidentified_reasons.unmapped_version = 2;
  assert.equal(valid(changed, new URLSearchParams(q)), false);
  const moved = new URLSearchParams(captured.cases[1].query);
  moved.set("snapshot", "0".repeat(64));
  assert.equal(valid(captured.cases[1].body, moved), false);
});
