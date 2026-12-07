import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseData, type Query, type View } from "./contract";
import { parseStatus } from "./status-api";

type Captured = { cases: { view: View; query: string; body: unknown }[]; status: unknown };

const captured: Captured = JSON.parse(
  readFileSync(new URL("./native-receipts.fixture.json", import.meta.url), "utf8"),
);

function queryOf(view: View, raw: string): Query {
  const p = new URLSearchParams(raw);
  return {
    view,
    q: p.get("q") ?? "",
    after: Number(p.get("after") ?? "0"),
    ...(p.has("snapshot")
      ? { snapshot: p.get("snapshot")!, permission_revision: p.get("permission_revision")! }
      : {}),
  };
}

test("the Go API's native receipts pass the console's own receipt parser for every view", () => {
  assert.equal(captured.cases.length, 4);
  const parsed = captured.cases.map(({ view, query, body }) => parseData(body, queryOf(view, query)));
  assert.equal(parsed[0].total, 1);
  assert.equal(parsed[0].records[0].kind, "delivery");
  assert.equal(parsed[0].records[0].focus_version, "1.2");
  assert.equal(parsed[0].commands, "unconnected");
  assert.equal(parsed[1].total, 0);
  assert.equal(parsed[2].total, null);
  assert.equal(parsed[2].capabilities.completeness, "unavailable");
  assert.equal(parsed[3].snapshot, parsed[0].snapshot);
});

test("the collection status passes the console parser with the receipts scope", () => {
  const receipts = parseData(captured.cases[0].body, queryOf("imports", ""));
  const status = parseStatus(captured.status, receipts);
  assert.equal(status.row_count, 3);
  assert.equal(status.delivery_count, 1);
  assert.equal(status.upstream_completeness, "unverified");
  assert.throws(() => parseStatus(captured.status, { ...receipts, permission_revision: "0".repeat(64) }));
});

test("the receipt parser refuses a captured response with a changed record or echo", () => {
  const { view, query, body } = captured.cases[0];
  const changed = structuredClone(body) as { records: { declared_rows: string }[] };
  changed.records[0].declared_rows = "10001";
  assert.throws(() => parseData(changed, queryOf(view, query)));
  const pinned = captured.cases[3];
  assert.throws(() => parseData(pinned.body, { ...queryOf(pinned.view, pinned.query), snapshot: "0".repeat(64) }));
});
