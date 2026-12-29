import { strict as assert } from "node:assert";
import { test } from "node:test";
import { matchesInvoice } from "./invoice-search.ts";

test("invoice search matches literal identifiers and billing periods in either digit set", () => {
  const row = {Number: "INV-1024", Period: "2026-12"};
  for (const text of ["", "  ", " inv-10 ", "2026-12", "٢٠٢٦-١٢", "۱۰۲۴"]) {
    assert.ok(matchesInvoice(row, text));
  }
  for (const text of ["2026-01", "inv-9", ".*", "USD"]) {
    assert.equal(matchesInvoice(row, text), false);
  }
});
