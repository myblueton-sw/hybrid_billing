import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { historyPath, loadEntry, loadPage, localDayEnd, localDayStart, pageOf, periodProblem, ReadRefused, type Filters } from "./api";
import { actionLabel, groupLabel, outcomeLabel } from "./copy";
import { interimEntries, mergedSteps } from "../../../../app/interim-panels";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { ActivityBody, CoverageBody, DiffBody, EntryDetail, FilterBar, filtersOf } = await import("./Screen");

const none: Filters = { group: "", actor: "", from: "", to: "" };
const tok = (n: number) => ("tok" + String(n).padStart(3, "0")).padEnd(22, "A");
const entry = (over: Record<string, unknown> = {}) => ({
  id: tok(12),
  at: "2026-12-12T09:30:05Z",
  actor: "sample-admin",
  actor_name: "admin@example.invalid",
  path: "console",
  command: "contract.start_approve",
  group: "contract",
  target: "sample-contract-01",
  target_name: "North managed cloud (sample)",
  outcome: "completed",
  replay: false,
  ...over,
});
const body = (over: Record<string, unknown> = {}) => ({
  schema: 1,
  read_only: true,
  now: "2026-12-12T10:00:00Z",
  retention_hours: 8,
  entries: [
    entry(),
    entry({ id: tok(11), actor: "gone-user", actor_name: "", command: "fx.policy_record", group: "other", target: "", target_name: "", outcome: "permission_denied" }),
    entry({ id: tok(10), command: "pricing_policy.capture", group: "pricing", target: "intake", target_name: "", outcome: "weird_code", replay: true }),
  ],
  next: tok(10),
  scan_stopped: false,
  scan_budget: 5000,
  actors: [{ id: "sample-admin", name: "admin@example.invalid" }, { id: "sample-admin-2", name: "admin2@example.invalid" }],
  groups: ["contract", "pricing", "charge", "closing", "organization", "access", "sources", "other"],
  ...over,
});
const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ");
const loaded = (raw = body()) => {
  const page = pageOf(raw);
  return { page, entries: page.entries, next: page.next, stopped: page.scanStopped, more: "idle" as const };
};

test("R02 left the interim registry because S9.4 merged", () => {
  assert.ok(mergedSteps.includes("S9.4"));
  assert.equal(interimEntries.some((e) => e.screen === "R02"), false);
});

test("the read contract is parsed strictly and a malformed body is refused", () => {
  const page = pageOf(body());
  assert.equal(page.entries.length, 3);
  assert.equal(page.entries[0].targetName, "North managed cloud (sample)");
  assert.equal(page.retentionHours, 8);
  for (const bad of [
    body({ entries: [entry({ group: "billing" })] }),
    body({ entries: [entry({ id: "12" })] }),
    body({ entries: [entry({ sequence: 12, id: undefined })] }),
    body({ entries: [entry({ actor: "bad id" })] }),
    body({ entries: [entry({ at: "yesterday" })] }),
    body({ next: "x" }),
    body({ scan_stopped: "no" }),
    body({ actors: "none" }),
  ])
    assert.throws(() => pageOf(bad), /invalid_response/);
});

test("filters become a bounded query; local dates become instants and a bad period sends no period", () => {
  assert.equal(historyPath(none), "/history");
  assert.equal(historyPath({ ...none, group: "pricing", actor: "sample-admin" }, tok(40), 1), `/history?group=pricing&actor=sample-admin&before=${tok(40)}&limit=1`);
  assert.equal(historyPath(none, "40"), "/history");
  assert.equal(historyPath({ ...none, group: "everything", actor: "bad id" }), "/history");
  const from = localDayStart("2026-12-01"), to = localDayEnd("2026-12-31");
  assert.match(from, /^2026-1[12]-\d\dT\d\d:\d\d:\d\dZ$/);
  assert.equal(new Date(to).getTime() - new Date(localDayStart("2026-12-31")).getTime(), 24 * 3600 * 1000);
  assert.equal(historyPath({ ...none, from: "2026-12-01", to: "2026-12-31" }), `/history?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  assert.equal(periodProblem({ ...none, from: "2026-02-30" }), "from");
  assert.equal(periodProblem({ ...none, from: "2026-12-05", to: "2026-12-01" }), "order");
  assert.equal(historyPath({ ...none, from: "2026-12-05", to: "2026-12-01" }), "/history");
  assert.deepEqual(filtersOf(new URLSearchParams("hist-group=nope&hist-actor=a&hist-from=2026-12-01")), { group: "", actor: "a", from: "2026-12-01", to: "" });
});

test("refusals keep their meaning and a single entry is read with before and limit", async () => {
  const seen: string[] = [];
  const ok = { read: async (p: string) => (seen.push(p), body({ entries: [entry()], next: "" })) };
  const one = await loadEntry(ok, tok(12));
  assert.equal(one.entry?.id, tok(12));
  assert.equal(seen[0], `/history?entry=${tok(12)}`);
  assert.equal((await loadEntry({ read: async () => body({ entries: [] }) }, tok(12))).entry, undefined);
  await assert.rejects(loadPage({ read: async () => Promise.reject({ failure: "denied", code: "permission_denied" }) }, none), (e) => e instanceof ReadRefused && e.failure === "denied");
  await assert.rejects(loadPage({ read: async () => Promise.reject({ failure: "unauthenticated", code: "unauthenticated" }) }, none), (e) => e instanceof ReadRefused && e.failure === "unauthenticated");
  await assert.rejects(loadPage({ read: async () => Promise.reject({ code: "dependency_unavailable" }) }, none), (e) => !(e instanceof ReadRefused) && (e as { code: string }).code === "dependency_unavailable");
});

test("rows lead with names, show refusals in words, keep unknown codes visible and say more may exist", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(<ActivityBody l={l} data={loaded()} filters={none} utc={false} params={new URLSearchParams("view=events")} onChange={() => undefined} onOlder={() => undefined} />);
    const text = visible(html);
    assert.ok(text.indexOf("North managed cloud (sample)") < text.indexOf("sample-contract-01"), l);
    assert.ok(text.includes(actionLabel(l, "contract.start_approve")), l);
    assert.ok(text.includes(outcomeLabel(l, "permission_denied")), l);
    assert.ok(text.includes("weird_code"), l);
    assert.ok(text.includes("fx.policy_record") && text.includes(groupLabel(l, "other")), l);
    assert.ok(html.includes(`href="#/history?view=detail&amp;hist-entry=${tok(12)}"`), l);
    assert.match(html, /<time dateTime="2026-12-12T09:30:05Z"/);
  }
  const en = visible(renderToStaticMarkup(<ActivityBody l="en" data={loaded()} filters={none} utc={true} params={new URLSearchParams()} onChange={() => undefined} onOlder={() => undefined} />));
  assert.match(en, /3 shown; more may exist/);
  assert.match(en, /Dec 12, 2026, 9:30:05\s?AM UTC/);
  assert.match(en, /No longer listed/);
  assert.match(en, /Workspace-wide/);
  assert.match(en, /Repeated request/);
  assert.match(en, /Show older/);
  assert.ok(en.indexOf("Source files") < en.indexOf("intake"));
});

test("empty, filtered and stopped states are stated, never shown as zero", () => {
  const empty = loaded(body({ entries: [], next: "" }));
  const all = visible(renderToStaticMarkup(<ActivityBody l="en" data={empty} filters={none} utc={false} params={new URLSearchParams()} onChange={() => undefined} onOlder={() => undefined} />));
  assert.match(all, /No activity shown/);
  assert.match(all, /Nobody has changed a record/);
  assert.doesNotMatch(all, /\b0 shown/);
  const filtered = visible(renderToStaticMarkup(<ActivityBody l="en" data={empty} filters={{ ...none, group: "charge" }} utc={false} params={new URLSearchParams()} onChange={() => undefined} onOlder={() => undefined} />));
  assert.match(filtered, /No kept command matches these filters/);
  assert.match(filtered, /Clear filters/);
  const stopped = loaded(body({ entries: [], next: tok(700), scan_stopped: true }));
  const s = visible(renderToStaticMarkup(<ActivityBody l="en" data={stopped} filters={none} utc={false} params={new URLSearchParams()} onChange={() => undefined} onOlder={() => undefined} />));
  assert.match(s, /stopped after checking 5,000 of this workspace/);
  assert.match(s, /Continue searching/);
});

test("the person filter appears only when it can narrow the list; a bad period is explained", () => {
  const one = renderToStaticMarkup(<FilterBar l="en" filters={none} actors={[{ id: "a", name: "a@example.invalid" }]} utc={false} onChange={() => undefined} />);
  assert.doesNotMatch(one, /id="r02-actor"/);
  const two = renderToStaticMarkup(<FilterBar l="en" filters={none} actors={[{ id: "a", name: "A" }, { id: "b", name: "B" }]} utc={false} onChange={() => undefined} />);
  assert.match(two, /id="r02-actor"/);
  assert.doesNotMatch(two, /disabled/);
  const bad = visible(renderToStaticMarkup(<FilterBar l="en" filters={{ ...none, from: "2026-12-05", to: "2026-12-01" }} actors={[]} utc={true} onChange={() => undefined} />));
  assert.match(bad, /The end date is before the start date/);
});

test("detail, before-and-after and coverage tabs carry real content in every language", () => {
  const page = pageOf(body());
  for (const l of ["en", "ko", "ar"] as const) {
    const detail = visible(renderToStaticMarkup(<EntryDetail l={l} entry={page.entries[0]} utc={false} />));
    assert.ok(detail.includes("admin@example.invalid") && detail.includes("North managed cloud (sample)") && detail.includes("contract.start_approve"), l);
    const diff = renderToStaticMarkup(<DiffBody l={l} lang={l} />);
    for (const path of ["contracts", "rates", "approvals", "organizations", "access"]) assert.match(diff, new RegExp(`href="#/${path}\\?`), `${l} ${path}`);
    const cover = visible(renderToStaticMarkup(<CoverageBody l={l} page={page} />));
    assert.ok(cover.includes("8"), l);
  }
  const en = visible(renderToStaticMarkup(<CoverageBody l="en" page={page} />));
  assert.match(en, /refused before the command ran are not listed/);
  assert.match(en, /cleared on restart/);
});
