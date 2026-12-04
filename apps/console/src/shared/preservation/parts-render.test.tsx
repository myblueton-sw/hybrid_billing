import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../service/admin";
import { misc } from "../state-view/copy";
import { ConfirmButtons, ReadState } from "./parts";
import { placedDenial } from "./page-denial";
import { pc } from "./copy";

const noop = () => undefined;

test("a denied read shows the denied state with the list as target, the request in a technical reference and a check-access action instead of retry", () => {
  const error = new AdminError("denied", [], 0, "", "permission_denied", "req-41");
  const html = renderToStaticMarkup(createElement(ReadState<string[]>, { l: "en", title: "Received files", read: { state: "error", error }, onRetry: noop, children: () => "rows" }));
  assert.match(html, /data-kind="denied"/);
  assert.match(html, /<h4 /);
  assert.ok(html.includes("Received files"));
  assert.ok(html.includes(misc.technical[0]));
  assert.ok(html.includes("permission_denied · req-41"));
  assert.equal(html.includes("rows"), false);
  assert.equal((html.match(/<button/g) ?? []).length, 1);
  assert.ok(html.includes(misc.recheckAccess[0]));
  assert.equal(html.includes(pc.retry("en")), false);
});

test("a page places one denial at the top only when every read on it is denied", () => {
  const denied = { error: new AdminError("denied") }, open = { error: null }, loading = { error: null };
  assert.equal(placedDenial([]), null);
  assert.equal(placedDenial([denied, open]), null);
  assert.equal(placedDenial([loading, denied]), null);
  assert.equal(placedDenial([denied, { error: new AdminError("denied") }]), denied);
});

test("the intake, evidence, retention and normalization pages frame their reads for a page-level denial", () => {
  for (const [path, screen] of [
    ["../../modules/sources/pages/imports-service/Screen.tsx", "S03"],
    ["../../modules/sources/pages/evidence/Preservation.tsx", "S05"],
    ["../../modules/administration/pages/retention/LivePreservation.tsx", "P04"],
    ["../../modules/sources/pages/normalized-runs/Screen.tsx", "S04"],
  ] as const) {
    const source = readFileSync(new URL(path, import.meta.url), "utf8");
    assert.match(source, new RegExp(`<PageDenialFrame l=\\{l\\} target=\\{screenLocal\\(l, screenTitles\\.${screen}\\)\\}( wholePage)?>`), screen);
  }
});

test("a failed read that is not a denial keeps its retry and does not show the denied state", () => {
  const html = renderToStaticMarkup(createElement(ReadState<string[]>, { l: "en", title: "Received files", read: { state: "error", error: new AdminError("unavailable") }, onRetry: noop, children: () => "rows" }));
  assert.equal(/data-kind="denied"/.test(html), false);
  assert.match(html, /<button/);
});

test("a destructive confirmation is outlined, comes after Back and Cancel and never uses the primary fill", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(createElement(ConfirmButtons, { l, destructive: true, closed: false, busy: false, action: "Purge", onSend: noop, onBack: noop, onClose: noop }));
    assert.match(html, /class="live-buttons pv-destructive-buttons"/);
    assert.match(html, /<button type="button" class="live-secondary pv-send" data-destructive="true">Purge<\/button><\/div>$/);
    assert.equal(html.includes("live-primary"), false);
    assert.ok(html.indexOf(pc.back(l)) < html.indexOf("Purge"));
    assert.ok(html.indexOf(pc.cancel(l)) < html.indexOf("Purge"));
  }
  const plain = renderToStaticMarkup(createElement(ConfirmButtons, { l: "en", destructive: false, closed: false, busy: false, action: "Place hold", onSend: noop, onBack: noop, onClose: noop }));
  assert.match(plain, /^<div class="live-buttons"><button type="button" class="live-primary pv-send">Place hold<\/button>/);
  assert.equal(plain.includes("data-destructive"), false);
  const closed = renderToStaticMarkup(createElement(ConfirmButtons, { l: "en", destructive: true, closed: true, busy: false, action: "Purge", onSend: noop, onBack: noop, onClose: noop }));
  assert.equal(closed.includes("Purge"), false);
});

test("the data collection screens pass their read error to the denied state", () => {
  for (const [path, screen] of [
    ["../../modules/onboarding/pages/connections/Screen.tsx", "S01"],
    ["../../modules/onboarding/pages/onboarding/Screen.tsx", "S02"],
    ["../../modules/sources/pages/source-data/Screen.tsx", "S04"],
    ["../../modules/sources/pages/evidence/Screen.tsx", "S05"],
    ["../../modules/sources/pages/reconciliation/Screen.tsx", "S06"],
  ] as const) {
    const source = readFileSync(new URL(path, import.meta.url), "utf8");
    assert.match(source, new RegExp(`isDenied\\(error\\) && <Denied l=\\{\\w+\\} target=\\{screenLocal\\(\\w+, screenTitles\\.${screen}\\)\\} error=\\{error\\}`), screen);
  }
});
