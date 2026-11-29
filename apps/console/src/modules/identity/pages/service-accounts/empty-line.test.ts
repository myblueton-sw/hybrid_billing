import { test } from "node:test";
import assert from "node:assert/strict";
import { emptyLine, filtersApplied } from "./query-model";

const text = { incomplete: "incomplete", noMatch: "no match", empty: "empty on page" };

test("an empty page states the list's own sentence without filters, no match with them and incomplete while more remains", () => {
  assert.equal(emptyLine({ next: "" }, false, "No service accounts are recorded yet.", text), "No service accounts are recorded yet.");
  assert.equal(emptyLine({ next: "" }, true, "No service accounts are recorded yet.", text), "no match");
  assert.equal(emptyLine({ next: "cursor" }, false, "No service accounts are recorded yet.", text), "incomplete");
  assert.equal(emptyLine({ next: "" }, false, undefined, text), "empty on page");
});

test("filters count as applied only when a field holds a value other than all", () => {
  assert.equal(filtersApplied("accounts", { q: "", state: "all", expiry: "all" } as never), false);
  assert.equal(filtersApplied("accounts", { q: "svc", state: "all" } as never), true);
  assert.equal(filtersApplied("credentials", { q: "", state: "revoked", collection: "all" } as never), true);
});
