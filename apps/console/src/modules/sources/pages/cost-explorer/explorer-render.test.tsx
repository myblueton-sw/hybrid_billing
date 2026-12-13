import { test } from "node:test";
import assert from "node:assert/strict";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import type { OverviewData } from "../../collected-focus/api";
import { explorerHref } from "../../collected-focus/query";
import Providers from "./Providers";
import Accounts from "./Accounts";
import { explorerTab, explorerTabKey } from "./copy";
import { chartCurrencyOf, clearedHash, nextHash } from "./scope";

const measure = (coefficient: string | null, missing = 0) => ({ coefficient, present: coefficient === null ? 0 : 1, missing });
const amount = (currency: string, coefficient: string | null, missing = 0) => ({
  currency, rows: 3, billed_cost: measure(coefficient, missing), effective_cost: measure("500000000000000000"),
});

function sample(): OverviewData {
  return {
    snapshot: "a".repeat(64),
    selection: { period: "all", provider: "", account: "", basis: "billed_cost", q: "" },
    options: { providers: ["sample-provider-01"], periods: ["2026-12"], currencies: ["KRW", "USD"] },
    amounts: [amount("USD", "1250000000000000000000")],
    providers: [{ provider: "sample-provider-01", amounts: [amount("USD", "1250000000000000000000", 2)] }],
    account_count: 2,
    account_matches: 2,
    account_after: 0,
    next_account_after: null,
    accounts: [
      { id: "b".repeat(64), tenant: "north", provider: "sample-provider-01", billing_account: "vsphere-synthetic-fintech-dc1-very-long-identifier", sub_account: null, native_ancestry: "unverified", rows: 3, amounts: [amount("USD", null)] },
    ],
  } as unknown as OverviewData;
}

test("the cost explorer tab is registered with its glossary label in every language", () => {
  assert.equal(explorerTabKey, "overview");
  assert.equal(explorerTab("en", "overview"), "Cost explorer");
  assert.equal(explorerTab("ko", "overview"), "비용 탐색기");
  assert.equal(explorerTab("ar", "overview"), "مستكشف التكاليف");
  assert.equal(explorerTab("en", "rows"), undefined);
});

test("provider composition keeps currency totals apart and names missing values", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(<Providers data={sample()} basis="billed_cost" names={{ "sample-provider-01": "AWS" }} locale={l} onProvider={() => {}} />);
    assert.match(html, /class="cx-subtotal"/);
    assert.match(html, /USD<\/span> <span class="focus-exact">1,?250/);
    assert.match(html, /data-u01-missing="2"/);
    assert.equal(html.includes("KRW"), false);
  }
});

test("account mapping wraps long identifiers, shows missing as a phrase and pages by the server cursor", () => {
  const html = renderToStaticMarkup(<Accounts data={sample()} names={{}} locale="en" search="" onChange={() => {}} />);
  assert.match(html, /class="cx-link cx-id"/);
  assert.match(html, /No values present/);
  assert.match(html, /1–2 \/ 2/);
  assert.match(html, /<th scope="col" class="cx-num">Rows<\/th>/);
});

test("scope changes reset continuation, the reset clears every focus key and the chart currency falls back", () => {
  const hash = "#/source-data?view=overview&focus-after=25&focus-snapshot=x&focus-period=2026-11&lang=ko";
  const next = new URLSearchParams(nextHash(hash, { provider: "p" }, false).split("?")[1]);
  assert.equal(next.has("focus-after"), false);
  assert.equal(next.has("focus-snapshot"), false);
  assert.equal(next.get("focus-provider"), "p");
  assert.equal(next.get("view"), "overview");
  const kept = new URLSearchParams(nextHash(hash, { account_after: "25" }, true).split("?")[1]);
  assert.equal(kept.get("focus-snapshot"), "x");
  assert.equal(clearedHash(hash), "#/source-data?view=overview&lang=ko");
  assert.equal(chartCurrencyOf(sample(), "KRW"), "KRW");
  assert.equal(chartCurrencyOf(sample(), "EUR"), "USD");
  assert.equal(chartCurrencyOf(undefined, null), "USD");
});

test("the home link opens the cost explorer tab with the same scope", () => {
  const href = explorerHref(new URLSearchParams({ lang: "ar", "focus-period": "2026-12", "focus-after": "25" }));
  const q = new URLSearchParams(href.split("?")[1]);
  assert.equal(href.startsWith("#/source-data?"), true);
  assert.equal(q.get("view"), "overview");
  assert.equal(q.get("focus-period"), "2026-12");
  assert.equal(q.has("focus-after"), false);
});
