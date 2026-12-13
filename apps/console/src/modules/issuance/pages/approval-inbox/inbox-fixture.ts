import type { ApprovalRecord } from "./contract";

export function charge(id: string, over: Partial<ApprovalRecord> = {}, amount = "10.00", currency = "USD"): ApprovalRecord {
  return {
    id,
    kind: "billing_result",
    status: "pending",
    target: { id: "t-" + id, label: "Charge " + id, entity: null, customer: "contract-" + id, period: "2027-01" },
    author: { id: "author", label: "Author A" },
    requester: { id: "requester", label: "Requester B" },
    approver: null,
    updated_at: "2027-02-01T09:30:12Z",
    deadline: null,
    decided_at: null,
    policy_revision: 3,
    amounts: [{ currency, basis: "rated_candidate_total", base: null, candidate: amount, difference: null, erp: null }],
    erp: { applicability: "unknown", external_revision: null, observed_at: null },
    evidence: { input_digest: null, result_digest: null, revision: "r1", dependencies: "unknown", completeness: "unknown", validation: "unknown", blockers: [{ code: "current_checks_unverified", text: "" }] },
    authority: { separation: "unknown", limit: "unknown", valid_until: null },
    customer_name: "Customer " + id,
    previous_approved: null,
    origin: "live",
    ...over,
  } as ApprovalRecord;
}
