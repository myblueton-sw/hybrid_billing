import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { PermittedOptions, permittedChoice } from "./PermittedOptions";

test("an address value is selectable only when the service listed it", () => {
  assert.equal(permittedChoice("", ["aws"]), "none");
  assert.equal(permittedChoice("all", ["aws"], ["all"]), "none");
  assert.equal(permittedChoice("aws", ["aws", "gcp"]), "listed");
  assert.equal(permittedChoice("azure", ["aws"]), "unavailable");
  assert.equal(permittedChoice("aws", undefined), "unavailable");
});

test("only listed values are offered; a held value is disabled and named, never shown as itself", () => {
  const html = (current: string, listed: string[] | undefined, l: "en" | "ko" | "ar" = "en") =>
    renderToStaticMarkup(createElement("select", null, createElement(PermittedOptions, { l, current, listed, skip: ["all"] })));
  const listed = html("aws", ["aws", "gcp"]);
  assert.match(listed, /<option value="aws">aws<\/option><option value="gcp">gcp<\/option>/);
  assert.equal(/disabled/.test(listed), false);
  const hidden = html("secret-provider", ["aws"]);
  assert.match(hidden, /<option value="secret-provider" disabled="">Not available<\/option>/);
  assert.equal(/>secret-provider</.test(hidden), false);
  assert.match(html("aws", undefined, "ko"), /<option value="aws" disabled="">선택할 수 없음<\/option>/);
  assert.match(html("x", [], "ar"), /disabled="">غير متاح</);
  assert.equal(/<option value="all"/.test(html("all", ["all", "aws"])), false);
});
