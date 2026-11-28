import { test } from "node:test";
import assert from "node:assert/strict";
import { previewView } from "./preview-scope-model";

test("passing is claimed only when every item of a known total was checked with no failure", () => {
  assert.deepEqual(previewView({ shown: 50, total: 100000, check: { state: "finished", checked: 100000, failed: 0 } }).line, { kind: "passed", total: 100000 });
  assert.deepEqual(previewView({ shown: 50, total: 100000, check: { state: "finished", checked: 50, failed: 0 } }).line, { kind: "incomplete", checked: 50, total: 100000 });
  assert.deepEqual(previewView({ shown: 50, total: null, check: { state: "finished", checked: 50, failed: 0 } }).line, { kind: "off" });
  assert.deepEqual(previewView({ shown: 50, total: 100, check: { state: "finished", checked: 100, failed: 3 } }).line, { kind: "failed", failed: 3, checked: 100 });
});

test("counts that do not fit give no result", () => {
  assert.equal(previewView({ shown: 60, total: 50, check: { state: "not-run" } }).line.kind, "off");
  assert.equal(previewView({ shown: 5, total: 50, check: { state: "running", checked: 51 } }).line.kind, "off");
  assert.equal(previewView({ shown: 5, total: 50, check: { state: "finished", checked: 10, failed: 11 } }).line.kind, "off");
  assert.equal(previewView({ shown: 2.5, total: 50, check: { state: "not-run" } }).valid, false);
  assert.equal(previewView({ shown: 5, total: 50, check: { state: "running", checked: 7 } }).line.kind, "running");
});
