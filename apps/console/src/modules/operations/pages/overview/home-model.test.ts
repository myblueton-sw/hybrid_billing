import assert from "node:assert/strict";
import test from "node:test";
import { Malformed, summaryOf } from "./summary-api";
import { anchorHref, anchorOfView, lineOf, periodHref, periodOptions, positive, targetHref } from "./home-model";
import { action, noRunBody, summaryBody } from "./home-fixtures";

const q = (s = "") => new URLSearchParams(s);

test("the summary parser keeps unknown apart from zero and omitted items absent", () => {
  const s = summaryOf(summaryBody());
  assert.equal(s.period, "2027-01");
  assert.equal(s.source, "oldest_open_run");
  assert.deepEqual(s.actions.map((a) => a.kind), ["approvals_waiting", "accounts_with_data_no_charge", "customers_not_calculated", "inquiries_open", "close_deadline"]);
  const unavailable = s.actions.find((a) => a.kind === "accounts_with_data_no_charge")!;
  assert.equal(unavailable.count, null);
  assert.equal(unavailable.reason, "source_not_wired");
  assert.equal(s.actions.some((a) => a.kind === "reconciliations_to_confirm"), false);
  assert.equal(s.money.charge.find((c) => c.currency === "EUR")!.change, "");
  assert.equal(s.money.margin.find((m) => m.currency === "EUR")!.current!.absent, "different_currencies_no_recorded_conversion");
  const none = summaryOf(noRunBody());
  assert.equal(none.dues, null);
  assert.equal(none.billRun.counts, null);
  assert.equal(none.money.state, "no_bill_run");
});

test("the parser refuses a count on an unavailable item, a missing count on an ok item, and a period other than the one asked", () => {
  const bad = (body: Record<string, unknown>, asked = "") => assert.throws(() => summaryOf(body, asked), Malformed);
  bad(summaryBody({ actions: [action("inquiries_open", { state: "unavailable", count: 0, reason: "source_not_wired" })] }));
  bad(summaryBody({ actions: [action("inquiries_open", { count: undefined })] }));
  bad(summaryBody({ actions: [action("inquiries_open", { count: -1 })] }));
  bad(summaryBody({ actions: [action("inquiries_open"), action("inquiries_open")] }));
  bad(summaryBody(), "2026-12");
  bad(summaryBody({ period_source: "query" }), "2026-12");
  assert.equal(summaryOf(summaryBody({ period_source: "query" }), "2027-01").source, "query");
  assert.equal(summaryOf(summaryBody({ actions: [action("close_deadline", { count: -2, past_due: true, due_at: "2027-01-18T00:00:00Z" })] })).actions[0].count, -2);
});

test("each action target becomes a deep link that the destination screen reads", () => {
  const s = summaryOf(summaryBody());
  const href = (kind: string) => targetHref(s.actions.find((a) => a.kind === kind)?.target ?? summaryOf(summaryBody({ actions: [action(kind)] })).actions[0].target, q("lang=ko&period=2027-01"));
  assert.equal(href("approvals_waiting"), "#/approvals?lang=ko&view=pending&approval-kind=billing_result");
  assert.equal(href("customers_not_calculated"), "#/billing-runs/2027-01?lang=ko&status=not_calculated");
  assert.equal(href("accounts_with_data_no_charge"), "#/billing-runs/2027-01?lang=ko&blocker=account_data_no_charge");
  assert.equal(href("reconciliations_to_confirm"), "#/reconciliation?lang=ko&state=open");
  assert.equal(href("inquiries_open"), "#/credits-cases?lang=ko&view=cases&state=open");
  assert.equal(href("invoices_not_issued_after_close"), "#/invoices?lang=ko&period=2027-01&state=not_issued");
  assert.equal(href("close_deadline"), "#/closing?lang=ko&cycle=bill-run-2027-01");
  assert.equal(href("data_not_received"), "#/imports?lang=ko&view=completeness&period=2027-01");
  assert.equal(targetHref({ screen: "Z99", filters: {} }, q()), "");
});

test("legacy tab keys land on their anchors and anchor links keep a routable key", () => {
  assert.equal(anchorOfView("settlement"), "money");
  assert.equal(anchorOfView("tasks"), "actions");
  assert.equal(anchorOfView("payment-terms"), "due-dates");
  assert.equal(anchorOfView("changes"), "changes");
  assert.equal(anchorOfView("bill-run"), "bill-run");
  assert.equal(anchorOfView("charts"), null);
  assert.equal(anchorOfView(null), null);
  assert.equal(anchorHref("actions", q("lang=ar&period=2027-01")), "#/home?lang=ar&period=2027-01&view=tasks");
  assert.equal(anchorHref("money", q("view=changes")), "#/home?view=settlement");
});

test("choosing a month sets or clears the period and drops the anchor key", () => {
  assert.equal(periodHref(q("lang=en&view=tasks"), "2026-12"), "#/home?lang=en&period=2026-12");
  assert.equal(periodHref(q("period=2026-12"), ""), "#/home");
  assert.deepEqual(periodOptions(summaryOf(summaryBody()), ["2026-12", "bad", "2026-11"]), ["2027-01", "2026-12", "2026-11"]);
});

test("action lines state counts, nothing to do, deadlines and reasons without inventing a count", () => {
  const s = summaryOf(summaryBody({
    actions: [
      action("approvals_waiting", { count: 0 }),
      action("close_deadline", { count: 0, past_due: true, due_at: "2027-01-20T09:00:00Z" }),
      action("inquiries_open", { state: "unavailable", count: undefined, reason: "source_not_wired" }),
      action("customers_not_calculated", { state: "not_applicable", count: undefined, reason: "run_closed" }),
    ],
  }));
  assert.deepEqual(s.actions.map(lineOf), [
    { kind: "none" },
    { kind: "deadline", days: 0, at: "2027-01-20T09:00:00Z", past: true },
    { kind: "unavailable", reason: "source_not_wired" },
    { kind: "not_applicable", reason: "run_closed" },
  ]);
  assert.equal(positive("0.00"), false);
  assert.equal(positive("-1"), false);
  assert.equal(positive("0.5"), true);
});
