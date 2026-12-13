import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { charge } from "./inbox-fixture";
import type { BulkBinding, BulkState } from "./use-bulk";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { RequestTable } = await import("./RequestTable");
const { BulkConfirm, BulkProgress } = await import("./BulkApprove");
const { FourEyesLine } = await import("./ExplainPane");
const { InboxTabs } = await import("./Tabs");

const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const binding = (state: BulkState) => ({ state, available: true, open() {}, edit() {}, cancel() {}, clear() {}, async start() {} }) as BulkBinding;
const rows = () => [
  charge("a", { previous_approved: { currency: "USD", amount: "9.00", change: "1.00" } }),
  charge("b", { customer_name: null, origin: "sample" }),
  charge("c", { author: { id: "me", label: "Me" } }, "5.00", "EUR"),
  charge("d", { previous_approved: { currency: "EUR", amount: "7.00", change: null } }),
];

test("rows show customer, period, kind, amount, change, people, waiting since and blockers", () => {
  const picking = { picked: new Set(["a"]), set: () => {} };
  const html = renderToStaticMarkup(<RequestTable l="en" records={rows()} selected={undefined} select={() => {}} actor="me" capability picking={picking} eligible={rows().filter((r) => r.id !== "c")} locked={false} />);
  const text = visible(html);
  for (const h of ["Customer", "Period", "Kind", "Amount", "Change", "Prepared by / Requested by", "Waiting since", "Blockers"]) assert.match(html, new RegExp(`data-label="${h.replace(/\//g, "\\/")}"`));
  assert.match(text, /Customer a/);
  assert.match(text, /ID contract-b \(no name recorded\)/);
  assert.match(text, /Sample/);
  assert.match(text, /\+1\.00 USD/);
  assert.match(text, /vs previous approved month 9\.00 USD/);
  assert.match(html, /title="No previous approved month">No prior approval</);
  assert.match(text, /another currency; no change shown/);
  assert.match(text, /Author A/);
  assert.match(text, /Requester B/);
  assert.match(text, /2027-02-01 09:30 UTC/);
  assert.match(text, /You prepared it/);
  assert.equal((html.match(/data-b09-pick=/g) ?? []).length, 3);
  assert.match(html, /data-b09-pick="a"/);
  assert.doesNotMatch(html, /data-b09-pick="c"/);
});

test("the split view keeps customer, period, amount and change, and folds the kind under the customer", () => {
  const html = renderToStaticMarkup(<RequestTable l="en" records={rows()} selected={rows()[0]} select={() => {}} actor="me" capability eligible={[]} locked={false} compact />);
  for (const h of ["Customer", "Period", "Amount", "Change"]) assert.match(html, new RegExp(`data-label="${h}"`));
  for (const h of ["Kind", "Blockers", "Waiting since"]) assert.doesNotMatch(html, new RegExp(`data-label="${h}"`));
  assert.match(html, /<span class="b09-sub">Charge<\/span>/);
});

test("the four-eyes line names both people and says whether the viewer can approve", () => {
  const can = visible(renderToStaticMarkup(<FourEyesLine l="en" record={charge("a")} actor="viewer" capability />));
  assert.match(can, /Prepared by Author A, requested by Requester B\. You can approve\./);
  const own = visible(renderToStaticMarkup(<FourEyesLine l="en" record={charge("a")} actor="requester" capability />));
  assert.match(own, /You requested this approval, so a different person must approve it\./);
  for (const l of ["ko", "ar"] as const) assert.doesNotMatch(visible(renderToStaticMarkup(<FourEyesLine l={l} record={charge("a")} actor="viewer" capability />)), /You can approve/);
});

test("the confirmation lists each row, totals per currency and the rows left out", () => {
  const [a, b, c, d] = rows();
  const html = renderToStaticMarkup(<BulkConfirm l="en" bulk={binding({ phase: "confirm", ready: [a, b, d, charge("e", {}, "2.50", "EUR")], excluded: [{ record: c, reason: "author" }], rationale: "", invalid: false })} />);
  const text = visible(html);
  assert.match(text, /Approve 4 charges/);
  assert.equal((html.match(/<tr>/g) ?? []).length, 5);
  assert.match(text, /3 in USD 30\.00 USD/);
  assert.match(text, /1 in EUR 2\.50 EUR/);
  assert.match(text, /never added together/);
  assert.match(text, /Left out Customer c 2027-01 ?: You prepared this charge/);
  assert.match(text, /at most one request per second/);
  assert.match(text, /confirm your identity once before the first approval/);
});

test("progress is announced live and failed rows keep their reason", () => {
  const [a, b, , d] = rows();
  const state: BulkState = { phase: "done", ready: [a, b, d], update: { stage: "done", rows: [
    { id: "a", phase: "approved", error: "" }, { id: "b", phase: "failed", error: "reauthentication_required" }, { id: "d", phase: "unknown", error: "service_unavailable" },
  ] } };
  const html = renderToStaticMarkup(<BulkProgress l="en" bulk={binding(state)} refresh={() => {}} />);
  const text = visible(html);
  assert.match(html, /role="status" aria-live="polite"/);
  assert.match(html, /<ol class="b09-bulk-results" aria-live="polite">/);
  assert.match(text, /Finished: 1 approved, 1 not approved, 1 outcome unknown, 0 not sent\./);
  assert.match(text, /no longer valid for this row/);
  assert.match(text, /Check History before approving this row again/);
  const padded = visible(renderToStaticMarkup(<BulkProgress l="en" bulk={binding({ phase: "done", ready: [charge("p", {}, "8904.2", "USD")], update: { stage: "done", rows: [{ id: "p", phase: "approved", error: "" }] } })} refresh={() => {}} />));
  assert.match(padded, /8,904\.20 USD/);
  const running = renderToStaticMarkup(<BulkProgress l="en" bulk={binding({ phase: "running", ready: [a, b], update: { stage: "running", rows: [{ id: "a", phase: "approved", error: "" }, { id: "b", phase: "checking", error: "" }] } })} refresh={() => {}} />);
  assert.match(visible(running), /Approving 2 of 2/);
});

test("the strip shows Pending, Decided and History and maps legacy keys", () => {
  const html = renderToStaticMarkup(<InboxTabs l="en" view="results" params={new URLSearchParams("lang=en&view=results&approval-cursor=x")} />);
  assert.match(html, /aria-current="page">History<\/a>/);
  assert.match(html, /href="#\/approvals\?lang=en&amp;view=pending">Pending<\/a>/);
  assert.match(visible(html), /Showing: ERP result evidence/);
  const plain = renderToStaticMarkup(<InboxTabs l="ko" view="decisions" params={new URLSearchParams("lang=ko")} />);
  assert.match(plain, /aria-current="page">결정됨<\/a>/);
  assert.doesNotMatch(plain, /b09-legacy/);
});
