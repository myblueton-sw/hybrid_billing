import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { query, valid, type Data } from "./api";

type Captured = { cases: { query: string; body: Data }[] };

const captured: Captured = JSON.parse(
  readFileSync(new URL("./native-marketplace.fixture.json", import.meta.url), "utf8"),
);

test("the Go API's native marketplace answer passes the console's own parser as an empty selection", () => {
  const { query: q, body } = captured.cases[0];
  assert.equal(query(new URLSearchParams()).toString(), q);
  assert.equal(valid(body, new URLSearchParams(q)), true);
  assert.equal(body.counts.candidate, 0);
  assert.equal(body.counts.unknown, 3);
  assert.equal(body.rows.length, 0);
  assert.equal(body.unknown_amounts[0].billed_cost.coefficient, "200000000000000001");
});

test("the same parser refuses a captured response whose counts no longer add up", () => {
  const { query: q, body } = captured.cases[0];
  const changed: Data = structuredClone(body);
  changed.counts.unknown = 2;
  assert.equal(valid(changed, new URLSearchParams(q)), false);
});
