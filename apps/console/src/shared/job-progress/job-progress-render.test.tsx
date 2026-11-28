import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick, misc } from "../state-view/copy";
import { JobProgress } from "./JobProgress";
import { words } from "./copy";
import type { JobInput } from "./job-progress-model";

const esc = (s: string) => s.replace(/'/g, "&#x27;");
const render = (l: Locale, job: JobInput) => renderToStaticMarkup(createElement(JobProgress, { l, job }));

test("a fixed job shows processed of total and each count, with no percentage, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = render(l, { id: "job-7", state: "running", stage: "apply", progress: { denominator: "fixed", counts: { targets: 1200, succeeded: 400, held: 10, failed: 5, unprocessed: 785 } } });
    assert.ok(html.includes(">1,200<") || html.includes("1,200"), l);
    assert.ok(html.includes("415"), l);
    assert.equal(/%/.test(html), false, l);
  }
});

test("unbalanced counts are not shown as progress", () => {
  const html = render("en", { id: "j", state: "running", progress: { denominator: "fixed", counts: { targets: 10, succeeded: 9, held: 0, failed: 0, unprocessed: 0 } } });
  assert.ok(html.includes(pick("en", misc.unbalanced)));
  assert.equal(html.includes("of 10 processed"), false);
});

test("an open job says the total is unknown and shows only received counts", () => {
  const html = render("ko", { id: "j", state: "running", progress: { denominator: "open", processed: 5000, files: 2, watermark: "2026-11-29T10:00Z" } });
  assert.ok(html.includes(pick("ko", words.openTotal)));
  assert.ok(html.includes("5,000") && html.includes("2026-11-29T10:00Z"));
});

test("accepted cancellation is not presented as every item cancelled, and applied items are named", () => {
  const html = render("en", { id: "j", state: "running", progress: { denominator: "fixed", counts: { targets: 10, succeeded: 4, held: 0, failed: 0, unprocessed: 6 } }, cancel: { kind: "accepted", cancelled: 5, stopping: 1, applied: 4 } });
  assert.ok(html.includes(esc(pick("en", words.cancelAccepted))));
  assert.ok(html.includes(esc(pick("en", words.applied))));
  const off = render("en", { id: "j", state: "running", progress: { denominator: "fixed", counts: { targets: 10, succeeded: 4, held: 0, failed: 0, unprocessed: 6 } }, cancel: { kind: "accepted", cancelled: 9, stopping: 0, applied: 0 } });
  assert.ok(off.includes(pick("en", words.cancelCountsOff)));
});

test("unbalanced counts withhold the cancellation counts, and invalid received counts say so", () => {
  const html = render("en", { id: "j", state: "running", progress: { denominator: "fixed", counts: { targets: 10, succeeded: 4, held: 0, failed: 0, unprocessed: 5 } }, cancel: { kind: "accepted", cancelled: 1, stopping: 0, applied: 0 } });
  assert.ok(html.includes(pick("en", misc.unbalanced)) && html.includes(pick("en", words.cancelCountsOff)));
  assert.equal(html.includes(esc(pick("en", words.applied))), false);
  const open = render("ar", { id: "j", state: "running", progress: { denominator: "open", processed: -1, files: 2 } });
  assert.ok(open.includes(pick("ar", words.openOff)));
});
