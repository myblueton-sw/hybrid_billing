import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import { posting, rawCandidate, rawFx, snapshot } from "./fixtures";
import { convertedOf, recordedFxOf } from "./conversion-api";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { Overview, Records, mib } = await import("./Screen");
const { PostingLines } = await import("./Views");
const { ProblemText } = await import("./parts");
const { ConversionFacts, ConvertedLine } = await import("../../../issuance/pages/approval-inbox/documents/FXFacts");
const { f } = await import("./copy");
const { Totals, Components, Guidance, ChargeRows, ChargeDetail, RateEntry, loadConversion, detailId } = await import("./Conversions");
const { cv } = await import("./conversion-copy");

const locales: Locale[] = ["en", "ko", "ar"];
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/&gt;/g, ">").replace(/\s+/g, " ");
const hash = "c".repeat(64);
const status = { state: "ok", provider: "synthetic", decisions: "pending", quanta: ["KRW:1", "USD:0.01"], offset: 540, bytes: 4096, journalMiB: 1024, reserveMiB: 16,
  counts: { keys: 4, policies: 2, calendars: 1, snapshots: 3, released: 1, pending: 0 }, feed: null };
const header = { candidate: "cand-1", candidate_digest: hash, profile: "synthetic_individual_net_v1" as const, currency: "KRW", total: "1215045", customer: "acme", period: "2026-11",
  organization: { WorkspaceID: "ws", IssuerLegalEntityID: "us", BuyerLegalEntityID: "acme", PayerID: "acme", Currency: "KRW", Path: "external_invoice" as const },
  erp: { connection: "erp", product: "p", tax_code: "t", scale: 0 },
  fx: { snapshot: "snap-1", snapshot_digest: hash, content_digest: hash, use: "billing" as const, source_currency: "USD", source_total: "900.00", amounts: "1215000", amount_once: "1214999",
    amount_difference: "1", fees: "45", fee_once: "45", fee_difference: "0", total: "1215045" } };

test("the rights sentence and every view link come before any record content", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<Records l={l} reads={{} as never} conversions={{} as never} view="overview" onView={() => undefined} turn={0} onDenied={() => undefined} />);
    const text = plain(html), nav = plain(html.slice(0, html.indexOf("<nav")));
    assert.ok(nav.includes(f.rights(l)) && text.includes(f.view(l, "postings")), l);
    assert.ok(html.includes('aria-current="page"'), l);
    assert.ok(!/border-(inline|left|right)-color/.test(html), l);
  }
});

test("status shows the pending owner decision, the time zone and exact quanta", () => {
  for (const l of locales) {
    const text = plain(renderToStaticMarkup(<Overview l={l} status={status} onView={() => undefined} />));
    assert.ok(text.includes(f.decisionsPending(l)) && text.includes("UTC+09:00") && text.includes("USD 0.01"), l);
    assert.ok(!text.includes(f.stoppedNote(l)) && text.includes(f.usage(l, "0.0", 1024, 16)), l);
    assert.equal((renderToStaticMarkup(<Overview l={l} status={status} onView={() => undefined} />).match(/class="button fx-link"/g) ?? []).length, 6, l);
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

const charge = convertedOf(rawCandidate())!;
const recorded = (over: Partial<Parameters<typeof Components>[0]["d"]> = {}) => ({
  snapshot: snapshot(), snapshotError: null, applied: { state: "one" as const, entry: snapshot().entries[0] }, period: "2026-11", contract: "c1",
  amounts: { state: "recorded" as const, fx: recordedFxOf(rawFx())! }, ...over,
});
const rows = (list: Parameters<typeof ChargeRows>[0]["list"], mode: "msp" | "single_enterprise" | "group" = "msp", l: Locale = "en") =>
  renderToStaticMarkup(<ChargeRows l={l} mode={mode} list={list} pages={1} open={null} onOpen={() => undefined} onMore={() => undefined} />);

test("the detail labels the rated total and the billed total separately, each with its currency (Q8)", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<Totals l={l} mode="msp" c={charge} />);
    const text = plain(html);
    assert.ok(text.includes(`${cv.rated(l)} USD`) && text.includes(`${cv.billed(l, "msp")} KRW`), `${l} ${text}`);
    assert.ok(text.includes("900.00 USD") && text.includes("1,215,045 KRW") && text.includes(cv.totalsTitle(l)), `${l} ${text}`);
    assert.equal((html.match(/data-part="(rated|billed)"/g) ?? []).length, 2, l);
    assert.ok(!text.includes("1,215,945") && !text.includes("1215945"), l);
  }
  const ent = plain(renderToStaticMarkup(<Totals l="en" mode="single_enterprise" c={charge} />));
  assert.ok(ent.includes("Total internal share KRW") && ent.includes("The internal cost run shows this as the charge"));
});

test("a missing or malformed rated total reads as not recorded, never as a bare currency code", () => {
  for (const over of [{ rating_total: undefined }, { rating_total: "12,00" }, { rating_total: 9 }]) {
    const c = convertedOf(rawCandidate(over))!;
    assert.equal(c.rated, "");
    for (const l of locales) {
      const cell = plain(rows({ converted: [c], unconverted: 0 }, "msp", l)).split(c.id)[1] ?? "";
      assert.ok(cell.includes(f.notRecorded(l)) && !/(^|\s)USD(\s|$)/.test(cell.split("KRW")[0]), `${l} ${cell}`);
      const totals = renderToStaticMarkup(<Totals l={l} mode="msp" c={c} />);
      assert.ok(totals.includes('data-missing="true"') && plain(totals).includes(f.notRecorded(l)), l);
    }
  }
});

test("spread, FX fee and rounding render as three separate parts with recorded amounts and a bill-run link (Q1)", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<Components l={l} mode="msp" c={charge} d={recorded()} />);
    const text = plain(html);
    assert.deepEqual(html.match(/data-part="(spread|fee|rounding)"/g), ['data-part="spread"', 'data-part="fee"', 'data-part="rounding"'], l);
    for (const want of ["1 USD = 1350.50 KRW", "1 USD = 1364.0050 KRW", "0.0100", "0.001", "45 KRW", "half_up / 1", "1 KRW", "0 KRW", cv.runLink(l, "msp", "2026-11", "c1")]) assert.ok(text.includes(want), `${l} ${want}`);
    assert.ok(html.includes(`href="#/billing-runs/2026-11/c1?lang=${l}"`), l);
  }
});

test("without a bill run the fee and rounding amounts say why they are missing, never zero", () => {
  const text = plain(renderToStaticMarkup(<Components l="en" mode="msp" c={charge} d={recorded({ amounts: { state: "no_run" } })} />));
  assert.ok(text.includes(cv.noRun("en", "msp")) && text.includes(f.notRecorded("en")) && !/(^|\s)0 KRW/.test(text) && !text.includes("45 KRW"));
  const failed = renderToStaticMarkup(<Components l="en" mode="msp" c={charge} d={recorded({ amounts: { state: "not_converted" } })} />);
  assert.ok(failed.includes('role="alert"') && plain(failed).includes(cv.notConverted("en", "msp")));
});

test("detail sentences follow the workspace mode: internal cost run and department in enterprise, group company in group", () => {
  const ent = plain(renderToStaticMarkup(<Components l="en" mode="single_enterprise" c={charge} d={recorded({ amounts: { state: "no_run" } })} />));
  assert.ok(ent.includes("No internal cost run for this month") && !/\bbill run\b/.test(ent));
  const several = { state: "several" as const, count: 2 };
  assert.ok(plain(renderToStaticMarkup(<RateEntry l="en" mode="single_enterprise" c={charge} d={recorded({ applied: several })} />)).includes("this department and currency pair"));
  assert.ok(plain(renderToStaticMarkup(<RateEntry l="en" mode="group" c={charge} d={recorded({ applied: { state: "none" } })} />)).includes("this group company and currency pair"));
  for (const k of ["ratedNote", "amountsFrom", "noRun", "notListed", "notConverted", "amountsFailed"] as const) {
    assert.ok(cv[k]("en", "single_enterprise").includes("internal cost run") && !cv[k]("en", "single_enterprise").includes("customer"), k);
    assert.ok(cv[k]("ko", "single_enterprise").includes("내부 비용 정산"), k);
    assert.notEqual(cv[k]("ar", "msp"), cv[k]("ar", "single_enterprise"), k);
  }
  assert.ok(cv.entrySeveral("ar", "group", 2).includes("لهذه الشركة في المجموعة"));
});

test("the rate facts name the snapshot even when the snapshot cannot be read (N6)", () => {
  const text = plain(renderToStaticMarkup(<RateEntry l="en" mode="msp" c={charge} d={{ ...recorded(), snapshot: null, applied: null, snapshotError: new AdminError("denied", [], 0, "", "permission_denied") }} />));
  assert.ok(text.includes("snap-1") && text.includes(f.problem("en", "denied")));
});

test("the guidance sits in two closed sections, explains mixed source currencies and no longer says v10 conversion is refused", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(<Guidance l={l} mode="msp" onView={() => undefined} />);
    const text = plain(html);
    assert.equal((html.match(/<details class="fx-guide">/g) ?? []).length, 2, l);
    assert.ok(text.includes(cv.reasonTitle(l, "source_currency_mixed")) && text.includes(cv.reasonNext(l, "source_currency_mixed")) && html.includes("source_currency_mixed"), l);
    assert.ok(html.includes("#/rates?lang=" + l + "&amp;view=setup") && html.includes("#/billing-runs?lang=" + l + "&amp;view=charges"), l);
    assert.ok(!/fx_with_v10|FOCUS \(v10\)/.test(html), l);
  }
  const open = renderToStaticMarkup(<Guidance l="en" mode="single_enterprise" onView={() => undefined} stepsOpen />);
  assert.equal((open.match(/<details class="fx-guide" open="">/g) ?? []).length, 1);
  assert.ok(plain(open).includes("Internal cost runs › Charges"));
});

test("converted charges list five columns, the candidate ID opens the detail, and the snapshot column is wide-only", () => {
  const list = { converted: [charge, convertedOf(rawCandidate({ id: "cand-v10", rating_total: "12.34", converted_total: "16834", fx_snapshot: "snap-9" }))!], unconverted: 3 };
  for (const l of locales) {
    const html = rows(list, "msp", l);
    const text = plain(html);
    assert.equal((html.match(/<col[\s/>]/g) ?? []).length, 6, l);
    assert.equal((html.match(/class="[^"]*fx-wide/g) ?? []).length, 1 + 1 + 2, l);
    assert.equal((html.match(/<col class="col-money"/g) ?? []).length, 2, l);
    assert.equal((html.match(/class="button fx-link fx-open"/g) ?? []).length, 2, l);
    assert.ok(text.includes(cv.openDetails(l)) && !html.includes(`>${f.details(l)}</th>`), l);
    assert.equal((html.match(/data-part="rated"/g) ?? []).length, 2, l);
    assert.equal((html.match(/data-part="billed"/g) ?? []).length, 2, l);
    assert.ok(text.includes(cv.colRated(l)) && text.includes(cv.colBilled(l, "msp")) && text.includes(cv.unconverted(l, 3)) && text.includes(cv.shown(l, 2, true)), l);
    assert.ok(text.includes("12.34 USD") && text.includes("16,834 KRW"), l);
  }
  assert.ok(plain(rows(list, "group")).includes("Group company"));
  const empty = plain(rows({ converted: [], unconverted: 0 }));
  assert.ok(empty.includes(f.emptyView("en", "charges")) && !empty.includes("0 other"));
  assert.ok(plain(rows({ converted: [], unconverted: 1 })).includes("1 other charge candidate has no conversion: it is"));
});

test("opening a second charge remounts the detail, so focus moves to its heading (R7)", () => {
  const other = convertedOf(rawCandidate({ id: "cand-2" }))!;
  const a = ChargeDetail({ l: "en", mode: "msp", c: charge, state: { status: "loading" }, onRetry: () => undefined, onClose: () => undefined });
  const b = ChargeDetail({ l: "en", mode: "msp", c: other, state: { status: "loading" }, onRetry: () => undefined, onClose: () => undefined });
  assert.deepEqual([a.key, b.key], ["cand-1", "cand-2"]);
  assert.equal(a.props.id, detailId);
});

test("the detail loader reads the snapshot, then the bill run named by the applied entry", async () => {
  const calls: string[] = [];
  const reads = { snapshot: async (id: string) => { calls.push("snapshot " + id); return snapshot(); } };
  const ok = await loadConversion(reads, { explained: async (p, c, id) => { calls.push(`explain ${p} ${c} ${id}`); return { state: "recorded", fx: recordedFxOf(rawFx())! }; } }, charge);
  assert.deepEqual(calls, ["snapshot snap-1", "explain 2026-11 c1 cand-1"]);
  assert.equal(ok.amounts.state, "recorded");
  const none = await loadConversion(reads, { explained: async () => { throw new AdminError("invalid", [], 0, "", "unsupported_command", "r"); } }, charge);
  assert.equal(none.amounts.state, "no_run");
  const broken = await loadConversion(reads, { explained: async () => { throw new Error("x"); } }, charge);
  assert.equal(broken.amounts.state, "failed");
  const several = await loadConversion({ snapshot: async () => ({ ...snapshot(), entries: [snapshot().entries[0], { ...snapshot().entries[0], need: { ...snapshot().entries[0].need, id: "n2" } }] }) }, { explained: async () => { throw new Error("not called"); } }, charge);
  assert.deepEqual([several.applied?.state, several.amounts.state], ["several", "unknown"]);
  const lost = await loadConversion({ snapshot: async () => { throw new AdminError("denied", [], 0, "", "permission_denied"); } }, { explained: async () => { throw new Error("not called"); } }, charge);
  assert.deepEqual([lost.snapshot, lost.amounts.state], [null, "unknown"]);
});
