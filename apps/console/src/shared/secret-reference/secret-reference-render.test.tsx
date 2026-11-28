import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { SecretReference, type SecretRef } from "./SecretReference";
import { words } from "./copy";

const leaky = { reference: "cred-7/v3", owner: "ops-team", expiresAt: "2026-12-31T00:00:00Z", expired: false, secret: "s3cr3t-VALUE", value: "s3cr3t-VALUE", token: "tok-XYZ" } as unknown as SecretRef;

test("only the reference, owner and expiry render, never a secret passed alongside, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = renderToStaticMarkup(createElement(SecretReference, { l, value: leaky, onRotate: () => undefined, onReplace: () => undefined }));
    assert.ok(html.includes("cred-7/v3") && html.includes("ops-team") && html.includes("2026"), l);
    assert.equal(html.includes("s3cr3t-VALUE") || html.includes("tok-XYZ"), false, l);
    assert.ok(html.includes(pick(l, words.never)) && html.includes(pick(l, words.rotate)) && html.includes(pick(l, words.replace)), l);
  }
});

test("no expiry, an expired reference and missing actions are stated, not hidden", () => {
  const none = renderToStaticMarkup(createElement(SecretReference, { l: "en", value: { reference: "r", owner: "", expiresAt: null, expired: false } }));
  assert.ok(none.includes(pick("en", words.noExpiry)) && none.includes(pick("en", words.missing)));
  assert.equal(none.includes("<button"), false);
  const gone = renderToStaticMarkup(createElement(SecretReference, { l: "ko", value: { reference: "r", owner: "o", expiresAt: "2026-01-01T00:00:00Z", expired: true } }));
  assert.ok(gone.includes(pick("ko", words.expired)) && gone.includes('data-expired="true"'));
});

test("the part has no reveal path", async () => {
  const { readFileSync } = await import("node:fs");
  const src = readFileSync(new URL("./SecretReference.tsx", import.meta.url), "utf8");
  assert.equal(/reveal|\.secret\b|show\s*secret|clipboard|value\.value/i.test(src), false);
});
