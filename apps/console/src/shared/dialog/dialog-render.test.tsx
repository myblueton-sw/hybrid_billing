import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { renderToStaticMarkup } from "react-dom/server";
import { Dialog, heldReason } from "./Dialog";
import { closeDialog, closedOutcome, escapeOutcome, focusLost, hide, returnFocus, showModal, tabbable, trapStep } from "./dialog-focus";
import { dialogCopy } from "./copy";
import { Button } from "../controls/Button";

const langs = ["en", "ko", "ar"] as const;
const css = readFileSync(fileURLToPath(new URL("./dialog.css", import.meta.url)), "utf8");

function rule(selector: string): string {
  const at = css.indexOf(`${selector} {`);
  assert.ok(at >= 0, selector);
  return css.slice(at, css.indexOf("}", at));
}

test("dialog: it is modal and labelled by its own title, with header, body and a footer action row", () => {
  for (const l of langs) {
    const html = renderToStaticMarkup(
      <Dialog l={l} titleId="t1" title="Review upload" onClose={() => undefined} footer={<Button variant="primary">Confirm</Button>} describedBy="d1">
        <p id="d1">Body</p>
      </Dialog>,
    );
    assert.match(html, /^<dialog class="modal-dialog" data-size="medium" aria-modal="true" aria-labelledby="t1" aria-describedby="d1">/);
    assert.match(html, /<header class="modal-dialog-header"><h2 id="t1" class="modal-dialog-title">Review upload<\/h2><\/header>/);
    assert.match(html, /<div class="modal-dialog-body"><p id="d1">Body<\/p><\/div>/);
    assert.match(html, /<p id="t1-held" class="modal-dialog-held" role="status"><\/p><div class="modal-dialog-footer"><button type="button" class="button" data-variant="primary">Confirm<\/button><\/div><\/dialog>$/);
  }
});

test("dialog: a submitting dialog wraps title, body and actions in one form, and sizes, classes, language and direction pass through", () => {
  const html = renderToStaticMarkup(
    <Dialog l="ar" titleId="t2" title="T" onClose={() => undefined} onSubmit={() => undefined} size="side" className="x-detail" lang="ar" dir="rtl" footer={<button type="submit">Go</button>}>
      body
    </Dialog>,
  );
  assert.match(html, /^<dialog class="modal-dialog x-detail" data-size="side" aria-modal="true" aria-labelledby="t2" lang="ar" dir="rtl"><form class="modal-dialog-form" noValidate="">/);
  assert.match(html, /<\/p><div class="modal-dialog-footer"><button type="submit">Go<\/button><\/div><\/form><\/dialog>$/);
});

test("dialog: the title is a focus target only when the caller moves focus to it", () => {
  const plain = renderToStaticMarkup(<Dialog l="en" titleId="t3" title="T" onClose={() => undefined}>b</Dialog>);
  assert.match(plain, /<h2 id="t3" class="modal-dialog-title">T<\/h2>/);
  const titled = renderToStaticMarkup(<Dialog l="en" titleId="t4" title="T" titleRef={{ current: null }} onClose={() => undefined}>b</Dialog>);
  assert.match(titled, /<h2 id="t4" class="modal-dialog-title" tabindex="-1">T<\/h2>/);
});

test("dialog: opening shows it as a modal once and closing hides it once", () => {
  let shown = 0;
  let closed = 0;
  const node = { open: false, showModal: () => { shown++; node.open = true; }, close: () => { closed++; node.open = false; } };
  showModal(node);
  showModal(node);
  assert.equal(shown, 1);
  assert.equal(node.open, true);
  hide(node);
  hide(node);
  assert.equal(closed, 1);
  const legacy = { open: false, close: () => undefined };
  showModal(legacy);
  assert.equal(legacy.open, false);
});

test("dialog: focus returns to the opener only when focus was lost with the dialog, and never to a removed opener", () => {
  const body = { name: "body" };
  const inside = { name: "inside" };
  const elsewhere = { name: "elsewhere" };
  const within = (n: { name: string }) => n === inside;
  assert.equal(focusLost(null, body, within), true);
  assert.equal(focusLost(body, body, within), true);
  assert.equal(focusLost(inside, body, within), true);
  assert.equal(focusLost(elsewhere, body, within), false);
  let focused = 0;
  const opener = { isConnected: true, focus: () => { focused++; } };
  assert.equal(returnFocus(opener, true), true);
  assert.equal(focused, 1);
  assert.equal(returnFocus(opener, false), false);
  assert.equal(returnFocus({ isConnected: false, focus: () => { focused++; } }, true), false);
  assert.equal(returnFocus(null, true), false);
  assert.equal(focused, 1);
});

test("dialog: Tab and Shift+Tab wrap inside the dialog at both ends and leave the middle to the browser", () => {
  const items = ["close", "field", "confirm"];
  const order = ["title", ...items, "note"];
  const precedes = (a: string, b: string) => order.indexOf(a) < order.indexOf(b);
  assert.equal(trapStep(items, "confirm", false, precedes), "close");
  assert.equal(trapStep(items, "close", true, precedes), "confirm");
  assert.equal(trapStep(items, "field", false, precedes), null);
  assert.equal(trapStep(items, "field", true, precedes), null);
  assert.equal(trapStep(items, "title", true, precedes), "confirm");
  assert.equal(trapStep(items, "title", false, precedes), null);
  assert.equal(trapStep(items, "note", false, precedes), "close");
  assert.equal(trapStep(items, null, false, precedes), "close");
  assert.equal(trapStep(items, null, true, precedes), "confirm");
  assert.equal(trapStep([], "title", false, precedes), null);
  assert.equal(trapStep(["only"], "only", false, () => false), "only");
  assert.match(tabbable, /button:not\(\[disabled\]\)/);
  assert.match(tabbable, /\[tabindex\]:not\(\[tabindex='-1'\]\)/);
});

test("dialog: Escape closes unless a busy state holds it, and the hold states its reason in words", () => {
  assert.equal(escapeOutcome(false), "close");
  assert.equal(escapeOutcome(true), "hold");
  for (const l of langs) {
    assert.equal(heldReason(l, undefined), "");
    assert.equal(heldReason(l, false), "");
    assert.equal(heldReason(l, true), dialogCopy.held(l));
    assert.ok(dialogCopy.held(l).length > 20);
  }
  assert.equal(heldReason("en", "Sending the revocation"), "Sending the revocation");
  assert.notEqual(dialogCopy.held("ko"), dialogCopy.held("en"));
  assert.notEqual(dialogCopy.held("ar"), dialogCopy.held("en"));
});

test("dialog: the frame uses the overlay surface, a container border, the backdrop token, logical sides and locks page scroll", () => {
  const frame = rule("dialog.modal-dialog");
  assert.match(frame, /border: var\(--border-width\) solid var\(--border-container\);/);
  assert.match(frame, /background: var\(--surface-overlay\);/);
  assert.match(frame, /border-radius: var\(--radius-lg\);/);
  assert.match(rule("dialog.modal-dialog::backdrop"), /background: var\(--surface-backdrop\);/);
  assert.match(rule(":root:has(dialog.modal-dialog[open])"), /overflow: hidden;/);
  assert.match(rule('dialog.modal-dialog[data-size="side"]'), /margin-inline: auto 0;/);
  assert.doesNotMatch(css, /\b(left|right)\s*:|margin-(left|right)|padding-(left|right)|z-index/);
});

test("dialog: a close the dialog did not ask for reopens it while held and otherwise reports the close", () => {
  const node = (open: boolean, closing?: string) => ({ open, close: () => undefined, dataset: closing ? { closing } : ({} as Record<string, string | undefined>) });
  assert.equal(closedOutcome(node(false), false), "close");
  assert.equal(closedOutcome(node(false), true), "reopen");
  assert.equal(closedOutcome(node(true), false), "ignore");
  const intended = node(false, "intended");
  assert.equal(closedOutcome(intended, true), "ignore");
  assert.equal(intended.dataset.closing, undefined);
  assert.equal(closedOutcome(intended, true), "reopen");
  const live = { open: true, close: () => { live.open = false; }, dataset: {} as Record<string, string | undefined> };
  closeDialog(live);
  assert.equal(live.open, false);
  assert.equal(closedOutcome(live, true), "ignore");
  closeDialog(null);
  closeDialog(undefined);
});
