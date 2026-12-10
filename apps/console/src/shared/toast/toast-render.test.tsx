import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { renderToStaticMarkup } from "react-dom/server";
import { ToastProvider, ToastRegion } from "./Toast";
import { toastCopy } from "./copy";
import { autoDismissMs, emptyToasts, toastLimit, toastReducer, toastTones, type ToastItem } from "./toast-model";

const langs = ["en", "ko", "ar"] as const;
const css = readFileSync(fileURLToPath(new URL("./toast.css", import.meta.url)), "utf8");

test("toast: one polite status region is present even when empty, with no empty named landmark", () => {
  for (const l of langs) {
    const html = renderToStaticMarkup(<ToastProvider l={l}><main>page</main></ToastProvider>);
    assert.equal(html.match(/aria-live=/g)?.length, 1);
    assert.match(html, /<main>page<\/main><div class="toast-region"><div class="toast-list" role="status" aria-live="polite" aria-relevant="additions text"><\/div><\/div>$/);
    assert.doesNotMatch(html, /<section|aria-label=/);
  }
});

test("toast: each message states its status in words, keeps a decorative icon hidden and has a named dismiss button", () => {
  for (const l of langs) {
    const items: ToastItem[] = toastTones.map((tone, i) => ({ id: i + 1, tone, message: `Message ${tone}` }));
    const html = renderToStaticMarkup(<ToastRegion l={l} items={items} onDismiss={() => undefined} />);
    for (const tone of toastTones) {
      assert.ok(html.includes(`<strong class="toast-word">${toastCopy.word(l, tone)}</strong> Message ${tone}`), `${l} ${tone}`);
      assert.match(html, new RegExp(`<div class="toast" data-tone="${tone}"><span class="icon-mask toast-icon" data-icon="status-${tone === "error" ? "error" : tone}"[^>]*aria-hidden="true"></span>`));
    }
    assert.equal(html.match(new RegExp(`aria-label="${toastCopy.dismiss(l)}"`, "g"))?.length, toastTones.length);
    assert.equal(new Set(toastTones.map((tone) => toastCopy.word(l, tone))).size, toastTones.length);
  }
  const detail = renderToStaticMarkup(<ToastRegion l="en" items={[{ id: 1, tone: "success", message: "Saved", detail: "Revision r2" }]} onDismiss={() => undefined} />);
  assert.match(detail, /<p class="toast-detail">Revision r2<\/p>/);
});

test("toast: errors and warnings never dismiss themselves; success and notes do after a pause-able delay", () => {
  assert.equal(autoDismissMs("error"), null);
  assert.equal(autoDismissMs("warning"), null);
  assert.equal(autoDismissMs("success"), 8000);
  assert.equal(autoDismissMs("info"), 8000);
});

test("toast: show appends with a fresh id, dismiss removes only that one, and the stack is bounded", () => {
  let s = toastReducer(emptyToasts, { type: "show", toast: { tone: "success", message: "a" } });
  s = toastReducer(s, { type: "show", toast: { tone: "error", message: "b" } });
  assert.deepEqual(s.items.map((t) => [t.id, t.message]), [[1, "a"], [2, "b"]]);
  const same = toastReducer(s, { type: "dismiss", id: 99 });
  assert.equal(same, s);
  s = toastReducer(s, { type: "dismiss", id: 1 });
  assert.deepEqual(s.items.map((t) => t.id), [2]);
  for (let i = 0; i < toastLimit + 3; i++) s = toastReducer(s, { type: "show", toast: { tone: "info", message: `m${i}` } });
  assert.equal(s.items.length, toastLimit);
  assert.equal(new Set(s.items.map((t) => t.id)).size, toastLimit);
  assert.equal(s.items[s.items.length - 1].message, `m${toastLimit + 2}`);
  assert.deepEqual(toastReducer(s, { type: "clear" }).items, []);
  assert.equal(toastReducer(emptyToasts, { type: "clear" }), emptyToasts);
});

test("toast: the region sits at the toast layer with logical insets, and each tone reads a token pair", () => {
  const region = css.slice(css.indexOf(".toast-region {"), css.indexOf("}", css.indexOf(".toast-region {")));
  assert.match(region, /z-index: var\(--z-toast\);/);
  assert.match(region, /inset-inline-end: var\(--space-24\);/);
  assert.doesNotMatch(css, /\b(left|right)\s*:|margin-(left|right)|padding-(left|right)/);
  for (const [tone, fg, bg] of [["success", "--flash-text", "--flash-success"], ["info", "--flash-text", "--flash-info"], ["error", "--flash-text", "--flash-error"], ["warning", "--status-warning-fg", "--status-warning-bg"]]) {
    const at = css.indexOf(`.toast[data-tone="${tone}"] {`);
    const body = css.slice(at, css.indexOf("}", at));
    assert.match(body, new RegExp(`--toast-fg: var\\(${fg}\\);`), tone);
    assert.match(body, new RegExp(`--toast-bg: var\\(${bg}\\);`), tone);
    assert.equal(/border:/.test(body), tone === "warning", tone);
  }
});
