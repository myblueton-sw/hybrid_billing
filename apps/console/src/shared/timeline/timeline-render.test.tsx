import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { Timeline, receivedLate, type TimelineEvent } from "./Timeline";
import { actors, words } from "./copy";

const ev = (over: Partial<TimelineEvent>): TimelineEvent => ({ id: "e1", title: "Rate approved", occurredAt: "2026-11-29T09:00:00Z", receivedAt: "2026-11-29T09:00:00Z", actorType: "person", actor: "ops-1", revision: "r12", reason: "Quarterly update", ...over });

test("each event states actual and received time, actor type, revision and reason, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = renderToStaticMarkup(createElement(Timeline, { l, events: [ev({}), ev({ id: "e2", actorType: "ai", receivedAt: "2026-11-29T10:30:00Z" }), ev({ id: "e3", actorType: "automation" })] }));
    for (const k of ["occurred", "received", "actor", "revision", "reason"] as const) assert.ok(html.includes(pick(l, words[k])), `${l} ${k}`);
    for (const a of ["person", "ai", "automation"] as const) assert.ok(html.includes(pick(l, actors[a])), `${l} ${a}`);
    assert.equal(html.split(pick(l, words.late)).length - 1, 1, l);
    assert.ok(html.includes("r12") && html.includes("Quarterly update"), l);
    assert.ok(html.indexOf('data-actor="person"') < html.indexOf('data-actor="ai"'), l);
  }
});

test("missing facts say they were not recorded and an unknown actor type is named as such", () => {
  const html = renderToStaticMarkup(createElement(Timeline, { l: "en", events: [ev({ receivedAt: "", revision: "", reason: "", actorType: "robot" as never })] }));
  assert.equal(html.split(pick("en", words.missing)).length - 1, 3);
  assert.ok(html.includes(pick("en", actors.unknown)));
  assert.ok(renderToStaticMarkup(createElement(Timeline, { l: "ko", events: [] })).includes(pick("ko", words.empty)));
});

test("received-late compares real instants only", () => {
  assert.equal(receivedLate(ev({ receivedAt: "2026-11-29T09:00:01Z" })), true);
  assert.equal(receivedLate(ev({})), false);
  assert.equal(receivedLate(ev({ receivedAt: "bad" })), false);
});
