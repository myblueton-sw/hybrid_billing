import type { Inspection, Row, Run, RunRead, Summary } from "./api";

const digest = (c: string) => c.repeat(64);

export function summaryRow(over: Partial<Summary> = {}): Summary {
  return {
    draft: "draft-north-01", digest: digest("a"), customer_id: "sample-le-north", customer_name: "North Holdings (sample)", period: "2026-11", currency: "USD", scale: 2,
    total: "16.00", submitter: "sample-member", submission_state: "submitted", review_state: "approved", review_actor: "journey-reviewer", module_observation: "matching_approved",
    submitted_at: "2026-11-16T09:30:00Z", contract: "sample-contract-01", candidate: "candidate-north-01", ...over,
  };
}

export const documents = (): Summary[] => [
  summaryRow(),
  summaryRow({ draft: "draft-south-01", digest: digest("b"), customer_id: "sample-le-south", customer_name: "South Trading (sample)", total: "1234.565", scale: 3, currency: "EUR", review_state: "prepared", module_observation: "matching_unapproved", contract: "sample-contract-02", candidate: "candidate-south-01" }),
  summaryRow({ draft: "draft-east-01", digest: digest("c"), customer_id: "sample-le-east", customer_name: undefined, total: "50.00", review_state: "none", review_actor: undefined, module_observation: "missing", contract: undefined, candidate: undefined }),
  summaryRow({ draft: "draft-north-00", digest: digest("d"), period: "2026-10", total: "7.50" }),
];

export function inspection(over: Partial<Inspection> = {}): Inspection {
  return {
    revision: "r-1", at: "2026-11-16T10:00:00Z", draft: "draft-north-01", digest: digest("a"), origin: "configured", final_request: "issuance-final", final_digest: digest("e"),
    scale: 2, total: "16.00", currency: "USD", customer_id: "sample-le-north", customer_name: "North Holdings (sample)", period: "2026-11", language: "en", submitter: "sample-member",
    final_requester: "sample-admin", submission_state: "submitted", module_observation: "matching_approved", receipt: "historical_approval", submitted_at: "2026-11-16T09:30:00Z",
    configuration: "journey-configuration", configuration_digest: digest("f"),
    review: { id: "draft-north-01-review", digest: digest("1"), actor: "journey-reviewer", state: "approved", reviewed_at: "2026-11-16T09:45:00Z" },
    references: [], coverage: { contract: "sample-contract-01", binding: "binding-1", term: "term-1", revision: 1, net_days: 30, calendar_mode: "calendar", zone: "UTC", issue_date: "2026-11-16", due_date: "2026-12-16" },
    recoveries: [], snapshot: digest("2"), next: "", count: 2,
    lines: [{ index: 0, text: "Cloud usage, November 2026", amount: "15.00", tax: false }, { index: 1, text: "Synthetic tax", amount: "1.00", tax: true }],
    ...over,
  } as Inspection;
}

export function runRow(contract: string, issue: string, approve = "done", status: Row["status"] = "approved"): Row {
  return {
    contract, name: contract, customer: "", profile: "", status, held: null, blockers: [], candidates: [], charge: [], margin: [],
    items: [{ stage: "approve", state: approve, waiverPending: false }, { stage: "issue", state: issue, waiverPending: false }],
  };
}

export function run(status: Run["status"] = "approved"): Run {
  return {
    period: "2026-11", cycle: "bill-run-2026-11", status, customers: 2, counts: { not_calculated: 0, held: 0, calculated: 0, in_review: 0, approved: 2, waived: 0, invoiced: 0 },
    charge: [], margin: [], waived: [], approvalsPending: 0, blockers: [], closeReady: false, closeRefusal: "not_ready", close: null, dues: [],
  };
}

export function loadedRun(rows: Row[], status: Run["status"] = "approved"): RunRead {
  return { kind: "loaded", run: run(status), rows, partial: false };
}

export function correctionRow(over: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: "cor-1", kind: "credit", state: "requested", original: "draft-north-01", contract: "sample-contract-01", customer: "sample-le-north", period: "2026-11", currency: "USD",
    reason: "price_error", evidence: "case-1", difference: "-5", target: "11", lines: [{ line: 0, amount: "5" }], credit_note: null, replacement: null, requester: "sample-admin",
    requested_at: "2026-12-02T09:00:00Z", approver: "", approved_at: "", withdrawn_at: "", digest: digest("9"), ...over,
  };
}

export function listBody(over: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    corrections: [correctionRow()], chains: [{ root: "draft-north-01", head: "draft-north-01", currency: "USD", documents: [{ draft: "draft-north-01", total: "16", credited: "0", effective: "16", replaced_by: "" }], open: "cor-1" }],
    totals: [{ currency: "USD", invoiced: "16", reissued: "0", credited: "0", net: "16" }], suggested: [], unlinked: [], partial: false, next: "", ...over,
  };
}
