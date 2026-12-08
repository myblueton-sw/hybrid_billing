import { test } from "node:test";
import assert from "node:assert/strict";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { runDetailOf, runListOf, type EvictedRun, type LiveRun } from "./api";
import { LiveDetail, TombstoneDetail } from "./RunDetail";
import { RunTable } from "./RunList";
import { RightsBlock, ReadBody } from "./parts";
import { ProfileProblem } from "./Profile";
import { LinesTable } from "./RunRecords";
import { listBody, liveBody, readyCostUndetermined, tombstoneBody, withReadiness } from "./fixtures";

const noop = () => undefined;
const live = (body: unknown) => runDetailOf(body) as LiveRun;
const detail = (body: unknown, l: Locale = "en") => renderToStaticMarkup(<LiveDetail l={l} d={live(body)} heading={<h3>run</h3>} />);
const text = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ");
const indicator = (html: string, name: string) => html.match(new RegExp(`data-indicator="${name}" data-value="([a-z_]+)"`))?.[1];

test("the fixture shows ready to bill and an undetermined cost as two separate indicators", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = detail(readyCostUndetermined, l);
    assert.equal(indicator(html, "billing"), "ready");
    assert.equal(indicator(html, "cost"), "undetermined");
    assert.equal((html.match(/rs-indicator-value/g) ?? []).length, 2);
  }
  const en = text(detail(readyCostUndetermined));
  assert.match(en, /Billing readiness Ready to bill/);
  assert.match(en, /Internal cost status Undetermined/);
  assert.match(en, /Ready to bill · internal cost undetermined/);
});

test("ready and determined, not ready with grouped reasons and their codes", () => {
  assert.match(text(detail(liveBody)), /Ready to bill · internal cost determined/);
  const html = text(detail(withReadiness({ verdict: "not_ready", cost: "undetermined", reasons: ["superseded", "inputs_unavailable", "lines_unchecked"] })));
  const order = ["Permanent", "To resolve", "Temporary — rechecked on every read"].map((h) => html.indexOf(h));
  assert.ok(order.every((n) => n >= 0) && order[0] < order[1] && order[1] < order[2], html);
  for (const code of ["superseded", "inputs_unavailable", "lines_unchecked"]) assert.ok(html.includes(code));
});

test("the recorded values always sit under their own heading, after the current standing", () => {
  const html = text(detail(withReadiness({ verdict: "not_ready", cost: "undetermined", reasons: ["input_superseded"] })));
  const current = html.indexOf("Current standing"), recorded = html.indexOf("As recorded at the last close"), reconciled = html.indexOf("Every line checked, as recorded");
  assert.ok(current >= 0 && recorded > current && reconciled > recorded, html);
  assert.match(text(detail({ ...liveBody, state: "open", recorded: { verdict: "", reconciled: false, unchecked: 0 } })), /This run has not been closed; nothing is recorded yet\./);
});

test("an internal side that is not computed is never shown as 0", () => {
  const html = text(detail({ ...liveBody, internal_posted: false, internal: "", residual: "" }));
  assert.match(html, /Internal side not computed yet/);
  assert.doesNotMatch(html, /Internal side 0/);
});

test("refusals come from the read, the correction blocker names its revision, and no block never promises success", () => {
  const blocked = text(detail({ ...liveBody, revision: 2, refusals: { void: ["billing_linked"], correction: ["superseded"] } }));
  assert.match(blocked, /A void would be refused now: Linked to billing billing_linked/);
  assert.match(blocked, /Blocks a correction only to a revision below r2/);
  const clear = text(detail(liveBody));
  assert.match(clear, /No block is recorded now; the server rechecks when you send\./);
  assert.doesNotMatch(clear, /will succeed/);
});

test("a linked run that is not ready states the billing consequence, and there is no link action", () => {
  const html = detail(withReadiness({ verdict: "not_ready", cost: "undetermined", reasons: ["inputs_unavailable"] }, { billing_link: { customer: "c1", period: "2026-10", artifact: "a", bundles_as_recorded: [], sealed_as_recorded: false, linked: "2026-11-16T09:00:00Z" } }));
  assert.match(text(html), /charge approvals for this customer and period are refused/);
  assert.match(text(html), /This screen does not create or remove billing links\./);
  assert.doesNotMatch(html, /<button/);
});

test("a tombstone shows only recorded facts and no live readiness", () => {
  const html = renderToStaticMarkup(<TombstoneDetail l="en" d={runDetailOf(tombstoneBody) as EvictedRun} heading={<h3>gone</h3>} />);
  assert.match(text(html), /Removed by retention on .*2046.*\. The recorded facts are kept; there is no live readiness\./);
  assert.match(text(html), /No customer recorded/);
  assert.doesNotMatch(html, /class="rs-state"/);
  assert.doesNotMatch(html, /data-indicator/);
  assert.doesNotMatch(text(html), /Ready to bill|Not ready/);
});

test("the run list shows the verdict as recorded, removed rows and a count that is not a total claim", () => {
  const html = text(renderToStaticMarkup(<RunTable l="en" list={runListOf(listBody)} selected="sample-recon-ready" onSelect={noop} />));
  assert.match(html, /2 shown of 2/);
  assert.match(html, /Removed by retention/);
  assert.match(html, /Explained/);
  assert.doesNotMatch(html, /Explained explained/);
  assert.doesNotMatch(html, /Ready to bill|Undetermined/);
  assert.match(text(renderToStaticMarkup(<RunTable l="en" list={runListOf({ ...listBody, runs: [], total: 0 })} selected="" onSelect={noop} />)), /No reconciliation runs in this workspace yet\./);
});

test("the rights block says what the caller can and cannot do, or that rights are unknown", () => {
  const html = text(renderToStaticMarkup(<RightsBlock l="en" rights={{ run: true, explain: false, approve: true }} />));
  assert.match(html, /You can Open, close and reopen runs/);
  assert.match(html, /You cannot Add explanation lines/);
  assert.match(text(renderToStaticMarkup(<RightsBlock l="en" rights={null} />)), /Your rights could not be read/);
});

test("every read state renders its own message", () => {
  const body = (read: Parameters<typeof ReadBody>[0]["read"]) => text(renderToStaticMarkup(<ReadBody l="en" read={read} onRetry={noop}>{() => "DATA"}</ReadBody>));
  assert.match(body({ state: "loading" }), /Reading reconciliation records/);
  const failed = body({ state: "error", error: new AdminError("busy", [], 0, "", "dependency_unavailable", "req-1") });
  assert.match(failed, /The reconciliation service is not answering\. Nothing was changed\./);
  assert.match(failed, /dependency_unavailable/);
  assert.match(failed, /req-1/);
  assert.match(failed, /Try again/);
  assert.match(body({ state: "error", error: new AdminError("denied", [], 0, "", "permission_denied") }), /You don&#x27;t have permission to view Reconciliation and differences\./);
  assert.match(body({ state: "error", error: new AdminError("unauthenticated", [], 0, "", "unauthenticated") }), /Your session ended/);
  const missing = body({ state: "error", error: new AdminError("unavailable", [], 0, "", "unsupported_command") });
  assert.match(missing, /This run is not available\./);
  assert.doesNotMatch(missing, /Try again|exist/);
  assert.match(body({ state: "error", error: new AdminError("stage", [], 0, "", "invalid_stage") }), /Parts and lines are listed after the run is closed\./);
  assert.equal(body({ state: "ready", data: 1 }).trim(), "DATA");
});

test("the profile outside the installation workspace is a sentence, not an error", () => {
  assert.match(text(renderToStaticMarkup(<ProfileProblem l="en" error={new AdminError("denied", [], 0, "", "permission_denied")} onRetry={noop} />)), /installation-wide and is not shown in this workspace/);
});

test("a recorded line check is never labelled as checked now", () => {
  const html = text(renderToStaticMarkup(<LinesTable l="en" records={{ kind: "page", page: { rows: [{ line: "l1", category: "tax", amount: "1.5", currency: "USD", itemType: "document_line", item: "tax", evidence: "e", check: null }], total: 1, after: 0, limit: 25 } }} />));
  assert.match(html, /Check as recorded/);
  assert.match(html, /Not checked, as recorded/);
});

test("identifiers, codes and amounts are isolated left to right in Arabic", () => {
  const html = detail(liveBody, "ar");
  assert.match(html, /<bdi dir="ltr" class="rs-money">16.50 USD<\/bdi>/);
  assert.match(html, /<bdi dir="ltr" class="rs-code">SYN-RECON-READY<\/bdi>/);
});

test("a permanent reason on a linked run is never promised to clear", () => {
  const html = text(detail(withReadiness({ verdict: "not_ready", cost: "undetermined", reasons: ["superseded"] }, { billing_link: { customer: "c1", period: "2026-10", artifact: "a", bundles_as_recorded: [], sealed_as_recorded: false, linked: "" } })));
  assert.match(html, /refused while it is not ready; a permanent reason cannot be cleared yet \(owner decision pending\)/);
  assert.doesNotMatch(html, /until it is ready again/);
});

test("the list carries compact and full cells, and evidence breaks only at colons", () => {
  const html = renderToStaticMarkup(<RunTable l="en" list={runListOf(listBody)} selected="sample-recon-ready" onSelect={noop} />);
  assert.equal((html.match(/<th scope="col"/g) ?? []).length, 6);
  assert.match(html, /class="rs-compact-only rs-row-sub">Verdict as recorded: Explained/);
  assert.match(html, /<button type="button" class="rs-run-id"/);
  const lines = renderToStaticMarkup(<LinesTable l="en" records={{ kind: "page", page: { rows: [{ line: "l1", category: "tax", amount: "1.5", currency: "USD", itemType: "document_line", item: "tax", evidence: "synthetic:SYN-1:tax", check: { item: "tax", amount: "1.5", currency: "USD", digest: "d", artifact: "a", extracted: false, at: "2026-11-16T09:00:00Z" } }], total: 1, after: 0, limit: 25 } }} />);
  assert.match(lines, /<span>synthetic:<\/span><wbr\/><span>SYN-1:<\/span><wbr\/><span>tax<\/span>/);
  assert.equal((lines.match(/class="rs-line"/g) ?? []).length, 2);
});

test("an explained sum that is absent reads in words, and rights show only held and lacking groups", () => {
  assert.match(text(detail({ ...liveBody, explained: "" })), /Explained No explanation lines yet/);
  const all = text(renderToStaticMarkup(<RightsBlock l="en" rights={{ run: true, explain: true, approve: true }} />));
  assert.doesNotMatch(all, /You cannot/);
});
