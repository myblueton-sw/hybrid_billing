export const policyDefault = { calendar_approval: "on" };
export const policyChanged = { calendar_approval: "off", changed_by: "sample-admin", changed_at: "2027-01-03T09:00:00Z" };

export function cycle(over: Record<string, unknown> = {}) {
  return { id: "bill-run-2027-01", period: "2027-01", calendar: "demo-calendar", calendar_revision: 1, opener: "sample-admin", opened_at: "2026-12-12T10:00:00Z", sequence: 2, targets: 2, close: null, ...over };
}

export const closedCycle = cycle({
  id: "bill-run-2026-12", period: "2026-12", close: { state: "closed", proposer: "sample-admin", proposed_at: "2027-01-05T09:00:00Z", approver: "sample-admin2", approved_at: "2027-01-05T10:00:00Z", digest: "a".repeat(64), customers: 2 },
});

export function progress(over: Record<string, unknown> = {}) {
  return { sequence: 2, denominator: 2, targets: 2, done: 0, waived: 0, held: 0, open: 2, open_past_due: 0, held_past_due: 0, done_late: 0,
    original_due: "2027-02-03T18:00:00Z", current_due: "2027-02-03T18:00:00Z", ...over };
}

const noEvent = { kind: "", actor: "", at: "0001-01-01T00:00:00Z" };
const added = { kind: "added", actor: "sample-admin", at: "2026-12-12T10:00:00Z", reason: "monthly" };

export function detailBody(over: Record<string, unknown> = {}, policy: Record<string, unknown> = policyDefault, next = "") {
  return {
    schema: 1, read_only: true, policy, ...(next ? { next } : {}),
    cycle: {
      ...cycle(),
      stages: [
        { stage: "issue", days: 5, business: true, basis: "internal", progress: progress({ original_due: "2027-02-05T18:00:00Z", current_due: "2027-02-05T18:00:00Z" }) },
        { stage: "approve", days: 3, business: true, basis: "internal", progress: progress({ done: 1, open: 1, open_past_due: 1, original_due: "2027-02-03T18:00:00Z", current_due: "2027-02-04T18:00:00Z" }) },
      ],
      items: [
        { contract: "sample-contract-01", stage: "approve", state: "done", waiver: null, events: 2, last_event: { kind: "completed", actor: "sample-admin", at: "2027-02-02T09:00:00Z", evidence_kind: "internal_approval", evidence_reference: "focus-2027-01-charge" } },
        { contract: "sample-contract-01", stage: "issue", state: "open", waiver: null, events: 1, last_event: added },
        { contract: "demo-contract-retail", stage: "approve", state: "open", waiver: { reason: "dispute", evidence: "case-1" }, events: 2, last_event: { kind: "waiver_requested", actor: "sample-admin", at: "2027-02-02T10:00:00Z", reason: "dispute" } },
        { contract: "demo-contract-retail", stage: "issue", state: "open", waiver: null, events: 0, last_event: noEvent },
      ],
      ...over,
    },
  };
}

export function listBody(cycles: unknown[], policy: Record<string, unknown> = policyDefault, next = "") {
  return { schema: 1, read_only: true, policy, cycles, ...(next ? { next } : {}) };
}
