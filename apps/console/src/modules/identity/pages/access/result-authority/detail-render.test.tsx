import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import Detail from "./Detail";
import { resultArea } from "./areas";
import type { Inspection } from "./inspection";

const row = { proposal: "prop-1", digest: "d".repeat(64), kind: "human_grant", capability: "view", recipient: "user-2", state: "pending", proposer: "user-1", proposed_at: "2026-11-29T09:00:00Z", expires_at: "2026-11-30T09:00:00Z", decision_actor: "" } as unknown as Inspection["row"];
const detail = (at: string): Inspection => ({ namespace: "result", row, ceiling: "", notBefore: "2026-11-29T09:00:00Z", notAfter: "2026-12-29T09:00:00Z", rationale: "Needed for review", revision: "r1", at }) as Inspection;
const render = (l: "en" | "ko" | "ar", at: string) => renderToStaticMarkup(createElement(Detail, { area: resultArea, detail: detail(at), actor: "user-3", locale: l, busy: false, onSend: () => undefined, onEditing: () => undefined, onDraft: () => undefined }));

test("the authority decision detail states when its data was read, or that the time is not available", () => {
  for (const [l, label, missing] of [["en", "Observed (UTC)", "Not available"], ["ko", "조회 시각 (UTC)", "확인할 수 없음"], ["ar", "وقت القراءة (UTC)", "غير متاح"]] as const) {
    const shown = render(l, "2026-11-29T10:05:00Z");
    assert.ok(shown.includes(`<dt>${label}</dt><dd><bdi dir="ltr">2026-11-29T10:05:00Z</bdi></dd>`), l);
    const absent = render(l, "");
    assert.ok(absent.includes(`<dt>${label}</dt><dd>${missing}</dd>`), l);
  }
});
