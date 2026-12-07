import { test } from "node:test";
import assert from "node:assert/strict";
import { copyEntry, setupCopy } from "./copy";
import { shippedRules } from "./rules";

function copyKeys(): string[] {
  const r = shippedRules();
  const keys = new Set<string>();
  for (const cloud of Object.values(r.clouds))
    for (const q of cloud.questions) {
      keys.add(q.copy);
      for (const o of q.options) {
        keys.add(o.copy);
        if (o.disabled) {
          keys.add(o.disabled.reason);
          keys.add(o.disabled.alternative);
        }
      }
    }
  for (const o of Object.values(r.outcomes)) {
    if ("not_supported" in o) {
      keys.add(o.not_supported.reason);
      keys.add(o.not_supported.alternative);
    }
    if ("recipe" in o) keys.add(o.recipe.id);
  }
  for (const steps of Object.values(r.guides))
    for (const s of steps) keys.add(s.alternative);
  return [...keys].sort();
}

test("every copy key in the rule and guide files has English, Korean and Arabic copy", () => {
  const keys = copyKeys();
  assert.ok(keys.length > 30);
  for (const key of keys) {
    const entry = copyEntry(key);
    assert.ok(entry, `no copy for ${key}`);
    assert.equal(entry.length, 3, key);
    for (const text of entry) assert.ok(text.trim().length > 0, `empty copy for ${key}`);
    assert.match(entry[1], /[가-힣]/, `${key} has no Korean text`);
    assert.match(entry[2], /[؀-ۿ]/, `${key} has no Arabic text`);
  }
});

test("copy is looked up by locale and falls back to the key", () => {
  assert.equal(setupCopy("aws.scope.account", "en"), "This account only");
  assert.equal(setupCopy("aws.scope.account", "ko"), "이 계정만");
  assert.equal(setupCopy("aws.scope.account", "ar"), "هذا الحساب فقط");
  assert.equal(setupCopy("aws.unknown", "en"), "aws.unknown");
});
