import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import type { FixedList } from "../../service/target-lists";
import { pick } from "../state-view/copy";
import { counts, notices, words } from "./copy";
import { counted } from "../plural";
import { fixRequest, fixedList, initialSelection, scopeChanged, selectionView, tick } from "./selection-model";
import { SelectionBar, type SelectionBarProps } from "./SelectionBar";

const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/'/g, "&#x27;").replace(/"/g, "&quot;");
const fill = (text: string, values: Record<string, string>) => text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");
const list = (over: Partial<FixedList> = {}): FixedList => ({ id: "tl-1", digest: "a".repeat(64), matched: 120, excluded: 3, basis: "1.2", basis_changed: false, count_changed: false, seen: 120,
  fixed_at: "T1", expires_at: "T2", filter: [{ key: "role", value: "member" }], ...over });
const noop = () => {};
const render = (l: Locale, over: Partial<SelectionBarProps>) =>
  renderToStaticMarkup(createElement(SelectionBar, { l, view: selectionView(initialSelection("w|p", "f"), []), visible: 25, matching: 120, busy: "", refused: false,
    term: (t) => t.key + ": " + t.value, time: (s) => s, onTickPage: noop, onClear: noop, onFix: noop, onConfirm: noop, onReview: noop, onDiscard: noop, onDiscardAndFix: noop, ...over }));

test("page mode offers this page and all matching as separate actions in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = render(l, { view: selectionView(tick(initialSelection("w|p", "f"), "u-1", true), ["u-1"]) });
    assert.ok(html.includes(esc(fill(pick(l, words.tickPage), { n: "25" }))), l);
    assert.ok(html.includes(esc(fill(pick(l, words.onPage), { n: "1" }))), l);
    assert.ok(html.includes('data-mode="page"'), l);
    const all = render(l, {});
    assert.ok(all.includes(esc(pick(l, words.noneTicked))), l);
    assert.ok(all.includes(esc(fill(pick(l, words.fixMatching), { n: new Intl.NumberFormat(l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US").format(120) }))), l);
  }
  assert.ok(!render("en", { matching: null }).includes(fill(words.fixMatching[0], { n: "120" })), "no whole selection is offered before the count is known");
  assert.ok(!render("en", { matching: 0 }).includes("Select all matching"), "nothing to fix when nothing matches");
  assert.ok(render("en", { refused: true }).includes(esc(words.refused[0])));
});

test("fixed mode shows the count, time, filters, exclusions and expiry, and hides the page actions", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const s = fixedList(initialSelection("w|p", "f"), list(), fixRequest(initialSelection("w|p", "f"))).state;
    const html = render(l, { view: selectionView({ ...s, filter: "g" }, []) });
    assert.ok(html.includes('data-mode="fixed"'), l);
    assert.ok(html.includes(esc(counted(l, 120, counts.fixedCount, { at: "T1", n: "120" }))), l);
    assert.ok(html.includes(esc(pick(l, words.discardAndFix))), l);
    assert.ok(html.includes(esc(fill(pick(l, words.excluded), { n: "3" }))), l);
    assert.ok(html.includes("role: member") && html.includes(esc(pick(l, words.keepsOwnFilter))), l);
    assert.ok(html.includes(esc(fill(pick(l, words.expires), { at: "T2" }))), l);
    assert.ok(!html.includes(esc(fill(pick(l, words.tickPage), { n: "25" }))), l);
  }
  const plain = render("en", { view: selectionView(fixedList(initialSelection("w|p", "f"), list({ filter: [], excluded: 0 }), fixRequest(initialSelection("w|p", "f"))).state, []) });
  assert.ok(plain.includes(words.noFilters[0]) && !plain.includes("Excluded by you"));
});

test("a changed count blocks review until it is confirmed, and notices are stated", () => {
  const s = fixedList(initialSelection("w|p", "f"), list({ count_changed: true, matched: 130, seen: 120 }), fixRequest(initialSelection("w|p", "f"))).state;
  const html = render("en", { view: selectionView(s, []), matching: 130 });
  assert.ok(html.includes(fill(words.countChanged[0], { n: "130", seen: "120" })));
  assert.match(html, /<button type="button" class="live-primary" disabled="">Review list<\/button>/);
  const cleared = scopeChanged(s, "w2|p", "f").state;
  for (const l of ["en", "ko", "ar"] as Locale[]) assert.ok(render(l, { view: selectionView(cleared, []) }).includes(esc(pick(l, notices["scope-cleared"]))), l);
  const based = render("en", { view: selectionView(fixedList(initialSelection("w|p", "f"), list({ basis_changed: true }), fixRequest(initialSelection("w|p", "f"))).state, []) });
  assert.ok(based.includes(esc(words.basisChanged[0])));
});

test("counts use plural forms, the seen count is the one sent, and an expired list offers a new fix", () => {
  const one = render("en", { view: selectionView(fixedList(initialSelection("w|p", "f"), list({ matched: 1, excluded: 0 }), fixRequest(initialSelection("w|p", "f"))).state, []) });
  assert.ok(one.includes("1 item fixed at T1") && !one.includes("1 items"));
  for (const [n, form] of [[1, 1], [2, 2], [5, 3], [11, 4], [100, 5]] as const) {
    const ar = render("ar", { view: selectionView(fixedList(initialSelection("w|p", "f"), list({ matched: n, excluded: 0 }), fixRequest(initialSelection("w|p", "f"))).state, []) });
    assert.ok(ar.includes(esc(counts.fixedCount.ar[form].replace("{n}", String(n)).replace("{at}", "T1"))), String(n));
  }
  const changed = fixedList(initialSelection("w|p", "f"), list({ count_changed: true, matched: 130, seen: 118 }), fixRequest(initialSelection("w|p", "f"))).state;
  assert.ok(render("en", { view: selectionView(changed, []), matching: 999 }).includes(fill(words.countChanged[0], { n: "130", seen: "118" })));
  const expired = render("en", { view: { onPage: 0, hidden: 0, canTickPage: true, fixed: null, notice: "expired" } });
  assert.ok(expired.includes(fill(words.fixAgain[0], { n: "120" })) && expired.includes(esc(notices.expired[0])));
  const refusedFixed = render("en", { refused: true, view: selectionView(fixedList(initialSelection("w|p", "f"), list(), fixRequest(initialSelection("w|p", "f"))).state, []) });
  assert.ok(refusedFixed.includes(esc(words.refused[0])), "a refusal has a place in fixed mode too");
  const plain = render("en", { view: selectionView(fixedList(initialSelection("w|p", "f"), list(), fixRequest(initialSelection("w|p", "f"))).state, []) });
  assert.ok(!plain.includes(words.discardAndFix[0]), "discard and fix again appears only when the filters changed");
});
