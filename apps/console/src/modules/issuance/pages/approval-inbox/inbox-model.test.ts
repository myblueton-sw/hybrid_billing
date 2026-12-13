import test from "node:test";
import assert from "node:assert/strict";
import type { ApprovalRecord } from "./contract";
import { charge } from "./inbox-fixture";
import { query, validQuery } from "./api";
import { addExact, bulkSplit, changeOf, customerOf, fourEyesOf, legacyView, ownRows, totalsByCurrency, visibleTabOf, waitingSince } from "./inbox-model";

test("legacy view keys map onto the three visible tabs", () => {
  assert.deepEqual(["pending", "drafts", "recognition", "decisions", "history", "results", "delegation", "x"].map(visibleTabOf),
    ["pending", "pending", "pending", "decisions", "history", "history", "history", "pending"]);
  assert.equal(legacyView("pending"), "");
  assert.equal(legacyView("recognition"), "recognition");
});

test("customer shows the name, else the marked ID, else nothing", () => {
  assert.deepEqual(customerOf(charge("a")), { kind: "name", name: "Customer a", id: "contract-a" });
  assert.deepEqual(customerOf(charge("a", { customer_name: null })), { kind: "id", id: "contract-a" });
  const none = charge("a", { customer_name: null });
  none.target = { ...none.target, customer: null };
  assert.deepEqual(customerOf(none), { kind: "none" });
});

test("change states: no previous month, other currency without change, and change", () => {
  assert.deepEqual(changeOf(charge("a")), { kind: "no_previous" });
  assert.deepEqual(changeOf(charge("a", { previous_approved: { currency: "EUR", amount: "9.00", change: null } })), { kind: "other_currency", amount: "9.00", currency: "EUR" });
  assert.deepEqual(changeOf(charge("a", { previous_approved: { currency: "EUR", amount: "9.00", change: "1.00" } })), { kind: "other_currency", amount: "9.00", currency: "EUR" });
  assert.deepEqual(changeOf(charge("a", { previous_approved: { currency: "USD", amount: "9.00", change: "1.00" } })), { kind: "change", change: "1.00", amount: "9.00", currency: "USD" });
  assert.deepEqual(changeOf(charge("a", { kind: "policy" })), { kind: "not_applicable" });
});

test("four-eyes refuses the author and the requester before anything else", () => {
  assert.deepEqual(fourEyesOf(charge("a"), "viewer", true), { can: true });
  assert.deepEqual(fourEyesOf(charge("a"), "author", true), { can: false, reason: "author" });
  assert.deepEqual(fourEyesOf(charge("a"), "requester", true), { can: false, reason: "requester" });
  assert.deepEqual(fourEyesOf(charge("a", { status: "approved" }), "viewer", true), { can: false, reason: "not_pending" });
  assert.deepEqual(fourEyesOf(charge("a"), "viewer", false), { can: false, reason: "no_capability" });
  assert.deepEqual(fourEyesOf(charge("a", { evidence: { ...charge("a").evidence, blockers: [] } }), "viewer", true), { can: false, reason: "not_supported" });
});

test("bulk split excludes rows the viewer authored or requested and states why", () => {
  const rows = [charge("a"), charge("b", { author: { id: "me", label: "Me" } }), charge("c", { requester: { id: "me", label: "Me" } }), charge("d")];
  const split = bulkSplit(rows, new Set(["a", "b", "c"]), "me", true);
  assert.deepEqual(split.ready.map((r) => r.id), ["a"]);
  assert.deepEqual(split.excluded.map((e) => [e.record.id, e.reason]), [["b", "author"], ["c", "requester"]]);
  assert.deepEqual(ownRows(rows, "me").map((r) => r.id), ["b", "c"]);
  const noAmount = charge("e");
  noAmount.amounts = [{ ...noAmount.amounts[0], candidate: null }];
  assert.deepEqual(bulkSplit([noAmount, charge("f", { amounts: [] })], new Set(["e", "f"]), "me", true).excluded.map((e) => e.reason), ["no_amount", "no_amount"]);
});

test("totals are exact per currency and never cross currencies", () => {
  const rows = [charge("a", {}, "0.10"), charge("b", {}, "0.20"), charge("c", {}, "1000", "KRW"), charge("d", {}, "-0.05"), charge("e", {}, "99999999999999999.99"), charge("f", {}, "2.5", "KRW")];
  assert.deepEqual(totalsByCurrency(rows), [
    { currency: "KRW", amount: "1002.5", count: 2 },
    { currency: "USD", amount: "100000000000000000.24", count: 4 },
  ]);
  assert.equal(addExact("-1.5", "1.25"), "-0.25");
  assert.equal(addExact("0.1", "-0.1"), "0.0");
  assert.throws(() => addExact("1e3", "1"));
});

test("waiting since shows minutes in UTC", () => {
  assert.equal(waitingSince("2027-02-01T09:30:12Z"), "2027-02-01 09:30 UTC");
  assert.equal(waitingSince("2027-02-01T09:30:12.5Z"), "2027-02-01 09:30 UTC");
});

test("the live-only filter sends origin=live and the read accepts it", () => {
  const q = query(new URLSearchParams("approval-origin=live"), "pending");
  assert.equal(q.get("origin"), "live");
  assert.ok(validQuery(q));
  assert.equal(query(new URLSearchParams("approval-origin=sample"), "pending").has("origin"), false);
  const bad = new URLSearchParams(q);
  bad.set("origin", "other");
  assert.equal(validQuery(bad), false);
});
