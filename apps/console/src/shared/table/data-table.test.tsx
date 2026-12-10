import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import { readFileSync } from "node:fs";
import type { UserRow } from "../../service/admin";
import { lc } from "../list/list-copy";
import { ariaSort, compareDecimal, densityPrefix, nextSort, readDensity, skeletonCells, sortRows, writeDensity, type SortState } from "./data-table-model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { DataTable } = await import("./DataTable");
const { userColumns, Table } = await import("../../modules/identity/pages/users/Live");

type Row = { id: string; name: string; amount: string };
const rows: Row[] = [
  { id: "r1", name: "b", amount: "10.50" },
  { id: "r2", name: "a", amount: "9.999999999999999999" },
  { id: "r3", name: "b", amount: "-1" },
  { id: "r4", name: "a", amount: "10.5" },
];
const columns = [
  { key: "id", header: "ID", label: "ID", kind: "id" as const, rowHeader: true, cell: (r: Row) => r.id },
  { key: "name", header: "Name", label: "Name", compare: (a: Row, b: Row) => a.name.localeCompare(b.name), cell: (r: Row) => r.name },
  { key: "amount", header: "Amount", label: "Amount", kind: "amount" as const, show: "wide" as const, compare: (a: Row, b: Row) => compareDecimal(a.amount, b.amount), cell: (r: Row) => r.amount },
];
const render = (props: Partial<React.ComponentProps<typeof DataTable<Row>>> = {}) =>
  renderToStaticMarkup(<DataTable<Row> id="t" l="en" label="Rows" columns={columns} rows={rows} rowKey={(r) => r.id} {...props} />);

test("sorting cycles unsorted, ascending, descending and back to source order, and aria-sort names only the sorted column", () => {
  let state: SortState = null;
  const seen: (string | undefined)[] = [];
  for (let i = 0; i < 4; i++) {
    state = nextSort(state, "name");
    seen.push(ariaSort(state, "name"));
  }
  assert.deepEqual(seen, ["ascending", "descending", undefined, "ascending"]);
  assert.equal(ariaSort({ key: "name", direction: "ascending" }, "amount"), undefined);
  assert.deepEqual(nextSort({ key: "name", direction: "descending" }, "amount"), { key: "amount", direction: "ascending" });
});

test("sorting is stable in both directions and leaves equal rows in source order", () => {
  const byName = columns[1].compare!;
  assert.deepEqual(sortRows(rows, byName, { key: "name", direction: "ascending" }).map((r) => r.id), ["r2", "r4", "r1", "r3"]);
  assert.deepEqual(sortRows(rows, byName, { key: "name", direction: "descending" }).map((r) => r.id), ["r1", "r3", "r2", "r4"]);
  assert.deepEqual(sortRows(rows, byName, null).map((r) => r.id), ["r1", "r2", "r3", "r4"]);
});

test("amounts compare as exact decimal strings without floating point", () => {
  assert.equal(compareDecimal("10.50", "10.5"), 0);
  assert.ok(compareDecimal("9.999999999999999999", "10") < 0);
  assert.ok(compareDecimal("0.30000000000000000001", "0.3") > 0);
  assert.ok(compareDecimal("-2", "-1") < 0);
  assert.ok(compareDecimal("-1", "0") < 0);
  const byAmount = columns[2].compare!;
  assert.deepEqual(sortRows(rows, byAmount, { key: "amount", direction: "ascending" }).map((r) => r.id), ["r3", "r2", "r1", "r4"]);
});

test("sort controls appear only when the full dataset is loaded and the column can compare", () => {
  const paged = render();
  assert.equal(paged.includes("dt-sort"), false);
  assert.equal(paged.includes("aria-sort"), false);
  const full = render({ complete: true });
  assert.equal((full.match(/<button type="button" class="dt-sort"/g) ?? []).length, 2);
  assert.equal(full.includes("aria-sort"), false);
  const down = render({ complete: true, initialSort: { key: "amount", direction: "descending" } });
  assert.equal((down.match(/aria-sort=/g) ?? []).length, 1);
  assert.match(down, /aria-sort="descending"><button type="button" class="dt-sort" data-sorted="descending"><span class="dt-sort-label">Amount<\/span><span class="icon-mask dt-sort-icon" data-icon="chevron-down"/);
  assert.deepEqual([...down.matchAll(/<th scope="row" role="rowheader" data-label="ID" class="cell-id dt-sticky">(r\d)<\/th>/g)].map((m) => m[1]), ["r1", "r4", "r2", "r3"]);
  assert.equal(render({ initialSort: { key: "amount", direction: "descending" } }).includes("aria-sort"), false);
});

test("numeric and amount columns are end-aligned with tabular figures, and IDs are mono", () => {
  const html = render();
  assert.match(html, /<th scope="col" role="columnheader" class="cell-num cell-amount" data-show="wide">Amount<\/th>/);
  assert.match(html, /<td role="cell" data-label="Amount" class="cell-num cell-amount" data-show="wide"><bdi dir="ltr" class="dt-ltr">10.50<\/bdi><\/td>/);
  assert.match(html, /<th scope="row" role="rowheader" data-label="ID" class="cell-id dt-sticky">r1<\/th>/);
  assert.match(html, /<col class="col-amount" data-show="wide"\/>/);
  assert.match(html, /<th scope="col" role="columnheader" class="dt-sticky">ID<\/th>/);
});

test("density is standard by default, persists per table and falls back when storage fails", () => {
  const data = new Map<string, string>();
  const store = { getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) };
  assert.equal(readDensity(store, "a"), "standard");
  writeDensity(store, "a", "compact");
  assert.equal(data.get(densityPrefix + "a"), "compact");
  assert.equal(readDensity(store, "a"), "compact");
  assert.equal(readDensity(store, "b"), "standard");
  const broken = { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } };
  assert.equal(readDensity(broken, "a"), "standard");
  assert.doesNotThrow(() => writeDensity(broken, "a", "compact"));
  assert.equal(readDensity(undefined, "a"), "standard");
});

test("the density switch reads the stored choice and marks the table compact", () => {
  const data = new Map([[densityPrefix + "t", "compact"]]);
  const g = globalThis as { localStorage?: unknown };
  g.localStorage = { getItem: (k: string) => data.get(k) ?? null, setItem: () => {} };
  try {
    const html = render({ densitySwitch: true });
    assert.match(html, /^<div class="dt" data-density="compact"/);
    assert.match(html, /aria-pressed="true"[^>]*>Compact</);
    assert.equal(render().includes("data-density"), false);
  } finally {
    delete g.localStorage;
  }
  const plain = render({ densitySwitch: true });
  assert.equal(plain.includes('data-density'), false);
  assert.match(plain, /role="group" aria-label="Rows: Row spacing"/);
});

test("the loading skeleton is static, hidden from assistive technology and shaped like the columns", () => {
  const html = render({ rows: [], loading: true, skeletonRows: 3, select: { header: <th>S</th>, cell: () => <td /> } });
  const body = /<tbody role="rowgroup" class="dt-skeleton" aria-hidden="true">(.*?)<\/tbody>/.exec(html)?.[1] ?? "";
  const lines = body.split("</tr>").filter(Boolean);
  assert.equal(lines.length, 3);
  for (const line of lines) assert.equal((line.match(/<td /g) ?? []).length, skeletonCells(columns, true));
  assert.equal(skeletonCells(columns, true), 4);
  assert.match(body, /data-shape="short"/);
  assert.match(html, /aria-busy="true"/);
});

test("the count line says how many are shown and never claims a total", () => {
  assert.equal(lc.shown("en", 25, true), "25 shown; more may exist");
  assert.equal(lc.shown("en", 3, false), "3 shown; end of list");
  assert.equal(lc.shown("ko", 25, true), "25개 표시, 더 있을 수 있음");
  assert.equal(lc.shown("ar", 25, true), "المعروض: 25؛ قد يوجد المزيد");
  assert.match(render({ count: { shown: 4, more: true } }), /<p class="dt-count">4 shown; more may exist<\/p>/);
  assert.match(render({ count: { shown: 0, more: false } }), /<p class="dt-count">No items shown.<\/p>/);
});

test("the bulk bar appears only with a selection and states the count", () => {
  assert.equal(render({ bulk: { count: 0, actions: <button type="button">Go</button> } }).includes("dt-bulk"), false);
  assert.match(render({ bulk: { count: 2, actions: <button type="button">Go</button> } }), /<div class="dt-bulk" role="region" aria-label="Actions for selected rows"><p class="dt-bulk-count" role="status">2 selected<\/p>/);
});

test("the users pilot declares priority columns and offers no sort on server-paged data", () => {
  for (const view of ["users", "membership"]) {
    const cols = userColumns("en", view, "", () => {}, "");
    assert.ok(cols.some((c) => c.show === "wide"), view);
    assert.ok(cols.some((c) => c.show === "narrow"), view);
    assert.equal(cols[0].sticky, true);
    assert.equal(cols.some((c) => c.compare), false);
  }
  const sel = { on: true, keeping: false, selected: new Set<string>(), self: "", atLimit: false, loaded: [], onToggle: () => {}, onAll: () => {} };
  const user = { user_id: "u1", login: "a", email: "", state: "active", epoch: 1, membership: null, password_set: true, invitation_expires: "", link_purpose: "", link_expires: "", installation_administrator: false, revocation: null } as UserRow;
  const html = renderToStaticMarkup(<Table l="en" view="users" users={[user]} selected="u1" onOpen={() => {}} sel={sel as never} serverTime="" />);
  assert.equal(html.includes("dt-sort"), false);
  assert.match(html, /<col class="col-select dt-col-select"\/>/);
  assert.match(html, /<tr role="row" class="live-selected dt-selected">/);
});

test("compact density applies only under a fine pointer, the skeleton is static and the scroller reuses the shared table wrapper", () => {
  const css = readFileSync(new URL("./data-table.css", import.meta.url), "utf8");
  const skeleton = readFileSync(new URL("../state-view/state-view.css", import.meta.url), "utf8");
  const compact = css.indexOf('.dt[data-density="compact"]');
  assert.ok(compact > 0);
  assert.equal(css.lastIndexOf("@media", compact), css.indexOf("@media (pointer: fine) and (not (any-pointer: coarse))"));
  assert.equal(css.split('[data-density="compact"]').length, 2);
  assert.equal(/animation|transition/.test(css + skeleton), false);
  assert.equal(/var\(--surface-active\)/.test(css), false);
  const html = render();
  assert.match(html, /<div class="table-wrap dt-scroll">/);
  assert.match(html, /<table role="table" class="data-table dt-table"/);
});
