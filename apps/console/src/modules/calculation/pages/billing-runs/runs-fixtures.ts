import type { Reader } from "./runs-api";

const digest = (n: number) => n.toString(16).padStart(64, "0");
const items = (approve = "open", issue = "open") => [
  { stage: "approve", state: approve, waiver_pending: false },
  { stage: "issue", state: issue, waiver_pending: false },
  { stage: "deliver", state: "open", waiver_pending: false },
  { stage: "settle", state: "open", waiver_pending: false },
];
const margin = (charge: string, cost: string, m: string, percent: string) => [{ currency: "USD", cost_basis: "billed", charge, cost, margin: m, margin_percent: percent }];

export const rows = () => [
  {
    contract: "demo-contract-retail", contract_name: "Demo Retail Co. managed cloud (synthetic)", customer: "demo-retail", billing_profile: "demo-retail-profile", status: "in_review", held: null,
    blockers: [], closing_items: items(),
    candidates: [{ id: "demo-2027-01-retail-gcp-candidate", digest: digest(1), rating_total: "8904.2", currency: "USD", cost_basis: "billed", cost: "8244.628084", approval_state: "pending", approval: "demo-2027-01-retail-gcp-charge", rejected_request: false }],
    charge: [{ currency: "USD", amount: "8904.2" }], margin: margin("8904.2", "8244.628084", "659.571916", "7.41"),
  },
  {
    contract: "sample-contract-01", contract_name: "North managed cloud (sample)", customer: "sample-le-north", billing_profile: "sample-profile-north", status: "approved", held: null,
    blockers: ["closing_approval_not_recorded"], closing_items: items(),
    candidates: [{ id: "focus-2027-01-candidate", digest: digest(2), rating_total: "0.22", currency: "USD", cost_basis: "billed", cost: "0.200000000000000001", approval_state: "approved", approval: "focus-2027-01-charge", rejected_request: false }],
    charge: [{ currency: "USD", amount: "0.22" }], margin: margin("0.22", "0.200000000000000001", "0.019999999999999999", "9.09"),
  },
  {
    contract: "sample-contract-03", contract_name: "South web hosting (sample)", customer: "sample-le-south", billing_profile: "sample-profile-south", status: "held", held: { stage: "issue", reason: "dispute" },
    blockers: [], closing_items: items("open", "held"), candidates: [], charge: [], margin: [],
  },
];

export const run = (over: Record<string, unknown> = {}) => ({
  period: "2027-01", cycle: "bill-run-2027-01", status: "open", customers: 3,
  counts: { approved: 1, calculated: 0, held: 1, in_review: 1, invoiced: 0, not_calculated: 0, waived: 0 },
  charge: [{ currency: "USD", amount: "8904.42" }], margin: margin("8904.42", "8244.828084", "659.591916", "7.41"), waived: [], approvals_pending: 1, blockers: [],
  close_ready: false, close_refusal: "customer_held", close: null,
  stage_dues: [{ stage: "approve", original_due: "2027-02-03T18:00:00Z", current_due: "2027-02-03T18:00:00Z" }, { stage: "issue", original_due: "2027-02-04T18:00:00Z", current_due: "2027-02-04T18:00:00Z" }],
  ...over,
});

export const closedRun = () => run({
  status: "closed", counts: { approved: 2, calculated: 0, held: 0, in_review: 0, invoiced: 1, not_calculated: 0, waived: 0 }, close_ready: false, close_refusal: "run_closed",
  close: { state: "closed", proposer: "sample-admin", proposed_at: "2027-02-02T09:00:00Z", approver: "sample-admin-2", approved_at: "2027-02-02T10:00:00Z", digest: digest(9), customers: 3 },
  period: "2026-12", cycle: "bill-run-2026-12",
});

export const envelope = (body: Record<string, unknown>) => ({ schema: 1, read_only: true, amount_basis: "rated_candidate_total", cost_rule: "candidate_input_cost", ...body });

export function fakeReader(answers: Record<string, unknown>, seen: string[] = []): Reader {
  return {
    read: async (path) => {
      seen.push(path);
      const body = answers[path];
      if (body instanceof Error) throw body;
      if (!body) throw new Error("unexpected path " + path);
      return body as Record<string, unknown>;
    },
  };
}
