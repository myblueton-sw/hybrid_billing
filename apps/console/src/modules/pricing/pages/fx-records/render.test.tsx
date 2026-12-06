import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import { posting, snapshot } from "./fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { Overview, Records, mib } = await import("./Screen");
const { PostingLines } = await import("./Views");
const { ProblemText } = await import("./parts");
const { ConversionFacts, ConvertedLine } = await import("../../../issuance/pages/approval-inbox/documents/FXFacts");
const { f } = await import("./copy");

const locales: Locale[] = ["en", "ko", "ar"];
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/&gt;/g, ">").replace(/\s+/g, " ");
const hash = "c".repeat(64);
const status = { state: "ok", provider: "synthetic", decisions: "pending", quanta: ["KRW:1", "USD:0.01"], offset: 540, bytes: 4096, journalMiB: 1024, reserveMiB: 16,
  counts: { keys: 4, policies: 2, calendars: 1, snapshots: 3, released: 1, pending: 0 } };
const header = { candidate: "cand-1", candidate_digest: hash, profile: "synthetic_individual_net_v1" as const, currency: "KRW", total: "1215045", customer: "acme", period: "2026-11",
  organization: { WorkspaceID: "ws", IssuerLegalEntityID: "us", BuyerLegalEntityID: "acme", PayerID: "acme", Currency: "KRW", Path: "external_invoice" as const },
  erp: { connection: "erp", product: "p", tax_code: "t", scale: 0 },
  fx: { snapshot: "snap-1", snapshot_digest: hash, content_digest: hash, use: "billing" as const, source_currency: "USD", source_total: "900.00", amounts: "1215000", amount_once: "1214999",
    amount_difference: "1", fees: "45", fee_once: "45", fee_difference: "0", total: "1215045" } };

test("the rights sentence and every view link come before any record content", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<Records l={l} reads={{} as never} view="overview" onView={() => undefined} turn={0} onDenied={() => undefined} />);
    const text = plain(html), nav = plain(html.slice(0, html.indexOf("<nav")));
    assert.ok(nav.includes(f.rights(l)) && text.includes(f.view(l, "postings")), l);
    assert.ok(html.includes('aria-current="page"'), l);
    assert.ok(!/border-(inline|left|right)-color/.test(html), l);
  }
});

test("status shows the pending owner decision, the time zone and exact quanta", () => {
  for (const l of locales) {
    const text = plain(renderToStaticMarkup(<Overview l={l} status={status} onView={() => undefined} />));
    assert.ok(text.includes(f.decisionsPending(l)) && text.includes("UTC+09:00") && text.includes("USD 0.01") && text.includes(f.settingsLater(l)), l);
    assert.ok(!text.includes(f.stoppedNote(l)) && text.includes(f.usage(l, "0.0", 1024, 16)), l);
    assert.equal((renderToStaticMarkup(<Overview l={l} status={status} onView={() => undefined} />).match(/class="fx-link"/g) ?? []).length, 5, l);
    assert.ok(plain(renderToStaticMarkup(<Overview l={l} status={{ ...status, state: "failed_outcome_unknown" }} onView={() => undefined} />)).includes(f.stoppedLead(l)), l);
  }
  assert.deepEqual([mib(0), mib(4096), mib(1048576), mib(1572864)], ["0.0", "0.0", "1.0", "1.5"]);
});

test("posting lines label each amount with its currency (9c P4)", () => {
  for (const l of locales) {
    const text = plain(renderToStaticMarkup(<PostingLines l={l} p={posting()} />));
    for (const want of [`${f.part(l, "source")} (USD)`, `${f.part(l, "billing")} (KRW)`, `${f.part(l, "accounting")} (EUR)`, "USD 900.00", "KRW 1215000", "EUR 840.12"]) assert.ok(text.includes(want), `${l} ${want}`);
  }
});

test("a refusal shows its next action and code, never a raw failure alone", () => {
  const html = renderToStaticMarkup(<ProblemText l="en" error={new AdminError("busy", [], 0, "", "dependency_unavailable", "r")} onRetry={() => undefined} />);
  assert.ok(plain(html).includes(f.problem("en", "stopped")) && html.includes("dependency_unavailable") && html.includes('role="alert"'));
});

test("the document conversion shows the applied rate, date, policy and amount mode (9d H2)", () => {
  for (const l of locales) {
    const text = plain(renderToStaticMarkup(<ConversionFacts l={l} header={header} fx={header.fx} applied={{ status: "ready", value: snapshot() }} />));
    for (const want of ["1 USD = 1364.0050 KRW", "1 USD = 1350.50 KRW", "2026-11-28", "usd-krw v3", "half_up / 1", "USD 900.00", "KRW 1215045", "KRW 1", "snap-1"]) assert.ok(text.includes(want), `${l} ${want}`);
  }
});

test("the applied rate is withheld or qualified rather than guessed", () => {
  const denied = plain(renderToStaticMarkup(<ConversionFacts l="en" header={header} fx={header.fx} applied={{ status: "error", error: new AdminError("denied", [], 0, "", "permission_denied") }} />));
  assert.ok(denied.includes("installation administrators") && !denied.includes("1364.0050"));
  const failed = plain(renderToStaticMarkup(<ConversionFacts l="en" header={header} fx={header.fx} applied={{ status: "error", error: new Error("x") }} />));
  assert.ok(failed.includes("could not be read") && failed.includes("KRW 1215045"));
  const several = plain(renderToStaticMarkup(<ConversionFacts l="en" header={header} fx={header.fx} applied={{ status: "ready", value: { ...snapshot(), entries: [snapshot().entries[0], { ...snapshot().entries[0], need: { ...snapshot().entries[0].need, id: "n2" } }] } }} />));
  assert.ok(several.includes("holds 2 billing rates") && !several.includes("1364.0050"));
});

test("a converted line shows its rated amount, converted amount and fee in their currencies", () => {
  const text = plain(renderToStaticMarkup(<ConvertedLine l="en" header={header} line={{ line: "charge-1", rule: "r", kind: "rated", amount: "1215045", source_amount: "900.00", converted_amount: "1215000", fee: "45" }} />));
  assert.ok(text.includes("USD 900.00") && /KRW 1215000 \+ Fee KRW 45 = Line amount KRW 1215045/.test(text), text);
  assert.equal(renderToStaticMarkup(<ConvertedLine l="en" header={{ ...header, fx: undefined }} line={{ line: "charge-1", rule: "r", kind: "rated", amount: "1" }} />), "");
});

test("amount columns are right-aligned, unwrapped and sized by a colgroup", () => {
  const html = renderToStaticMarkup(<PostingLines l="en" p={posting()} />);
  assert.equal((html.match(/<col class="col-amount"/g) ?? []).length, 3);
  assert.equal((html.match(/<th scope="col" class="cell-num"/g) ?? []).length, 3);
  assert.equal((html.match(/<td class="cell-num"/g) ?? []).length, 3);
});

test("each view has its own empty sentence with a next action", () => {
  for (const l of locales) {
    const texts = (["rates", "fetches", "policies", "snapshots", "postings"] as const).map((v) => f.emptyView(l, v));
    assert.equal(new Set(texts).size, 5, l);
    assert.ok(texts.every((t) => t.length > 40), l);
  }
});

test("glossary terms: amount rounding increment, line rounding difference and conversion request", () => {
  assert.equal(f.colQuantum("ko"), "금액 처리 단위");
  assert.equal(f.colQuantum("en"), "Amount rounding increment");
  assert.equal(f.colDifference("en"), "Line rounding difference");
  assert.equal(f.colDifference("ko"), "행 반올림 차이");
  assert.equal(f.colNeed("en"), "Conversion request");
  assert.equal(f.colSales("ko"), "판매 환율");
  assert.ok(f.colCurrencies("ar").includes("→") && !f.colCurrencies("ar").includes("←"));
});

test("the B09 calculation reads rated total, converted, fees, then the billed total in strong weight", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<ConversionFacts l={l} header={header} fx={header.fx} applied={{ status: "loading" }} />);
    const calc = plain(html.slice(html.indexOf("b09-doc-calc"), html.indexOf("b09-doc-fx-run")));
    const at = ["USD 900.00", "KRW 1215000", "KRW 45", "KRW 1215045"].map((s) => calc.indexOf(s));
    assert.ok(at.every((n, i) => n >= 0 && (i === 0 || n > at[i - 1])), `${l} ${at}`);
    assert.ok(/<strong><bdi[^>]*>KRW 1215045<\/bdi><\/strong>/.test(html), l);
    assert.equal((html.match(/b09-doc-fx-run/g) ?? []).length, 2, l);
  }
  const several = renderToStaticMarkup(<ConversionFacts l="en" header={header} fx={header.fx} applied={{ status: "ready", value: { ...snapshot(), entries: [snapshot().entries[0], { ...snapshot().entries[0], need: { ...snapshot().entries[0].need, id: "n2" } }] } }} />);
  assert.ok(several.includes('role="status"') && plain(several).includes("Compare them before confirming"));
});
