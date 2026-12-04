export type ContractRow = {
  id: string;
  name: string;
  profile: string;
  profile_name: string;
  buyer: string;
  payer: string;
  issuer: string;
  path: string;
  currency: string;
  timezone: string;
  cycle: string;
  state: string;
  lifecycle_revision: number | null;
  settlement: string;
  sequence: number | null;
  start: string;
  end: string;
  open_gaps: number | null;
  voided: boolean | null;
};

export type ContractImpact = { money: string; proration: string; publication: string; erp: string; final_amount_decision: string };

export type ContractCount = { value: number; certainty: "exact" | "lower_bound" };
export type ContractsPage = {
  revision: string; on: string; today: string; impact: ContractImpact; contracts: ContractRow[]; next: string; count: ContractCount | null; buyers: string[] | null;
  scan_stopped: boolean; scan_budget: number;
};
export type ContractsQuery = { on?: string; state?: string; settlement?: string; path?: string; buyer?: string; after?: string; limit?: number };

export type ContractComponent = { id: string; kind: string; provider_payment_responsible: string; seller_billable: boolean | null };
export type ContractTerms = { revision: number | null; customer: string; seller: string; path: string; components: ContractComponent[] };
export type ContractEvent = { id: string; kind: string; from: string; revision: number | null; withdraw_blocked: string; cancel_required: boolean };
export type ContractSegment = { from: string; until: string; days: number | null; state: string; revision: number | null };
export type ContractEvidence = {
  sequence: number | null;
  write: string;
  kind: string;
  reference: string;
  covered_until: string;
  resolves: string[];
  reason: string;
  owner: string;
  owner_login: string;
  follow_up: string;
  resolved: boolean;
  reference_standing: string;
  coverage: string;
  owner_standing: string;
  follow_up_standing: string;
};
export type ContractRecord = {
  sequence: number | null;
  at: string;
  write: string;
  kind: string;
  added: string[];
  withdrawn: string[];
  cancel: string;
  as_of: string;
  reopen: string;
  state: string;
  actor: string;
  actor_login: string;
  reason: string;
};
export type ContractAction = { allowed: boolean; blocked: string; earliest: string; hint?: string; grace_until?: string };
export type ContractActionKey =
  | "contract.suspend"
  | "contract.resume"
  | "contract.renew"
  | "contract.end"
  | "contract.withdraw"
  | "contract.evidence.secured"
  | "contract.evidence.missing"
  | "contract.settle"
  | "contract.reopen"
  | "contract.void";
export const actionKeys: ContractActionKey[] = [
  "contract.suspend",
  "contract.resume",
  "contract.renew",
  "contract.end",
  "contract.withdraw",
  "contract.evidence.secured",
  "contract.evidence.missing",
  "contract.settle",
  "contract.reopen",
  "contract.void",
];

export type ContractPolicy = { from: string; day_basis: string; suspended: string; remainder: string; grace_days: number | null; billing_cycle: string };
export type EligibilityRow = {
  id: string;
  kind: string;
  provider_payment_responsible: string;
  seller_billable: boolean | null;
  proposed: boolean;
  eligibility: string;
  previous_eligibility: string;
  change: string;
};
export type TermsChange = {
  revision: number | null;
  customer: string;
  seller: string;
  path: string;
  previous_revision: number | null;
  previous_seller: string;
  previous_path: string;
  components: EligibilityRow[];
};
export type ContractBinding = { state: string; rule: string };

export type ContractProposal = {
  kind: string;
  state: string;
  digest: string;
  proposer: string;
  proposer_login: string;
  viewer_may_approve: boolean;
  viewer_may_withdraw: boolean;
  terms: TermsChange;
  start: { name: string; profile: string; revision: number | null; from: string; continuation: string; term_end: string; policy: ContractPolicy } | null;
  change: { contract_sequence: number | null; from: string; revision: number | null; term_end: string; event_kind: string } | null;
  policy: { contract_sequence: number | null; policy: ContractPolicy } | null;
  settle: { contract_sequence: number | null; as_of: string } | null;
};

export type PolicyVersion = ContractPolicy & { until: string; in_force: boolean };
export type ContractPolicyPage = {
  revision: string;
  contract: string;
  today: string;
  at: string;
  contract_sequence: number | null;
  voided: boolean;
  in_force: PolicyVersion | null;
  count: number | null;
  versions: PolicyVersion[];
  next: string;
};

export type ContractDetail = {
  revision: string;
  today: string;
  from: string;
  until: string;
  impact: ContractImpact;
  contract: ContractRow;
  terms: ContractTerms[];
  events: ContractEvent[];
  segments: ContractSegment[];
  reopenings: number | null;
  evidence: ContractEvidence[];
  records: ContractRecord[];
  earlier_records: number | null;
  actions: Record<ContractActionKey, ContractAction>;
  viewer_rights: Record<string, boolean>;
  proposals: ContractProposal[];
  binding: ContractBinding;
  term_end: string;
};

type Raw = Record<string, unknown>;

const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : typeof v === "number" ? String(v) : "");
const num = (v: unknown): number | null => (typeof v === "number" && Number.isFinite(v) ? v : null);
const strs = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x) => typeof x === "string") : []);
const rows = <T,>(v: unknown, f: (r: Raw) => T): T[] => (Array.isArray(v) ? v.filter((x) => x && typeof x === "object" && !Array.isArray(x)).map((x) => f(x as Raw)) : []);
const flag = (v: unknown): boolean | null => (typeof v === "boolean" ? v : null);

export function impactOf(v: unknown): ContractImpact {
  const r = obj(v);
  const one = (x: unknown) => (typeof x === "string" && x ? x : "unknown");
  return { money: one(r.money), proration: one(r.proration), publication: one(r.publication), erp: one(r.erp), final_amount_decision: one(r.final_amount_decision) };
}

export function contractRowOf(r: Raw): ContractRow {
  return {
    id: str(r.id),
    name: str(r.name),
    profile: str(r.profile),
    profile_name: str(r.profile_name),
    buyer: str(r.buyer),
    payer: str(r.payer),
    issuer: str(r.issuer),
    path: str(r.path),
    currency: str(r.currency),
    timezone: str(r.timezone),
    cycle: str(r.cycle),
    state: str(r.state),
    lifecycle_revision: num(r.lifecycle_revision),
    settlement: str(r.settlement),
    sequence: num(r.sequence),
    start: str(r.start),
    end: str(r.end),
    open_gaps: num(r.open_gaps),
    voided: flag(r.voided),
  };
}

function countOf(v: unknown): ContractCount | null {
  const c = obj(v);
  const value = c.value;
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0) return null;
  return { value, certainty: c.certainty === "exact" ? "exact" : "lower_bound" };
}

export function contractsPageOf(body: Raw): ContractsPage {
  const buyers = Array.isArray(body.buyers) ? body.buyers.filter((b): b is string => typeof b === "string" && b !== "") : null;
  const budget = typeof body.scan_budget === "number" && Number.isSafeInteger(body.scan_budget) && body.scan_budget > 0 ? body.scan_budget : 0;
  return { revision: str(body.revision), on: str(body.on), today: str(body.today), impact: impactOf(body.impact), contracts: rows(body.contracts, contractRowOf),
    next: str(body.next), count: countOf(body.count), buyers, scan_stopped: body.scan_stopped === true, scan_budget: budget };
}

export function contractsQueryString(q: ContractsQuery): string {
  const p = new URLSearchParams();
  for (const key of ["on", "state", "settlement", "path", "buyer", "after"] as const) if (q[key]) p.set(key, q[key] as string);
  if (q.limit) p.set("limit", String(q.limit));
  const s = p.toString();
  return s ? "?" + s : "";
}

function actionOf(v: unknown): ContractAction {
  const r = obj(v);
  if (!("allowed" in r)) return { allowed: false, blocked: "missing", earliest: "" };
  const blocked = str(r.blocked);
  const extra: Pick<ContractAction, "hint" | "grace_until"> = {};
  if (str(r.hint)) extra.hint = str(r.hint);
  if (str(r.grace_until)) extra.grace_until = str(r.grace_until);
  if (r.allowed === true && blocked === "") return { allowed: true, blocked: "", earliest: str(r.earliest), ...extra };
  return { allowed: false, blocked: blocked || "unknown", earliest: "", ...extra };
}

export function policyOf(v: unknown): ContractPolicy {
  const p = obj(v);
  return { from: str(p.from), day_basis: str(p.day_basis), suspended: str(p.suspended), remainder: str(p.remainder), grace_days: num(p.grace_days), billing_cycle: str(p.billing_cycle) };
}

function termsChangeOf(v: unknown): TermsChange {
  const t = obj(v);
  return {
    revision: num(t.revision),
    customer: str(t.customer),
    seller: str(t.seller),
    path: str(t.path),
    previous_revision: num(t.previous_revision),
    previous_seller: str(t.previous_seller),
    previous_path: str(t.previous_path),
    components: rows(t.components, (c) => ({
      id: str(c.id),
      kind: str(c.kind),
      provider_payment_responsible: str(c.provider_payment_responsible),
      seller_billable: flag(c.seller_billable),
      proposed: c.proposed === true,
      eligibility: str(c.eligibility),
      previous_eligibility: str(c.previous_eligibility),
      change: str(c.change),
    })),
  };
}

const member = (v: unknown): Raw | null => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : null);

function versionOf(v: Raw): PolicyVersion {
  return { ...policyOf(v), until: str(v.until), in_force: v.in_force === true };
}

export function policyPageOf(body: Raw): ContractPolicyPage {
  const current = member(body.in_force);
  return {
    revision: str(body.revision),
    contract: str(body.contract),
    today: str(body.today),
    at: str(body.at),
    contract_sequence: num(body.contract_sequence),
    voided: body.voided === true,
    in_force: current ? versionOf(current) : null,
    count: num(body.count),
    versions: rows(body.versions, versionOf),
    next: str(body.next),
  };
}

export function proposalOf(p: Raw): ContractProposal {
  const settle = member(p.settle);
  const start = member(p.start);
  const change = member(p.change);
  const policy = member(p.policy);
  return {
    kind: str(p.kind),
    state: str(p.state),
    digest: str(p.digest),
    proposer: str(p.proposer),
    proposer_login: str(p.proposer_login),
    viewer_may_approve: p.viewer_may_approve === true,
    viewer_may_withdraw: p.viewer_may_withdraw === true,
    terms: termsChangeOf(p.terms),
    start: start ? { name: str(start.name), profile: str(start.profile), revision: num(start.revision), from: str(start.from), continuation: str(start.continuation), term_end: str(start.term_end),
      policy: policyOf(start.policy) } : null,
    change: change ? { contract_sequence: num(change.contract_sequence), from: str(change.from), revision: num(change.revision), term_end: str(change.term_end), event_kind: str(change.event_kind) } : null,
    policy: policy ? { contract_sequence: num(policy.contract_sequence), policy: policyOf(policy.policy) } : null,
    settle: settle ? { contract_sequence: num(settle.contract_sequence), as_of: str(settle.as_of) } : null,
  };
}

function rightsOf(v: unknown): Record<string, boolean> {
  return Object.fromEntries(Object.entries(obj(v)).filter(([, held]) => held === true).map(([right]) => [right, true]));
}

export function contractDetailOf(body: Raw): ContractDetail {
  const actions = obj(body.actions);
  return {
    revision: str(body.revision),
    today: str(body.today),
    from: str(body.from),
    until: str(body.until),
    impact: impactOf(body.impact),
    contract: contractRowOf(obj(body.contract)),
    terms: rows(body.terms, (t) => ({
      revision: num(t.revision),
      customer: str(t.customer),
      seller: str(t.seller),
      path: str(t.path),
      components: rows(t.components, (c) => ({ id: str(c.id), kind: str(c.kind), provider_payment_responsible: str(c.provider_payment_responsible), seller_billable: flag(c.seller_billable) })),
    })),
    events: rows(body.events, (e) => ({
      id: str(e.id),
      kind: str(e.kind),
      from: str(e.from),
      revision: num(e.revision),
      withdraw_blocked: typeof e.withdraw_blocked === "string" ? e.withdraw_blocked : "missing",
      cancel_required: e.cancel_required === true,
    })),
    segments: rows(body.segments, (g) => ({ from: str(g.from), until: str(g.until), days: num(g.days), state: str(g.state), revision: num(g.revision) })),
    reopenings: num(body.reopenings),
    evidence: rows(body.evidence, (e) => ({
      sequence: num(e.sequence),
      write: str(e.write),
      kind: str(e.kind),
      reference: str(e.reference),
      covered_until: str(e.covered_until),
      resolves: strs(e.resolves),
      reason: str(e.reason),
      owner: str(e.owner),
      owner_login: str(e.owner_login),
      follow_up: str(e.follow_up),
      resolved: e.resolved === true,
      reference_standing: str(e.reference_standing),
      coverage: str(e.coverage),
      owner_standing: str(e.owner_standing),
      follow_up_standing: str(e.follow_up_standing),
    })),
    records: rows(body.records, (r) => ({
      sequence: num(r.sequence),
      at: str(r.at),
      write: str(r.write),
      kind: str(r.kind),
      added: strs(r.added),
      withdrawn: strs(r.withdrawn),
      cancel: str(r.cancel),
      as_of: str(r.as_of),
      reopen: str(r.reopen),
      state: str(r.state),
      actor: str(r.actor),
      actor_login: str(r.actor_login),
      reason: str(r.reason),
    })),
    earlier_records: num(body.earlier_records),
    actions: Object.fromEntries(actionKeys.map((k) => [k, actionOf(actions[k])])) as Record<ContractActionKey, ContractAction>,
    viewer_rights: rightsOf(body.viewer_rights),
    proposals: rows(body.proposals, proposalOf),
    binding: bindingOf(body.binding),
    term_end: str(body.term_end),
  };
}

function bindingOf(v: unknown): ContractBinding {
  const b = obj(v);
  const state = str(b.state);
  return { state: state === "bound" || state === "broken" ? state : "unknown", rule: str(b.rule) };
}
