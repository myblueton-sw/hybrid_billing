import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { jobView } from "./job-progress-model";

const fixed = (targets: number, succeeded: number, held: number, failed: number, unprocessed: number) => ({ denominator: "fixed" as const, counts: { targets, succeeded, held, failed, unprocessed } });

test("a fixed denominator shows processed against the total only when the counts balance", () => {
  assert.deepEqual(jobView({ id: "j", state: "running", progress: fixed(10, 4, 1, 1, 4) }).done, 6);
  assert.deepEqual(jobView({ id: "j", state: "running", progress: fixed(10, 4, 1, 1, 3) }), { balanced: false, done: null, cancelShown: false });
  assert.equal(jobView({ id: "j", state: "running", progress: fixed(10, 4.5, 1, 1, 3.5) }).balanced, false);
  assert.equal(jobView({ id: "j", state: "running", progress: fixed(-2, -2, 0, 0, 0) }).balanced, false);
});

test("an open denominator never yields a processed-of-total figure", () => {
  const v = jobView({ id: "j", state: "running", progress: { denominator: "open", processed: 120, files: 3, watermark: "2026-11-29T10:00Z" } });
  assert.equal(v.done, null);
});

test("accepted cancellation counts must fit within the unprocessed items", () => {
  const job = { id: "j", state: "running" as const, progress: fixed(10, 4, 0, 0, 6) };
  assert.equal(jobView({ ...job, cancel: { kind: "accepted", cancelled: 5, stopping: 1, applied: 4 } }).cancelShown, true);
  assert.equal(jobView({ ...job, cancel: { kind: "accepted", cancelled: 6, stopping: 1, applied: 0 } }).cancelShown, false);
  assert.equal(jobView({ ...job, cancel: { kind: "accepted", cancelled: -1, stopping: 0, applied: 0 } }).cancelShown, false);
  assert.equal(jobView({ ...job, cancel: { kind: "accepted", cancelled: 0, stopping: 0, applied: 5 } }).cancelShown, false);
  assert.equal(jobView({ id: "j", state: "running", progress: fixed(10, 4, 0, 0, 5), cancel: { kind: "accepted", cancelled: 1, stopping: 0, applied: 0 } }).cancelShown, false);
  assert.equal(jobView({ id: "j", state: "running", progress: { denominator: "open", processed: 3, files: 2.5 }, cancel: { kind: "accepted", cancelled: 0, stopping: 0, applied: 0 } }).cancelShown, false);
});

test("the job progress code computes no percentage or finish time", () => {
  for (const file of ["job-progress-model.ts", "JobProgress.tsx"]) {
    const src = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.equal(/%|percent|\beta\b|\/ ?(c\.|p\.)?(counts\.)?targets|Math\./i.test(src), false, file);
  }
});
