type Raw = Record<string, unknown>;
export type Reader = { read(path: string): Promise<Raw> };

const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : "");
const num = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) ? v : 0);
const list = (v: unknown): Raw[] => (Array.isArray(v) ? v.map(obj) : []);
const bad = () => new Error("invalid_read");
const amount = (v: unknown): string => {
  const s = str(v);
  if (s && !/^-?\d+(\.\d+)?$/.test(s)) throw bad();
  return s;
};

export type Candidate = { id: string; digest: string; customer: string; entity: string; from: string; to: string; total: string; currency: string; basis: string; lines: number; excluded: number; held: boolean; converted: string; target: string };
export type InputLine = { id: string; cls: string; sku: string; service: string; cost: string; quantity: string; currency: string };
export type Charge = { rule: string; kind: string; line: string; amount: string };
export type Claim = { row: string; rule: string; mode: string; start: string; end: string; quantity: string; amount: string; currency: string; credit: boolean; state: string };
export type RecordedBinding = { binding: string; version: number; digest: string; run: string; account: string; from: string; to: string };
export type CandidateDetail = Candidate & { renewal?: "blocked" | "recalculated"; inputs: InputLine[]; charges: Charge[]; exclusions: { line: string; reason: string }[]; notSold: { line: string; outcome: string }[]; claims: Claim[]; run: string; review: string; binding: RecordedBinding | null };

export const reviewListBound = 100;
export const reviewStates = ["awaiting_confirmation", "blocked", "eligible", "rejected"] as const;
export type ReviewState = (typeof reviewStates)[number];
export type ReviewRow = { review: string; state: string; run: string; provider: string; account: string; period: string; preparedBy: string; decidedBy: string; decidedAt: string; comparedAt: string };
export type ReviewList = { state: string; limit: number; total: number; truncated: boolean; rows: ReviewRow[] };

const count = (v: unknown): number => {
  if (typeof v !== "number" || !Number.isSafeInteger(v) || v < 0) throw bad();
  return v;
};

export function reviewListOf(body: Raw, state: ReviewState | ""): ReviewList {
  if (body.schema !== 1 || body.read_only !== true || str(body.state) !== state || !Array.isArray(body.records) || typeof body.truncated !== "boolean") throw bad();
  const limit = count(body.limit), total = count(body.total), n = count(body.count);
  const rows = body.records.map((v) => {
    const x = obj(v);
    const row = { review: str(x.review), state: str(x.recorded_state), run: str(x.run), provider: str(x.provider), account: str(x.account), period: str(x.period),
      preparedBy: str(x.prepared_by), decidedBy: str(x.decided_by), decidedAt: str(x.decided_at), comparedAt: str(x.compared_at) };
    if (!row.review || !(reviewStates as readonly string[]).includes(row.state) || (state && row.state !== state) || !row.comparedAt) throw bad();
    return row;
  });
  if (limit < 1 || limit > reviewListBound || n !== rows.length || n > limit || total < n || body.truncated !== total > n || new Set(rows.map((r) => r.review)).size !== n) throw bad();
  return { state, limit, total, truncated: body.truncated, rows };
}

function recordedBindingOf(v: unknown): RecordedBinding | null {
  if (v === undefined || v === null) return null;
  const b = obj(v);
  if (!str(b.binding) || !str(b.binding_digest) || num(b.binding_version) < 1) throw bad();
  return { binding: str(b.binding), version: num(b.binding_version), digest: str(b.binding_digest), run: str(b.run), account: str(b.account), from: str(b.from), to: str(b.to_exclusive) };
}

export function candidateOf(v: unknown): Candidate {
  const r = obj(v);
  if (!str(r.id) || !/^[a-f0-9]{64}$/.test(str(r.digest))) throw bad();
  return {
    id: str(r.id), digest: str(r.digest), customer: str(r.customer), entity: str(r.legal_entity), from: str(r.from), to: str(r.to), total: amount(r.rating_total), currency: str(r.currency),
    basis: str(r.cost_basis), lines: num(r.lines), excluded: num(r.excluded), held: r.has_held_rule === true, converted: amount(r.converted_total), target: str(r.converted_currency),
  };
}

export function candidateDetailOf(body: Raw): CandidateDetail {
  const r = obj(body.record);
  const p = obj(r.provenance);
  return {
    ...candidateOf(r),
    renewal: r.demo_renewal === "recalculated" ? "recalculated" : r.demo_renewal === undefined ? undefined : "blocked",
    inputs: list(r.input_lines).map((x) => ({ id: str(x.id), cls: str(x.class), sku: str(x.sku), service: str(x.service), cost: amount(x.cost), quantity: amount(x.quantity), currency: str(x.currency) })),
    charges: list(r.charges).map((x) => ({ rule: str(x.rule), kind: str(x.kind), line: str(x.line), amount: amount(x.amount) })),
    exclusions: list(r.exclusions).map((x) => ({ line: str(x.line), reason: str(x.reason) })),
    notSold: list(r.not_sold).map((x) => ({ line: str(x.line), outcome: str(x.outcome) })),
    claims: list(r.claimable).map((x) => ({ row: str(x.row), rule: str(x.rule), mode: str(x.mode), start: str(x.start), end: str(x.end), quantity: amount(x.quantity), amount: amount(x.amount), currency: str(x.currency), credit: x.credit === true, state: str(x.state) })),
    run: str(p.normalization_run), review: str(obj(p.recorded_input).review), binding: recordedBindingOf(p.recorded_binding),
  };
}

export type PreviewLine = { productName?: string; line: string; kind: string; rule: string; sku: string; service: string; quantity: string; unit: string; amount: string; source: string; converted: string; fee: string };
export type Preview = {
  state: string; request: string; candidate: string; seal: string; period: string; from: string; to: string; currency: string; sourceCurrency: string; net: string; tax: string;
  parties: Record<string, string>; lines: PreviewLine[]; fx: Raw | null;
  billing: { from: string; to: string; run: string; account: string; binding: string; version: number; digest: string; claims: { row: string; rule: string; mode: string; start: string; end: string; credit: boolean; state: string }[] } | null;
};

export function previewOf(body: Raw): Preview {
  if (str(body.state) !== "preview_not_issued") throw bad();
  const p = obj(body.parties);
  const b = body.billing && typeof body.billing === "object" ? obj(body.billing) : null;
  return {
    state: str(body.state), request: str(body.request), candidate: str(body.candidate), seal: str(body.seal_label), period: str(body.period), from: str(body.from), to: str(body.to),
    currency: str(body.currency), sourceCurrency: str(body.source_currency), net: amount(body.net), tax: str(body.tax),
    parties: { issuer: str(p.issuer_legal_entity), buyer: str(p.buyer_legal_entity), customer: str(p.customer), contract: `${str(p.contract)} r${num(p.contract_revision)}`, profile: `${str(p.billing_profile)} r${num(p.billing_profile_revision)}` },
    lines: list(body.lines).map((x) => ({ productName: str(x.product_name), line: str(x.line), kind: str(x.kind), rule: str(x.rule), sku: str(x.sku), service: str(x.service), quantity: amount(x.quantity), unit: str(x.unit), amount: amount(x.amount), source: amount(x.source_amount), converted: amount(x.converted_amount), fee: amount(x.fee) })),
    fx: body.fx && typeof body.fx === "object" ? obj(body.fx) : null,
    billing: b && {
      from: str(b.from), to: str(b.to_exclusive), run: str(b.run), account: str(b.account), binding: str(b.binding), version: num(b.binding_version), digest: str(b.binding_digest),
      claims: list(b.claims).map((x) => ({ row: str(x.row), rule: str(x.rule), mode: str(x.mode), start: str(x.start), end: str(x.end), credit: x.credit === true, state: str(x.state) })),
    },
  };
}

export function chargeReads(api: Reader) {
  const id = (v: string) => encodeURIComponent(v);
  return {
    candidates: async (): Promise<Candidate[]> => {
      const body = await api.read("/charge-candidates");
      if (body.records === null || body.records === undefined) return [];
      if (!Array.isArray(body.records)) throw bad();
      return body.records.map(candidateOf);
    },
    candidate: (c: string) => async (): Promise<CandidateDetail> => candidateDetailOf(await api.read(`/charge-candidates/${id(c)}`)),
    reviews: (state: ReviewState | "") => async (): Promise<ReviewList> => reviewListOf(await api.read(`/input-reviews${state ? `?state=${state}` : ""}`), state),
    preview: (r: string) => async (): Promise<Preview> => previewOf(await api.read(`/financial-charges/${id(r)}/preview`)),
  };
}
