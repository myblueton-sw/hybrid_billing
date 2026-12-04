import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { RowListMore, rowListLimit, useRowListMore } from "./RowListMore";
import { ownerLabel } from "../../modules/operations/pages/core-index-close/copy";
import { purposeOf } from "../../planning/purposes";
import { titles } from "../../planning/copy";

function Probe({ count }: { count: number }) {
  const more = useRowListMore("scope", count);
  return createElement("div", null, createElement("table", more.table), createElement(RowListMore, { value: more.control, locale: "en" }));
}

test("a row list longer than the limit starts collapsed with a show-more control that names the hidden rows", () => {
  const html = renderToStaticMarkup(createElement(Probe, { count: 20 }));
  assert.match(html, /<table id="[^"]+" data-row-limit=""/);
  assert.match(html, new RegExp(`aria-expanded="false"[^>]*>Show ${20 - rowListLimit} more rows on this page<`));
  const id = /<table id="([^"]+)"/.exec(html)![1];
  assert.ok(html.includes(`aria-controls="${id}"`));
});

test("a row list within the limit has no control and no limit", () => {
  const html = renderToStaticMarkup(createElement(Probe, { count: rowListLimit }));
  assert.equal(html.includes("data-row-limit"), false);
  assert.equal(html.includes("<button"), false);
});

test("sample owner IDs read as sample owner names and other values stay unchanged", () => {
  assert.equal(ownerLabel("en", "OWNER-3"), "Sample owner 3");
  assert.equal(ownerLabel("ko", "OWNER-3"), "예제 담당자 3");
  assert.equal(ownerLabel("ar", "OWNER-3"), "مسؤول تجريبي 3");
  assert.equal(ownerLabel("en", "someone"), "someone");
});

test("every screen has a page purpose of one sentence in every language", () => {
  for (const id of Object.keys(titles)) {
    assert.ok(id in titles, id);
    for (const l of ["en", "ko", "ar"] as const) {
      const text = purposeOf(l, id);
      assert.ok(text && text.length > 10 && text.length < 160 && text.split(/[.。]\s/).length === 1, `${id} ${l}`);
    }
  }
  assert.equal(purposeOf("en", "ZZ9"), undefined);
});

test("the collapsed-list CSS hides rows from the one after rowListLimit", () => {
  const css = readFileSync(new URL("./table.css", import.meta.url), "utf8");
  const starts = [...css.matchAll(/tr:nth-child\(n \+ (\d+) of :not\(\[data-row-detail\]\)\)/g)].map((m) => Number(m[1]));
  assert.ok(starts.length >= 2);
  assert.deepEqual([...new Set(starts)], [rowListLimit + 1]);
});
