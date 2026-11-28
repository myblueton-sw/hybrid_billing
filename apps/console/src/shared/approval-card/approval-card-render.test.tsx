import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { ApprovalCard, amountsWithheld, type ApprovalRequest } from "./ApprovalCard";
import { localReasons, reasons, words } from "./copy";

const line = (currency: string, display: string, own = currency) => ({ currency, amount: { meaning: "sales-final" as const, currency: own, value: { kind: "decimal" as const, display, rounded: false }, exactPermitted: false as const } });
const req = (over: Partial<ApprovalRequest> = {}): ApprovalRequest => ({
  target: { label: "November charges for Acme", reference: "run-77" }, revision: "rev-9", action: "Approve final amount", period: { from: "2026-11-01", until: "2026-11-30" },
  amounts: [line("USD", "1,200.00"), line("KRW", "1,500,000")], inputDigest: "sha256:in", resultDigest: "sha256:out", author: "ops-1",
  differences: ["Rate r12 replaces r11"], warnings: [], evidence: [{ id: "e1", reference: "ev-1", label: "Rate sheet", kind: "confirmed", view: "allowed" }],
  decisions: { approve: { allowed: true }, reject: { allowed: true }, handoff: { allowed: true } }, ...over,
});
const render = (l: Locale, r: ApprovalRequest) => renderToStaticMarkup(createElement(ApprovalCard, { l, request: r, onDecide: () => undefined, onViewEvidence: () => undefined }));

test("the card shows every field and three separate decisions with the recheck note, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = render(l, req());
    for (const k of ["target", "action", "period", "author", "inputDigest", "resultDigest", "amounts", "differences", "warnings", "evidence", "recheck"] as const) assert.ok(html.includes(pick(l, words[k])), `${l} ${k}`);
    for (const d of ["approve", "reject", "handoff"]) assert.match(html, new RegExp(`<button[^>]*data-decision="${d}"`), `${l} ${d}`);
    assert.ok(html.includes("sha256:in") && html.includes("sha256:out") && html.includes("1,200.00") && html.includes("1,500,000"), l);
    assert.ok(html.includes(pick(l, words.none)) && html.includes("rev-9"), l);
  }
});

test("a refused decision is not a button and states the service's reason", () => {
  const html = render("en", req({ decisions: { approve: { allowed: false, reason: "self-approval" }, reject: { allowed: true }, handoff: { allowed: false, reason: "authority" } } }));
  assert.equal(/<button[^>]*data-decision="approve"/.test(html), false);
  assert.ok(html.includes(pick("en", reasons["self-approval"])) && html.includes(pick("en", reasons.authority)));
  assert.match(html, /<button[^>]*data-decision="reject"/);
  for (const reason of ["whatever", "constructor", "toString"]) {
    const odd = render("ko", req({ decisions: { approve: { allowed: false, reason: reason as never }, reject: { allowed: true }, handoff: { allowed: true } } }));
    assert.ok(odd.includes(pick("ko", reasons.unknown)), reason);
  }
  const none = render("en", req({ decisions: {} as never }));
  assert.equal(/<button[^>]*data-decision=/.test(none), false);
});

test("amounts with a repeated or mismatched currency are withheld and approval is refused", () => {
  for (const amounts of [[line("USD", "1.00"), line("USD", "2.00")], [line("USD", "1.00", "EUR")]]) {
    const r = req({ amounts });
    assert.equal(amountsWithheld(r), true);
    const html = render("en", r);
    assert.ok(html.includes(pick("en", words.amountsWithheld)));
    assert.equal(/<button[^>]*data-decision="approve"/.test(html) || html.includes("2.00"), false);
    assert.ok(html.includes(pick("en", localReasons["amounts-unshown"])));
    assert.match(html, /<button[^>]*data-decision="reject"/);
  }
  assert.equal(amountsWithheld(req()), false);
});

test("approval is refused locally without a result digest, a revision or stated amounts, while reject and hand off stay", () => {
  for (const [over, key] of [[{ resultDigest: " " }, "result-unstated"], [{ revision: "" }, "revision-unstated"], [{ amounts: [] }, "amounts-unstated"]] as const) {
    const html = render("en", req(over as Partial<ApprovalRequest>));
    assert.equal(/<button[^>]*data-decision="approve"/.test(html), false, key);
    assert.ok(html.includes(pick("en", localReasons[key])), key);
    assert.match(html, /<button[^>]*data-decision="reject"/);
  }
  assert.ok(render("en", req({ amounts: [] })).includes(pick("en", words.amountsNotReceived)));
  const stated = render("en", req({ amounts: [], amountsNone: true }));
  assert.ok(stated.includes(pick("en", words.amountsNone)) && /<button[^>]*data-decision="approve"/.test(stated));
});

test("each card is labelled by its own title", () => {
  const html = render("en", req());
  const id = /<article[^>]*aria-labelledby="([^"]+)"/.exec(html)?.[1];
  assert.ok(id && html.includes(`id="${id}"`));
});
