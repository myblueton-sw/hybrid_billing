import { test } from "node:test";
import assert from "node:assert/strict";
import type { FixedList } from "../../service/target-lists";
import { changedList, clearTicks, confirmCount, filterChanged, fixAsksFirst, fixedList, fixRequest, initialSelection, listLost, scopeChanged, selectionView, tick, tickPage } from "./selection-model";

const list = (over: Partial<FixedList> = {}): FixedList => ({ id: "tl-1", digest: "a".repeat(64), matched: 120, excluded: 0, basis: "1.2", basis_changed: false, count_changed: false, seen: 120,
  fixed_at: "2026-11-29T09:00:00Z", expires_at: "2026-11-29T09:30:00Z", filter: [{ key: "role", value: "member" }], ...over });

test("page ticks count what is on the page apart from ticks the current filters hide", () => {
  let s = tickPage(initialSelection("w1|2026-11", "role=member"), ["u-1", "u-2", "u-3"], true);
  s = filterChanged(tick(s, "u-9", true), "role=viewer");
  const v = selectionView(s, ["u-2", "u-3", "u-4"]);
  assert.equal(v.onPage, 2);
  assert.equal(v.hidden, 2);
  assert.ok(v.canTickPage && v.fixed === null);
  assert.equal(selectionView(tickPage(s, ["u-2", "u-3"], false), ["u-2", "u-3"]).onPage, 0);
  assert.equal(clearTicks(s).ticked.size, 0);
});

test("fixing a whole selection asks first when pages were ticked, and replaces the ticks", () => {
  const s = tick(initialSelection("w1|p", "f"), "u-1", true);
  assert.ok(fixAsksFirst(s));
  assert.equal(fixAsksFirst(initialSelection("w1|p", "f")), false);
  const fixed = fixedList(s, list(), fixRequest(s)).state;
  const v = selectionView(fixed, ["u-1"]);
  assert.equal(fixed.ticked.size, 0);
  assert.ok(v.fixed && v.fixed.usable && !v.fixed.keepsOwnFilter && !v.fixed.awaitsConfirm);
  assert.equal(v.canTickPage, false);
  assert.equal(tick(fixed, "u-2", true), fixed, "rows cannot be ticked while a list is fixed");
});

test("a filter change keeps the fixed list and says it keeps its own filters", () => {
  const s = filterChanged(fixedList(initialSelection("w1|p", "role=member"), list(), fixRequest(initialSelection("w1|p", "role=member"))).state, "role=viewer");
  const v = selectionView(s, []);
  assert.ok(v.fixed && v.fixed.keepsOwnFilter && v.fixed.list.id === "tl-1");
  assert.ok(selectionView(filterChanged(s, "role=member"), []).fixed?.keepsOwnFilter === false);
});

test("a workspace or period change clears ticks and hands back the fixed list to discard, never carrying it over", () => {
  const fixed = fixedList(initialSelection("w1|2026-11", "f"), list(), fixRequest(initialSelection("w1|2026-11", "f"))).state;
  const { state, discard } = scopeChanged(fixed, "w2|2026-11", "f");
  assert.equal(discard?.id, "tl-1");
  assert.equal(state.fixed, null);
  assert.equal(state.notice, "scope-cleared");
  const ticks = scopeChanged(tick(initialSelection("w1|p", "f"), "u-1", true), "w1|q", "f");
  assert.equal(ticks.state.ticked.size, 0);
  assert.equal(ticks.discard, null);
  assert.equal(ticks.state.notice, "scope-cleared");
  assert.equal(scopeChanged(initialSelection("w1|p", "f"), "w1|q", "f").state.notice, "");
  const same = scopeChanged(fixed, "w1|2026-11", "g");
  assert.equal(same.discard, null);
  assert.equal(same.state.fixed?.id, "tl-1");
  assert.equal(same.state.filter, "g");
});

test("a changed count must be confirmed before the list can be used", () => {
  const s = fixedList(initialSelection("w|p", "f"), list({ count_changed: true, matched: 130 }), fixRequest(initialSelection("w|p", "f"))).state;
  assert.ok(selectionView(s, []).fixed?.awaitsConfirm);
  assert.equal(selectionView(s, []).fixed?.usable, false);
  const confirmed = confirmCount(s);
  assert.ok(selectionView(confirmed, []).fixed?.usable);
  assert.equal(confirmed.notice, "count-confirmed");
  assert.equal(confirmCount(confirmed), confirmed);
});

test("exclusions update only the same list, and a lost list says why", () => {
  const s = fixedList(initialSelection("w|p", "f"), list(), fixRequest(initialSelection("w|p", "f"))).state;
  assert.equal(changedList(s, list({ excluded: 2, digest: "b".repeat(64) })).fixed?.excluded, 2);
  assert.equal(changedList(s, list({ id: "tl-2", excluded: 2 })), s);
  for (const reason of ["expired", "discarded"] as const) {
    const lost = listLost(s, reason);
    assert.equal(lost.fixed, null);
    assert.equal(lost.notice, reason);
  }
});

test("a fix answered after the scope changed is handed back to discard, and the fixed filter is the one sent", () => {
  const before = initialSelection("w1|p", "role=member");
  const sent = fixRequest(before);
  const moved = scopeChanged(before, "w2|p", "role=member").state;
  const late = fixedList(moved, list(), sent);
  assert.equal(late.state.fixed, null);
  assert.equal(late.discard?.id, "tl-1");
  const refiltered = filterChanged(before, "role=viewer");
  const kept = fixedList(refiltered, list(), sent);
  assert.equal(kept.discard, null);
  assert.ok(selectionView(kept.state, []).fixed?.keepsOwnFilter, "the list keeps the filter it was fixed with, not the one on screen when it came back");
  const twice = fixedList(kept.state, list({ id: "tl-2" }), fixRequest(kept.state));
  assert.equal(twice.state.fixed?.id, "tl-1");
  assert.equal(twice.discard?.id, "tl-2");
});
