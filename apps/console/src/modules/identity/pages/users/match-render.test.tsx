import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { detailOf, jobOf } from "../../../../service/identity-bulk";
import { b } from "./bulk-copy";
import { m } from "./match-copy";
import { fixedOfFields } from "./match-model";
import { noFilters } from "./filter-model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { FixedBar, MatchAction, BasisLine, FixedFacts, BasisFacts, fillAll } = await import("./Matching");
const { PreviewBody } = await import("./BulkPrepare");
const { SelectionBar } = await import("./Selection");
const { Settings } = await import("./RolePeriod");

const api = {} as AdminClient;
const langs: Locale[] = ["en", "ko", "ar"];
const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/'/g, "&#x27;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
const fixed = fixedOfFields({ draft: "bulk-draft-3", matched: "12", fixed_at: "2026-11-19T10:00:00Z", fixed_revision: "r77", "filter.role": "member", "filter.q": "zq-secret" }, 11);

test("the fixed bar shows the fixed line, read-only chips and no checkbox", () => {
  for (const l of langs) {
    const html = renderToStaticMarkup(<FixedBar l={l} f={fixed} filters={{ ...noFilters, role: "member", q: "zq-secret" }} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />);
    assert.ok(!html.includes("type=\"checkbox\""), l);
    assert.ok(html.includes("m01-chip m01-chip-fixed") && !html.includes("<button type=\"button\" id=\"m01-chip"), l);
    assert.ok(html.includes(esc(m.fixedNoChecks(l))) && html.includes(esc(m.discardList(l))) && html.includes(esc(b.prepare(l))), l);
    assert.ok(html.includes(">12<") && html.includes("r77") && html.includes(esc(m.baseRevision(l))), l);
    assert.ok(!html.includes(esc(m.keepsOwn(l))), l);
    const changed = renderToStaticMarkup(<FixedBar l={l} f={fixed} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />);
    assert.ok(changed.includes(esc(m.keepsOwn(l))), l);
  }
  const counted = renderToStaticMarkup(<FixedBar l="en" f={{ ...fixed, counted: 12 }} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />);
  assert.ok(counted.includes("for these filters") && !counted.includes("when counted"));
  assert.ok(renderToStaticMarkup(<FixedBar l="en" f={fixed} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />).includes("(11 when counted)"));
  const everyone = renderToStaticMarkup(<FixedBar l="en" f={fixedOfFields({ matched: "4", fixed_at: "2026-11-19T10:00:00Z" }, null)} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />);
  assert.ok(everyone.includes("everyone in the list") && !everyone.includes("m01-fixedfilters"));
});

test("the select-matching trigger names the filtered and the unfiltered case", () => {
  for (const l of langs) {
    const filtered = renderToStaticMarkup(<MatchAction l={l} api={api} query={{ role: "member" }} filters={{ ...noFilters, role: "member" }} picked={0} pendingLimit={20} reload={async () => ""} onFixed={() => {}} onJobs={() => {}} say={() => {}} />);
    assert.ok(filtered.includes(esc(m.selectMatching(l))) && filtered.includes("aria-expanded=\"false\"") && !filtered.includes("m01-match\""), l);
    const all = renderToStaticMarkup(<MatchAction l={l} api={api} query={{}} filters={noFilters} picked={0} pendingLimit={20} reload={async () => ""} onFixed={() => {}} onJobs={() => {}} say={() => {}} />);
    assert.ok(all.includes(esc(m.selectAll(l))), l);
  }
});

test("the selection bar has no filter-wide note and offers the action after the count", () => {
  const plain = renderToStaticMarkup(<SelectionBar l="en" selected={new Set()} loaded={["u1"]} limit={500} atLimit={false} names={{}} onPrepare={() => {}} onClear={() => {}} onRemove={() => {}} onAll={() => {}} />);
  assert.ok(!plain.includes("not available yet") && plain.includes(esc(b.none("en"))));
  const withMatch = renderToStaticMarkup(<SelectionBar l="en" selected={new Set(["u1"])} loaded={["u1"]} limit={500} atLimit={false} names={{}} match={<button className="m01-match-open">x</button>}
    onPrepare={() => {}} onClear={() => {}} onRemove={() => {}} onAll={() => {}} />);
  assert.ok(withMatch.indexOf("m01-selactions") < withMatch.indexOf("m01-match-open"));
  const none = renderToStaticMarkup(<SelectionBar l="ko" selected={new Set()} loaded={["u1"]} limit={500} atLimit={false} names={{}} match={<span />} onPrepare={() => {}} onClear={() => {}} onRemove={() => {}} onAll={() => {}} />);
  assert.ok(none.includes(esc(m.none("ko"))));
  for (const l of ["en", "ko", "ar"] as const) {
    const unfiltered = renderToStaticMarkup(<SelectionBar l={l} selected={new Set()} loaded={["u1"]} limit={500} atLimit={false} names={{}} match={<span />} filtered={false}
      onPrepare={() => {}} onClear={() => {}} onRemove={() => {}} onAll={() => {}} />);
    assert.ok(unfiltered.includes(esc(m.none(l, false))) && m.none(l, false) !== m.none(l, true), "with no filters the sentence names the whole list, as the button does: " + l);
  }
});

const filterJob = (o: Record<string, unknown> = {}) => jobOf({ id: "bulk-revocation-5", state: "prepared", effect: "suspend_membership", preparer: "me", selection: "filter", matched: 10,
  fixed_at: "2026-11-19T10:00:00Z", fixed_revision: "r12", filter: { role: "member", q: "zq-secret" }, counts: { targets: 7, excluded: 3 }, ...o });

test("job rows state the basis, and the search text never reaches another administrator", () => {
  for (const l of langs) {
    const masked = renderToStaticMarkup(<BasisLine l={l} job={filterJob({ filter: { role: "member", q: "" }, search_masked: true })} days={14} />);
    assert.ok(masked.includes(esc(m.searchApplied(l))) && !masked.includes("zq-secret") && masked.includes(esc(m.basis(l, "filter"))), l);
    const own = renderToStaticMarkup(<BasisLine l={l} job={filterJob()} days={14} />);
    assert.ok(own.includes("zq-secret") && own.includes("dir=\"auto\""), l);
    assert.ok(renderToStaticMarkup(<BasisLine l={l} job={jobOf({ selection: "not_recorded" })} days={14} />).includes(esc(m.basis(l, "not_recorded"))), l);
    assert.ok(renderToStaticMarkup(<BasisLine l={l} job={jobOf({})} days={14} />).includes(esc(m.basis(l, "explicit"))), l);
    assert.ok(renderToStaticMarkup(<BasisLine l={l} job={filterJob({ filter: {} })} days={14} />).includes(esc(m.everyoneInList(l))), l);
    const detail = renderToStaticMarkup(<BasisFacts l={l} job={filterJob({ filter: { role: "member", q: "" }, search_masked: true })} days={14} />);
    assert.ok(detail.includes(esc(m.searchApplied(l))) && !detail.includes("zq-secret") && !detail.includes("title=") && detail.includes("m01-chip-fixed"), l);
    assert.ok(renderToStaticMarkup(<BasisFacts l={l} job={jobOf({})} days={14} />).includes(esc(m.basisL(l))), l);
  }
});

test("the filter-list preview states the fixed facts; the explicit preview keeps four reasons", () => {
  for (const l of langs) {
    const detail = detailOf({ job: { id: "bulk-revocation-5", state: "prepared", effect: "suspend_membership", preparer: "me", selection: "filter", matched: 10, fixed_at: "2026-11-19T10:00:00Z",
      fixed_revision: "r12", filter: { role: "member" }, counts: { targets: 7, excluded: 3 } }, impact: {}, exclusions: { self: 1, no_longer_matches: 2 }, outside_scope: [] });
    const html = renderToStaticMarkup(<PreviewBody l={l} api={api} prepared={{ detail, targets: null }} onMore={() => {}} />);
    assert.ok(html.includes("m01-fixedfacts") && html.includes(esc(m.arithmetic(l, 10, 7, 3))) && html.includes(esc(m.noLongerMatch(l, 2))) && html.includes(esc(b.reason(l, "no_longer_matches"))), l);
    assert.ok(html.indexOf(esc(b.reason(l, "not_found"))) < html.indexOf(esc(b.reason(l, "no_longer_matches"))) && html.indexOf(esc(b.reason(l, "no_longer_matches"))) < html.indexOf(esc(b.reason(l, "no_membership"))), l);
    const explicit = detailOf({ job: { id: "bulk-revocation-6", state: "prepared", effect: "suspend_membership", preparer: "me", counts: { targets: 2 } }, impact: {}, exclusions: {}, outside_scope: [] });
    const plain = renderToStaticMarkup(<PreviewBody l={l} api={api} prepared={{ detail: explicit, targets: null }} onMore={() => {}} />);
    assert.ok(!plain.includes("m01-fixedfacts") && !plain.includes(esc(b.reason(l, "no_longer_matches"))), l);
  }
  const quiet = renderToStaticMarkup(<FixedFacts l="en" job={filterJob()} days={14} exclusions={{}} />);
  assert.ok(!quiet.includes("no longer match"));
});

test("settings show the new rows with hints and keep long numbers whole", () => {
  for (const l of langs) {
    const html = renderToStaticMarkup(<Settings l={l} settings={[{ name: "bulk_revocation_retained_people_max", value: 2000000, unit: "people", default: 2000000, min: 10000, max: 20000000, source: "default" },
      { name: "user_count_scan", value: 20000, unit: "people", default: 20000, min: 1000, max: 100000, source: "default" },
      { name: "user_filter_scan", value: 1000, unit: "people", default: 1000, min: 100, max: 10000, source: "default" },
      { name: "bulk_revocation_max_matching", value: 5000, unit: "people", default: 5000, min: 1, max: 100000, source: "start_flag" }]} />);
    for (const name of ["bulk_revocation_retained_people_max", "user_count_scan", "user_filter_scan", "bulk_revocation_max_matching"]) assert.ok(html.includes(esc(b.settingName(l, name))), l + name);
    for (const name of ["bulk_revocation_retained_people_max", "user_count_scan", "user_filter_scan"]) assert.ok(html.includes(esc(m.settingHint(l, name))), l + name);
    assert.ok(!/pending/i.test(m.settingHint(l, "bulk_revocation_retained_people_max")));
  }
});

test("tokens are filled in order", () => {
  assert.equal(renderToStaticMarkup(<p>{fillAll("{at} a {n} b {at}", { "{n}": "N", "{at}": "T" })}</p>), "<p>T<span>T</span> a <span>N</span> b <span>T</span></p>".replace("T<span>T</span>", "<span>T</span>"));
});

test("a fixed number below the counted lower bound says the count was a lower bound", () => {
  const below = { ...fixed, matched: 9, counted: 11, countedAtLeast: true };
  const html = renderToStaticMarkup(<FixedBar l="en" f={below} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />);
  assert.ok(html.includes("(at least 11 when counted)"), html);
  for (const l of ["ko", "ar"] as Locale[]) assert.ok(renderToStaticMarkup(<FixedBar l={l} f={below} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} />).includes("11"), l);
});

test("the fixed bar offers removal, shows the number removed, and in removal mode offers only removing and stopping", () => {
  const off = { on: false, selected: 0, busy: false, note: "", onStart: () => {}, onCancel: () => {}, onRemove: () => {} };
  const bar = (l: Locale, f: typeof fixed, removal: typeof off | undefined) =>
    renderToStaticMarkup(<FixedBar l={l} f={f} filters={noFilters} days={14} number="3" error={null} onPrepare={() => {}} onDiscard={() => {}} say={() => {}} removal={removal} />);
  for (const l of langs) {
    const idle = bar(l, fixed, off);
    assert.ok(idle.includes("m01-remove-open") && idle.includes(esc(m.removeMode(l))) && idle.includes("m01-prepare") && idle.includes("m01-discard-list"), l);
    assert.ok(!idle.includes("m01-removed") && !idle.includes("m01-remove-send") && !idle.includes(esc(m.removeHint(l))), l);
    assert.ok(idle.indexOf("m01-prepare") < idle.indexOf("m01-remove-open") && idle.indexOf("m01-remove-open") < idle.indexOf("m01-discard-list"), l);
    assert.ok(!bar(l, fixed, undefined).includes("m01-remove-open"), l);
    const some = bar(l, { ...fixed, chosen: 2 }, off);
    assert.ok(some.includes(`<p class="m01-selnote m01-ink m01-removed" tabindex="-1">${esc(m.removedSoFar(l, 2))}</p>`), l);
    const empty = bar(l, { ...fixed, chosen: 2 }, { ...off, on: true });
    assert.ok(empty.includes(esc(m.removeHint(l))) && empty.includes(esc(m.removedSoFar(l, 2))) && empty.includes(esc(m.removeNone(l))) && !empty.includes(esc(m.removeSelected(l, 0))) && empty.includes(esc(m.removeCancel(l))), l);
    assert.ok(/<button aria-describedby="m01-remove-hint" type="button" class="button m01-remove-send" data-variant="secondary" aria-disabled="true"/.test(empty), l);
    assert.ok(!empty.includes("m01-prepare") && !empty.includes("m01-discard-list") && !empty.includes("m01-remove-open"), l);
    assert.ok(bar(l, fixed, { ...off, on: true }).includes(esc(m.removedSoFar(l, 0))), l);
    const three = bar(l, fixed, { ...off, on: true, selected: 3 });
    assert.ok(three.includes(esc(m.removeSelected(l, 3))) && !/m01-remove-send"[^>]*aria-disabled/.test(three), l);
    const busy = bar(l, fixed, { ...off, on: true, selected: 3, busy: true });
    assert.ok(busy.includes(esc(m.removing(l))) && /m01-remove-send"[^>]*aria-disabled="true"/.test(busy) && /m01-remove-cancel" data-variant="secondary" aria-disabled="true"/.test(busy), l);
    const told = bar(l, { ...fixed, chosen: 3 }, { ...off, note: `${m.removedNow(l, 3)} ${m.removedIgnored(l, 2)}` });
    assert.ok(told.includes(`<p class="m01-selnote m01-removal-note">${esc(m.removedNow(l, 3))} ${esc(m.removedIgnored(l, 2))}</p>`) && !told.includes('m01-removal-note" role'), l);
  }
});

test("the preview names people removed by choice as people who keep their access, and the reasons add up", () => {
  for (const l of langs) {
    const detail = detailOf({ job: { id: "bulk-revocation-7", state: "prepared", effect: "suspend_membership", preparer: "me", selection: "filter", matched: 10, chosen: 3, fixed_at: "2026-11-19T10:00:00Z",
      fixed_revision: "r12", filter: { role: "member" }, counts: { targets: 6, excluded: 4 } }, impact: {}, exclusions: { self: 1, no_longer_matches: 1, chosen: 2 }, outside_scope: [] });
    const html = renderToStaticMarkup(<PreviewBody l={l} api={api} prepared={{ detail, targets: null }} onMore={() => {}} />);
    assert.ok(html.includes(`<dd>4<span class="m01-kept" data-kept="2">${esc(b.keptByYou(l, 2))}</span></dd>`), l);
    assert.ok(html.includes(esc(b.reason(l, "chosen"))) && html.indexOf(esc(b.reason(l, "already_revoked"))) < html.indexOf(esc(b.reason(l, "chosen"))), l);
    const none = detailOf({ job: { id: "bulk-revocation-8", state: "prepared", effect: "suspend_membership", preparer: "me", selection: "filter", matched: 10, fixed_at: "2026-11-19T10:00:00Z",
      fixed_revision: "r12", filter: { role: "member" }, counts: { targets: 9, excluded: 1 } }, impact: {}, exclusions: { self: 1, chosen: 0 }, outside_scope: [] });
    const plain = renderToStaticMarkup(<PreviewBody l={l} api={api} prepared={{ detail: none, targets: null }} onMore={() => {}} />);
    assert.ok(!plain.includes("m01-kept") && plain.includes(esc(b.reason(l, "chosen"))), l);
    const explicit = detailOf({ job: { id: "bulk-revocation-9", state: "prepared", effect: "suspend_membership", preparer: "me", counts: { targets: 2 } }, impact: {}, exclusions: {}, outside_scope: [] });
    assert.ok(!renderToStaticMarkup(<PreviewBody l={l} api={api} prepared={{ detail: explicit, targets: null }} onMore={() => {}} />).includes(esc(b.reason(l, "chosen"))), l);
    assert.notEqual(b.reason(l, "chosen"), "chosen");
  }
  const texts = (l: Locale) => [m.removeMode(l), m.removeSelected(l, 2), m.removeCancel(l), m.removeHint(l), m.removedSoFar(l, 2), m.removedNow(l, 2), m.removedAlready(l, 2), m.removedIgnored(l, 2), m.removeReason(l), m.removing(l),
    m.blockedRemove(l), m.backToList(l), m.fixedNoChecks(l), b.keptByYou(l, 2), b.reason(l, "chosen"), m.removeNone(l), b.keepRow(l, "x"), b.keepLoaded(l, 2), b.selfKept(l)];
  assert.equal(new Set(langs.flatMap(texts)).size, 57);
  assert.deepEqual([m.removedNow("en", 1), m.removedAlready("en", 1), m.removedIgnored("en", 1), b.keptByYou("en", 1)],
    ["1 person excluded; they keep their access.", "1 person was already excluded.", "1 person was not in the list and was left as is.", "including 1 you excluded, who keeps their access"]);
  assert.ok(m.removedIgnored("en", 2).includes("people were") && m.removedNow("ar", 1) !== m.removedNow("ar", 2) && m.removedNow("ar", 2) !== m.removedNow("ar", 3) && m.removedNow("ar", 3) !== m.removedNow("ar", 11));
});

test("in removal mode the checkboxes say that the person keeps access, and the caller's own cell fits the mode", async () => {
  const { CheckCell, HeaderCheck } = await import("./Selection");
  const row = { user_id: "u-1", login: "ann@example.invalid" } as never;
  for (const l of langs) {
    const keep = renderToStaticMarkup(<table><tbody><tr><CheckCell l={l} u={row} self="me" selected={new Set()} atLimit={false} onToggle={() => {}} keeping /></tr></tbody></table>);
    assert.ok(keep.includes(esc(b.keepRow(l, "ann@example.invalid"))) && !keep.includes(esc(b.selectRow(l, "ann@example.invalid"))) && keep.includes('data-keep="true"'), l);
    const pick = renderToStaticMarkup(<table><tbody><tr><CheckCell l={l} u={row} self="me" selected={new Set()} atLimit={false} onToggle={() => {}} /></tr></tbody></table>);
    assert.ok(pick.includes(esc(b.selectRow(l, "ann@example.invalid"))) && !pick.includes("data-keep"), l);
    const mine = renderToStaticMarkup(<table><tbody><tr><CheckCell l={l} u={{ user_id: "me", login: "me@example.invalid" } as never} self="me" selected={new Set()} atLimit={false} onToggle={() => {}} keeping /></tr></tbody></table>);
    assert.ok(mine.includes(esc(b.selfKept(l))) && !mine.includes(esc(b.selfReason(l))) && !mine.includes("checkbox"), l);
    const head = renderToStaticMarkup(<table><thead><tr><HeaderCheck l={l} selected={new Set()} loaded={["u-1", "u-2"]} onAll={() => {}} cell keeping /></tr></thead></table>);
    assert.ok(head.includes(esc(b.keepLoaded(l, 2))) && !head.includes(esc(b.selectLoaded(l, 2))), l);
  }
});
