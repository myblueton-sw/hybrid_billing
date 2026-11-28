import { test } from "node:test";
import assert from "node:assert/strict";
import { anchorOffset, armRestore, clearPlaces, identityChanged, placeCount, placeKey, savePlace, takePlace, type PlaceContext } from "./list-place";

const ctx = (over: Partial<PlaceContext> = {}): PlaceContext => ({ workspace: "w1", user: "u1", audience: "admin", mode: "service", scenario: "normal", persona: "all", screen: "M01", scope: "s", list: "q=ann", ...over });
const place = { anchor: "row-7", offset: 40, pages: 2 };

test("a place is taken once, under exactly the context it was saved in", () => {
  clearPlaces();
  assert.ok(savePlace(ctx(), place));
  for (const k of ["workspace", "user", "audience", "mode", "scenario", "persona", "screen", "scope", "list"] as const) assert.equal(takePlace(ctx({ [k]: "other" })), undefined, k);
  assert.deepEqual(takePlace(ctx()), place);
  assert.equal(takePlace(ctx()), undefined);
});

test("the store keeps at most 20 places, dropping the oldest, and clears completely", () => {
  clearPlaces();
  for (let i = 0; i < 25; i++) savePlace(ctx({ screen: "S" + i }), place);
  assert.equal(placeCount(), 20);
  assert.equal(takePlace(ctx({ screen: "S0" })), undefined);
  assert.ok(takePlace(ctx({ screen: "S24" })));
  clearPlaces();
  assert.equal(placeCount(), 0);
});

test("invalid places or contexts are refused, and nothing reaches browser storage", () => {
  clearPlaces();
  for (const p of [{ ...place, anchor: "" }, { ...place, anchor: "x".repeat(201) }, { ...place, offset: Number.NaN }, { ...place, pages: 0 }, { ...place, pages: 1.5 }]) assert.equal(savePlace(ctx(), p), false);
  for (const c of [ctx({ workspace: "" }), ctx({ user: "" }), ctx({ screen: "" })]) assert.equal(savePlace(c, place), false);
  assert.equal(placeCount(), 0);
  assert.notEqual(placeKey(ctx({ list: "a|b" })), placeKey(ctx({ list: "a", scope: "|b" })));
});

const box = (top: number) => ({ getBoundingClientRect: () => ({ top }) });

test("a restore scrolls the anchor back to its saved offset, or names why it could not", () => {
  const target = new EventTarget();
  const container = { ...box(100), scrollTop: 0 };
  assert.equal(anchorOffset(container, box(160)), 60);
  assert.equal(armRestore(target).run(place, container, () => box(400), true), "restored");
  assert.equal(container.scrollTop, 260);
  assert.equal(armRestore(target).run(place, container, () => null, true), "gone");
  assert.equal(armRestore(target).run(place, container, () => null, false), "beyond");
});

test("user input before the list is ready cancels the restore, and a late restore expires", () => {
  const target = new EventTarget();
  const container = { ...box(0), scrollTop: 5 };
  for (const e of ["wheel", "keydown", "pointerdown", "touchstart"]) {
    const armed = armRestore(target);
    target.dispatchEvent(new Event(e));
    assert.equal(armed.run(place, container, () => box(300), true), "cancelled", e);
  }
  let t = 0;
  const late = armRestore(target, 1500, () => t);
  t = 1501;
  assert.equal(late.run(place, container, () => box(300), true), "expired");
  assert.equal(container.scrollTop, 5);
});

test("sign-out, expiry, revocation, a new sign-in and a workspace switch all count as an identity change", () => {
  const s = { user: "u1", workspace: "w1", csrf: "c1" };
  assert.equal(identityChanged(s, { ...s }), false);
  for (const next of [null, undefined, { ...s, user: "u2" }, { ...s, workspace: "w2" }, { ...s, csrf: "c2" }]) assert.equal(identityChanged(s, next), true, JSON.stringify(next));
  assert.equal(identityChanged(undefined, s), true);
});

test("a restored place is applied again after the browser's own scroll restoration, unless the user interrupts", () => {
  const target = new EventTarget();
  const steps: (() => void)[] = [];
  const later = [(f: () => void) => { steps.push(f); }, (f: () => void) => { steps.push(f); }];
  let rowTop = 400;
  const container = { getBoundingClientRect: () => ({ top: 100 }), scrollTop: 0 };
  const row = { getBoundingClientRect: () => ({ top: rowTop - container.scrollTop }) };
  assert.equal(armRestore(target, 1500, () => 0, later).run(place, container, () => row, true), "restored");
  assert.equal(container.scrollTop, 260);
  container.scrollTop = 0;
  steps.shift()!();
  assert.equal(container.scrollTop, 260);
  const kept: (() => void)[] = [];
  const late = [(f: () => void) => { kept.push(f); }];
  container.scrollTop = 0;
  armRestore(target, 1500, () => 0, late).run(place, container, () => row, true);
  container.scrollTop = 0;
  target.dispatchEvent(new Event("wheel"));
  kept.shift()!();
  assert.equal(container.scrollTop, 0);
  rowTop = 400;
});
