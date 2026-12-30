import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseData, type Query, type View } from "./contract";

type Captured = { cases: { view: View; query: string; body: unknown }[] };

const captured: Captured = JSON.parse(readFileSync(new URL("./native-connections.fixture.json", import.meta.url), "utf8"));

function queryOf(view: View, raw: string): Query {
  const p = new URLSearchParams(raw);
  return {
    view,
    q: p.get("q") ?? "",
    after: Number(p.get("after") ?? "0"),
    ...(p.has("snapshot") ? { snapshot: p.get("snapshot")!, permission_revision: p.get("permission_revision")! } : {}),
  };
}

test("the Go API's native connection registrations pass the console's own parser", () => {
  assert.equal(captured.cases.length, 4);
  const parsed = captured.cases.map(({ view, query, body }) => parseData(body, queryOf(view, query)));
  assert.equal(parsed[0].total, 2);
  assert.deepEqual(
    parsed[0].records.map((r) => [r.connection, r.focus_version, r.grain, r.semantic_profile, r.registered_domains, r.allowed_lateness_seconds, r.replacement_limit]),
    [
      ["conn-1", "1.2", "month", "exploratory-query-only", "1", "604800", "100"],
      ["conn-2", "1.2", "month", "exploratory-query-only", "1", "604800", "100"],
    ],
  );
  assert.equal(parsed[0].commands, "unconnected");
  assert.equal(parsed[1].total, 1);
  assert.equal(parsed[1].records[0].connection, "conn-2");
  assert.equal(parsed[2].total, null);
  assert.equal(parsed[2].records.length, 0);
  assert.equal(parsed[3].snapshot, parsed[0].snapshot);
});

test("a changed native record fails the parser closed", () => {
  const open = structuredClone(captured.cases[0].body) as { records: Record<string, unknown>[] };
  open.records[0].window_end = null;
  assert.throws(() => parseData(open, queryOf("connections", "")));
  const extra = structuredClone(captured.cases[0].body) as { records: Record<string, unknown>[] };
  extra.records[0].account = "111122223333";
  assert.throws(() => parseData(extra, queryOf("connections", "")));
});
