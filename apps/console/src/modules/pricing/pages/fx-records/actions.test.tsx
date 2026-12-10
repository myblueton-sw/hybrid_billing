import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import type { Locale } from "../../../../shared/types";
import { rawSnapshot } from "./fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { CommandCx, VersionActions, SnapshotActions, SettingsActions, PolicyRecord, RateActions, CalendarActions } = await import("./Actions");
const { Overview } = await import("./Screen");
const { VersionRows } = await import("./Views");
const { versionOf, snapshotOf, revisionOf, calendarOf } = await import("./api");
const { c } = await import("./command-copy");
const { f } = await import("./copy");
const { AppliedRate } = await import("../../../issuance/pages/approval-inbox/documents/FXFacts");

const locales: Locale[] = ["en", "ko", "ar"];
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/&gt;/g, ">").replace(/\s+/g, " ");
const hash = "e".repeat(64);
const cx = (l: Locale, me: string, active = "") => ({ l, api: {} as never, me, revision: async () => "r1", onSaid: () => undefined, onSignedOut: () => undefined, active, setActive: () => undefined });
const wrap = (l: Locale, me: string, node: React.ReactNode, active = "") => renderToStaticMarkup(<CommandCx.Provider value={cx(l, me, active)}>{node}</CommandCx.Provider>);
const attributes = { level: "contract", key: "con-1", purpose: "billing", source: "USD", target: "KRW" };
const requested = versionOf({ version: 2, effective: "2026-11-20", method: "dated", rate_source: "bank", series: "deal", construction: "direct", rule: "hold", spread: "0", fee: "0", quote_scale: 2,
  quote_mode: "half_even", tolerance: "0.0001", quantum: "1", amount_mode: "half_even", digest: hash, state: "awaiting_approval", author: "alice", request: { request: "q", requester: "alice" },
  approval_request: { request: "q", state: "pending", current: true, requester: "alice", requested_at: "2026-12-01T00:00:00Z", decisions: [] } });
const approved = (raw: Record<string, unknown>) => ({ ...raw, approval_request: { request: "q", state: "approved", current: true, requester: "alice", requested_at: "2026-12-01T00:00:00Z", decisions: [{ actor: "bob", verdict: "approve", reason: "", at: "2026-12-01T01:00:00Z" }] } });

test("the proposer sees that a second person must approve, with the buttons explained rather than removed", () => {
  for (const l of locales) {
    const html = wrap(l, "alice", <VersionActions id="usd" attributes={attributes} v={requested} onDone={() => undefined} />);
    assert.equal((html.match(/aria-disabled="true"/g) ?? []).length, 3, l);
    assert.ok(/aria-describedby="fx-why-policy-usd-2-0"/.test(html) && html.includes('id="fx-why-policy-usd-2-0"'), l);
    assert.ok(plain(html).includes(c.blockedSelf(l, "policy")) && plain(html).includes(c.right(l, "approve_fx_changes")), l);
    assert.ok(!html.includes(" disabled=\"\""), l);
  }
});

test("the approver sees exactly the version values, read-only, before approving", () => {
  const html = wrap("en", "bob", <VersionActions id="usd" attributes={attributes} v={requested} onDone={() => undefined} />, "policy-usd-2|fx.policy_approve");
  assert.equal((html.match(/aria-disabled="true"/g) ?? []).length, 1);
  const text = plain(html);
  assert.ok(text.includes(c.unapproved("en", "policy")) && text.includes(c.requestState("en", "pending", "policy")));
  for (const want of ["usd v2", "USD/KRW", "2026-11-20", "bank/deal", "half_even / 2", "0.0001", "alice → alice", hash, c.approverNote("en", hash.slice(0, 12))]) assert.ok(text.includes(want), want);
  assert.equal((html.match(/<input/g) ?? []).length, 0);
});

test("release is explained as needing a prior approval and turned off when the owner has not decided", () => {
  const s = snapshotOf(approved({ ...rawSnapshot(), state: "prepared", preparer: "alice", request: { request: "q", requester: "alice" } }));
  const html = wrap("en", "carol", <SnapshotActions s={s} onDone={() => undefined} />, "snapshot-snap-1|fx.snapshot_release");
  const text = plain(html);
  assert.ok(text.includes(c.releaseNote("en")) && text.includes(c.requestState("en", "approved", "snapshot")) && text.includes("bob · Approved") && !html.includes('aria-disabled="true"'));
  assert.ok(!text.includes("Approve this snapshot") && !text.includes("cannot see whether"));
  assert.ok(c.refusal("en", "capability", "snapshot", "").includes("owner"));
});

test("an accounting policy fixes spread and fee at zero instead of asking for them", () => {
  const html = wrap("en", "bob", <PolicyRecord scope="p" onDone={() => undefined} />, "p|fx.policy_record");
  assert.ok(html.includes('id="pv-policy_record-fx-spread"') && html.includes(c.insertExample("en")));
  assert.ok(plain(html).includes(c.methodHint("en")));
});

test("settings and the feed are changed from the status view, with rights stated before the buttons", () => {
  for (const l of locales) {
    const html = wrap(l, "bob", <SettingsActions quantaText="KRW:1,USD:0.01" offset={540} feed={null} onDone={() => undefined} />);
    const text = plain(html);
    assert.ok(text.indexOf(c.right(l, "administer_installation")) < text.indexOf(c.action(l, "fx.quanta_set")), l);
    for (const cmd of ["fx.quanta_set", "fx.offset_set", "fx.feed_configure", "fx.feed_run"] as const) assert.ok(text.includes(c.action(l, cmd)), `${l} ${cmd}`);
  }
  const status = { state: "ok", provider: "off", decisions: "pending", quanta: ["KRW:1"], offset: 0, bytes: 0, journalMiB: 1, reserveMiB: 1, counts: { keys: 0, policies: 0, calendars: 2, snapshots: 0, released: 0, pending: 0 }, feed: null };
  const overview = wrap("en", "bob", <Overview l="en" status={status} onView={() => undefined} />);
  assert.ok(/class="button fx-link" data-variant="ghost">2<span class="sr-only"> Open Business-day calendars/.test(overview), overview.slice(0, 200));
  assert.ok(plain(overview).includes(c.action("en", "fx.offset_set")));
});

test("B09 reads the applied rate from the document first and needs no snapshot read", () => {
  const header = { currency: "KRW", customer: "acme" } as never;
  const fx = { source_currency: "USD", rate: { level: "customer", policy: "usd-krw", version: 4, method: "dated", date: "2026-11-30", date_used: "2026-11-28", month: "", quoted_rate: "1350.50", unit: 1,
    sales_rate: "1364.0050", fee: "0.001", quantum: "1", amount_mode: "half_up" } } as never;
  const text = plain(renderToStaticMarkup(<AppliedRate l="en" header={header} fx={fx} state={{ status: "idle" }} />));
  for (const want of ["1 USD = 1364.0050 KRW", "1 USD = 1350.50 KRW", "2026-11-28", "usd-krw v4", "half_up / 1"]) assert.ok(text.includes(want), want);
  assert.ok(!text.includes("Reading"));
});

test("actions are grouped by the right they need, with withdrawal last and confirmed as destructive", async () => {
  const { destructive } = await import("../../../../shared/preservation/model");
  assert.ok(destructive.has("fx.policy_withdraw") && destructive.has("fx.snapshot_withdraw"));
  const text = plain(wrap("en", "bob", <VersionActions id="usd" attributes={attributes} v={requested} onDone={() => undefined} />));
  const at = ["Approve FX changes:", "Approve this version", "Reject this version", "Activate FX:", "Activate this version", "Author FX policies:", "Withdraw this version"].map((s) => text.indexOf(s));
  assert.ok(at.every((n, i) => n >= 0 && (i === 0 || n > at[i - 1])), String(at));
});

test("the next version keeps policy, scope, pair and purpose fixed and starts from the latest method and values", () => {
  const html = wrap("en", "bob", <PolicyRecord scope="n" attributes={{ ...attributes, policy: "usd" }} last={requested} onDone={() => undefined} />, "n|fx.policy_record");
  assert.ok(!html.includes('id="pv-policy_record-fx-policy"') && !html.includes('id="pv-policy_record-fx-level"') && !html.includes("fx-n-purpose"));
  assert.ok(html.includes('value="3"') && html.includes('value="bank"') && html.includes('<option value="dated" selected=""'));
  assert.ok(plain(html).includes(c.nextVersionNote("en")) && plain(html).includes("USD/KRW"));
});

test("an accounting policy states that spread and fee are recorded as zero", () => {
  assert.equal(c.accountingFixed("en"), "Accounting rates use no spread and no fee; both are recorded as 0.");
  for (const l of locales) assert.ok(c.voidNote(l).length > 20 && c.accountingFixed(l).length > 20, l);
});

test("the void approver sees who voided and why, and the calendar approver sees weekday names", () => {
  const k = { source: "bank", series: "deal", base: "USD", quote: "KRW", date: "2026-11-17" };
  const r = revisionOf({ revision: 1, state: "void_awaiting_approval", unit: 1, value: "1350", origin: "manual", evidence: "doc-1", recorder: "alice", void: { voider: "carol", reason: "duplicate", at: "2026-11-18" } });
  const text = plain(wrap("en", "bob", <RateActions k={k} revisions={[r]} onDone={() => undefined} />, "rate-bank-deal-USDKRW-2026-11-17|fx.void_approve"));
  assert.ok(text.includes("Voided by") && text.includes("carol") && text.includes("Duplicate") && text.includes(c.approveVoidNote("en")), text);
  const cal = calendarOf({ id: "kr", revisions: [{ revision: 1, from: "2026-01-01", to: "2026-12-31", weekend: [0, 6], holidays: [], author: "alice", state: "awaiting_approval" }] });
  const ko = plain(wrap("ko", "bob", <CalendarActions id="kr" calendar={cal} onDone={() => undefined} />, "calendar-kr|fx.calendar_approve"));
  assert.ok(ko.includes("일, 토") && ko.includes(c.approveCalendarNote("ko")), ko);
});

test("the current feed is shown before it is replaced, and the form starts from it", () => {
  const feed = { source: "fxsim", series: "close", calendar: "kr", pairs: ["USD/KRW", "JPY/KRW"] };
  for (const l of locales) {
    const text = plain(wrap(l, "bob", <SettingsActions quantaText="" offset={0} feed={feed} onDone={() => undefined} />));
    assert.ok(text.includes(c.feedCurrent(l)) && text.includes(c.feedSourceSeries(l)) && text.includes("fxsim · close") && text.includes("USD/KRW, JPY/KRW"), l);
    assert.ok(new RegExp(`<h4>${c.feedCurrent(l)}</h4>`).test(wrap(l, "bob", <SettingsActions quantaText="" offset={0} feed={null} onDone={() => undefined} />)), l);
    assert.ok(plain(wrap(l, "bob", <SettingsActions quantaText="" offset={0} feed={null} onDone={() => undefined} />)).includes(c.feedNone(l)), l);
  }
  const open = wrap("en", "bob", <SettingsActions quantaText="" offset={0} feed={feed} onDone={() => undefined} />, "feed|fx.feed_configure");
  assert.ok(open.includes('value="USD/KRW,JPY/KRW"') && plain(open).includes(c.feedReplaces("en")));
});

test("Activate opens only for an approved, current request and never for its author or requester", () => {
  const v = versionOf(approved({ version: 2, state: "awaiting_approval", author: "alice", digest: hash, request: { request: "q", requester: "alice" } }));
  const html = wrap("en", "carol", <VersionActions id="usd" attributes={attributes} v={v} onDone={() => undefined} />);
  assert.ok(plain(html).includes("Activate this version") && !html.includes('aria-disabled="true"') && !plain(html).includes("Approve this version"));
  assert.equal((wrap("en", "alice", <VersionActions id="usd" attributes={attributes} v={v} onDone={() => undefined} />).match(/aria-disabled="true"/g) ?? []).length, 1);
});

const decided = (state: string, current: boolean, decisions: unknown[]) => versionOf({ version: 2, state: "awaiting_approval", author: "alice", digest: hash, request: { request: "q", requester: "alice" },
  approval_request: { request: "q", state, current, requester: "alice", requested_at: "2026-12-01T00:00:00Z", decisions } });
const rejection = { actor: "bob", verdict: "reject", reason: "missing_evidence", at: "2026-12-01T02:00:00Z" };

test("each decision shows its actor, verdict, reason and an isolated time, and a rejection says the same version can be requested again", () => {
  for (const l of locales) {
    const html = wrap(l, "alice", <VersionActions id="usd" attributes={attributes} v={decided("rejected", true, [rejection])} onDone={() => undefined} />, "policy-usd-2|fx.policy_request_approval");
    const text = plain(html);
    assert.ok(text.includes(c.decisionsTitle(l)) && text.includes(c.verdict(l, "reject")) && text.includes(f.state(l, "missing_evidence")), l);
    assert.ok(/<bdi[^>]*>bob<\/bdi>/.test(html) && /<bdi[^>]*>2026-12-01T02:00:00Z<\/bdi>/.test(html), l);
    assert.ok(text.includes(c.requestState(l, "rejected", "policy")) && c.requestState(l, "rejected", "policy") !== c.requestState(l, "rejected", "snapshot"), l);
    assert.ok(text.includes(c.action(l, "fx.policy_request_approval")) && !html.includes('aria-disabled="true"'), l);
  }
  assert.ok(c.requestState("en", "rejected", "policy").includes("request approval again for this same version"));
  assert.ok(c.requestState("en", "rejected", "snapshot").includes("request approval again for this same snapshot"));
});

test("approved is split by what comes next, and an unavailable approvals store is named", () => {
  for (const l of locales) {
    assert.notEqual(c.requestState(l, "approved", "policy"), c.requestState(l, "approved", "snapshot"), l);
    assert.notEqual(c.requestState(l, "unavailable", "policy"), "unavailable", l);
    assert.notEqual(c.requestShort(l, "unavailable", []), "unavailable", l);
  }
  assert.ok(c.requestState("en", "approved", "policy").includes("activate") && c.requestState("en", "approved", "snapshot").includes("release"));
  const text = plain(wrap("en", "carol", <VersionActions id="usd" attributes={attributes} v={decided("unavailable", false, [])} onDone={() => undefined} />, "policy-usd-2|fx.policy_request_approval"));
  assert.ok(text.includes(c.requestState("en", "unavailable", "policy")) && !text.includes(c.notCurrent("en")));
});

test("only the requester can ask again while their request is open but no longer current", () => {
  const v = decided("pending", false, []);
  for (const l of locales) {
    const other = wrap(l, "carol", <VersionActions id="usd" attributes={attributes} v={v} onDone={() => undefined} />);
    assert.ok(plain(other).includes(c.requestedByOther(l)) && (other.match(/aria-disabled="true"/g) ?? []).length === 1, l);
    assert.ok(!wrap(l, "alice", <VersionActions id="usd" attributes={attributes} v={v} onDone={() => undefined} />).includes('aria-disabled="true"'), l);
  }
});

test("the version table states the request briefly and leaves instructions to the actions", () => {
  for (const l of locales) {
    const rows = [decided("rejected", true, [rejection]), { ...decided("approved", true, [{ actor: "bob", verdict: "approve", reason: "", at: "2026-12-01T01:00:00Z" }]), version: 3 }];
    const text = plain(renderToStaticMarkup(<VersionRows l={l} rows={rows} />));
    assert.ok(text.includes(c.requestShort(l, "rejected", [])) && text.includes(c.requestShort(l, "approved", ["bob"])), l);
    assert.ok(!text.includes(c.requestState(l, "rejected", "policy")) && !text.includes(c.requestState(l, "approved", "policy")), l);
  }
  assert.equal(c.requestShort("en", "approved", ["bob"]), "Approved by bob");
});
