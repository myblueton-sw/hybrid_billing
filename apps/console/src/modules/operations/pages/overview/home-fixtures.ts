const bucket = (count = 0, amount = "0") => ({ count, amount, stale_count: 0, stale_amount: "0" });

export const counts = { not_calculated: 1, held: 0, calculated: 0, in_review: 1, approved: 2, waived: 0, invoiced: 0 };

export function action(kind: string, extra: Record<string, unknown> = {}) {
  const targets: Record<string, { screen: string; filters: Record<string, string> }> = {
    approvals_waiting: { screen: "B09", filters: { view: "pending", kind: "billing_result", assignee: "me" } },
    accounts_with_data_no_charge: { screen: "B08", filters: { period: "2027-01", blocker: "account_data_no_charge" } },
    customers_not_calculated: { screen: "B08", filters: { period: "2027-01", status: "not_calculated" } },
    reconciliations_to_confirm: { screen: "S06", filters: { state: "open" } },
    inquiries_open: { screen: "B11", filters: { view: "cases", state: "open" } },
    invoices_not_issued_after_close: { screen: "I01", filters: { period: "2027-01", state: "not_issued" } },
    close_deadline: { screen: "U02", filters: { cycle: "bill-run-2027-01" } },
    data_not_received: { screen: "S03", filters: { view: "completeness", period: "2027-01" } },
  };
  return { kind, state: "ok", count: 0, target: targets[kind], act: [], ...extra };
}

export function summaryBody(over: Record<string, unknown> = {}) {
  return {
    schema: 1,
    read_only: true,
    period: "2027-01",
    period_source: "oldest_open_run",
    as_of: "2027-01-20T09:00:00Z",
    money: {
      state: "ok",
      amount_basis: "rated_candidate_total",
      cost_rule: "candidate_input_cost",
      charge: [
        { currency: "EUR", charge: "50.00", change_absent_reason: "not_in_previous_period" },
        { currency: "USD", charge: "1234.505", previous_charge: "1000", change: "234.505", change_percent: "23.45" },
      ],
      margin: [
        {
          currency: "USD", cost_basis: "billed",
          current: { currency: "USD", cost_basis: "billed", charge: "1234.505", cost: "1000.00", margin: "234.505", margin_percent: "19.00" },
          previous: { currency: "USD", cost_basis: "billed", charge: "1000", cost: "900", margin: "100", margin_percent: "10.00" },
          charge_change: "234.505", cost_change: "100.00", margin_change: "134.505",
        },
        {
          currency: "EUR", cost_basis: "billed",
          current: { currency: "EUR", cost_basis: "billed", charge: "50.00", absent_reason: "different_currencies_no_recorded_conversion" },
          previous: null, change_absent_reason: "not_in_previous_period",
        },
      ],
      waived: [],
      customers: 4,
      customers_not_calculated: 1,
      customers_held: 0,
      customers_waived: 0,
      previous_period: "2026-12",
      previous_state: "ok",
    },
    bill_run: {
      period: "2027-01", cycle: "bill-run-2027-01", status: "in_review", customers: 4, counts, ready: 2, approvals_pending: 1,
      close_ready: false, close_refusal: "not_ready", blockers: [],
      previous: { period: "2026-12", status: "closed", customers: 4, counts: { ...counts, not_calculated: 0, in_review: 0, approved: 0, invoiced: 4 } },
    },
    actions: [
      action("approvals_waiting", { count: 2, act: [{ right: "approve", kind: "charge_approval" }] }),
      action("accounts_with_data_no_charge", { state: "unavailable", count: undefined, reason: "source_not_wired", act: [{ right: "use_pricing_policy", kind: "pricing_policy" }] }),
      action("customers_not_calculated", { count: 1, act: [{ right: "use_pricing_policy", kind: "pricing_policy" }] }),
      action("inquiries_open", { state: "unavailable", count: undefined, reason: "source_not_wired" }),
      action("close_deadline", { count: 5, due_at: "2027-01-25T00:00:00Z", act: [{ right: "operate_closing", kind: "installation" }, { right: "approve_closing", kind: "installation" }] }),
    ],
    due_dates: {
      state: "ok", evaluated_at: "2027-01-20T09:00:00Z",
      currencies: [{
        currency: "USD", not_due: bucket(2, "300"), due_today: bucket(), overdue: bucket(1, "120.5"), unknown: bucket(1, "80"), replaced: bucket(),
        overdue_buckets: { "1_30": bucket(1, "120.5"), "31_60": bucket(), "61_90": bucket(), "91_plus": bucket() }, count: 4, total: "500.5",
      }],
    },
    ...over,
  };
}

export const noRunBody = () => summaryBody({
  period_source: "server_clock",
  money: {
    state: "no_bill_run", amount_basis: "rated_candidate_total", cost_rule: "candidate_input_cost", charge: [], margin: [], waived: [],
    customers: 0, customers_not_calculated: 0, customers_held: 0, customers_waived: 0, previous_period: "2026-12", previous_state: "no_bill_run",
  },
  bill_run: {
    period: "2027-01", status: "no_bill_run", customers: 0, counts: null, ready: 0, approvals_pending: 0, close_ready: false, blockers: [],
    previous: { period: "2026-12", status: "no_bill_run", customers: 0, counts: null },
  },
  actions: [
    action("customers_not_calculated", { state: "not_applicable", count: undefined, reason: "no_bill_run" }),
    action("close_deadline", { state: "not_applicable", count: undefined, reason: "no_bill_run" }),
  ],
  due_dates: undefined,
});

export const historyBody = {
  schema: 1, read_only: true, now: "2027-01-20T09:00:00Z", retention_hours: 8, next: "", scan_stopped: false, scan_budget: 1000, actors: [], groups: [],
  entries: [
    { id: "AAAAAAAAAAAAAAAAAAAAAA", at: "2027-01-20T08:59:00Z", actor: "sample-admin", actor_name: "Sample Admin", path: "console", command: "financial_charge.approve",
      group: "charge", target: "sample-contract-01", target_name: "North managed cloud (sample)", outcome: "completed", replay: false },
  ],
};
