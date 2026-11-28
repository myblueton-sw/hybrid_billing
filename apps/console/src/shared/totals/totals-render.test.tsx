import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { Totals } from "./Totals";
import { ranges, words } from "./copy";
import { say } from "../amount/copy";

const esc = (s: string) => s.replace(/'/g, "&#x27;");

const line = (currency: string, display: string) => ({ currency, amount: { meaning: "sales-final" as const, value: { kind: "decimal" as const, display, rounded: false }, exactPermitted: false as const } });

test("waiting renders its words and never a zero, and ranges render apart in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = renderToStaticMarkup(createElement(Totals, { l, totals: [
      { range: "page", state: "ready", revision: "r7", audience: "internal", rows: 50, lines: [line("USD", "10.00"), line("KRW", "1,000")] },
      { range: "matching", state: "waiting" },
    ] }));
    assert.ok(html.includes(say(l, ranges.page)) && html.includes(say(l, ranges.matching)), l);
    assert.ok(html.includes(say(l, words.waiting)), l);
    const waiting = html.slice(html.indexOf('data-range="matching"'));
    assert.equal(/>0(\.0+)?</.test(waiting), false, l);
    assert.match(html, /<bdi dir="ltr" class="amount-currency">USD<\/bdi>/);
    assert.match(html, /<bdi dir="ltr" class="amount-currency">KRW<\/bdi>/);
  }
});

test("a duplicated currency shows the problem instead of amounts", () => {
  const html = renderToStaticMarkup(createElement(Totals, { l: "en", totals: [{ range: "selection", state: "ready", revision: "r", audience: "a", rows: 2, lines: [line("USD", "1.00"), line("USD", "2.00")] }] }));
  assert.ok(html.includes(say("en", words.duplicate)));
  assert.equal(html.includes("1.00") || html.includes("2.00"), false);
});

test("an empty ready range says it has no amounts rather than showing zero", () => {
  const html = renderToStaticMarkup(createElement(Totals, { l: "ko", totals: [{ range: "page", state: "ready", revision: "r", audience: "a", rows: 0, lines: [] }] }));
  assert.ok(html.includes(say("ko", words.noLines)));
});

test("each problem has its own words, and a repeated range is refused", () => {
  const mis = renderToStaticMarkup(createElement(Totals, { l: "en", totals: [{ range: "page", state: "ready", revision: "r", audience: "a", rows: 1, lines: [{ ...line("USD", "1.00"), amount: { ...line("USD", "1.00").amount, currency: "EUR" } }] }] }));
  assert.ok(mis.includes(esc(say("en", words.mismatch))) && !mis.includes(say("en", words.duplicate)) && !mis.includes("1.00"));
  const none = renderToStaticMarkup(createElement(Totals, { l: "ar", totals: [{ range: "page", state: "ready", revision: "r", audience: "a", rows: 1, lines: [line(" ", "1.00")] }] }));
  assert.ok(none.includes(esc(say("ar", words.missing))) && !none.includes("1.00"));
  const twice = renderToStaticMarkup(createElement(Totals, { l: "ko", totals: [{ range: "page", state: "ready", revision: "r", audience: "a", rows: 1, lines: [line("USD", "1.00")] }, { range: "page", state: "waiting" }] }));
  assert.equal(twice.split(say("ko", words.repeated)).length - 1, 2);
  assert.equal(twice.includes("1.00"), false);
});

test("the heading level and region label come from the table, and counts are grouped", () => {
  const html = renderToStaticMarkup(createElement(Totals, { l: "en", label: "Invoice totals", level: 2, totals: [{ range: "selection", state: "ready", revision: "r", audience: "a", rows: 1200, lines: [line("usd", "1.00")] }] }));
  assert.match(html, /aria-label="Invoice totals"/);
  assert.match(html, /<h2>Selected items<\/h2>/);
  assert.ok(html.includes(">1,200<"));
});
