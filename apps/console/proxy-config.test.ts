import { test } from "node:test";
import assert from "node:assert/strict";
import { proxyFor, readerPaths } from "./proxy-config";

test("gated proxy sends every path to the Go API only", () => {
  const gated = proxyFor(true);
  for (const [path, entry] of Object.entries(gated)) {
    assert.equal(entry.target, "http://127.0.0.1:8820", path);
  }
  for (const path of [...readerPaths, "/api/v1", "/api/credit-case-review", "/api/approval-review"]) {
    assert.ok(path in gated, path);
  }
  assert.equal("/api/claim-history" in gated, false);
});

test("gated proxy has no Python port", () => {
  const targets = Object.values(proxyFor(true)).map((e) => e.target).join(" ");
  for (const port of ["8793", "8806", "8810"]) assert.equal(targets.includes(port), false, port);
});

test("ungated proxy keeps the development routes", () => {
  const open = proxyFor(false);
  assert.equal(open["/api/v1"].target, "http://127.0.0.1:8820");
  assert.equal(open["/api/focus-overview"].target, "http://127.0.0.1:8806");
  assert.equal(open["/api/focus-receipts"].target, "http://127.0.0.1:8810");
});

test("the demo reader and sign-in use the same loopback API by default", () => {
  assert.equal(proxyFor()["/api/focus-overview"].target, "http://127.0.0.1:8820");
  for (const value of Object.values(proxyFor(true, "8893"))) {
    assert.equal(value.target, "http://127.0.0.1:8893");
  }
  for (const port of ["0", "65536", "1e2", "80@other", "-1", "8080/path", ""]) {
    assert.throws(() => proxyFor(true, port));
  }
});
