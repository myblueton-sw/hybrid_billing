import { loadRun, loadRuns, Malformed, validPeriod, type Reader, type Row } from "../../../calculation/pages/billing-runs/runs-api";

export type Totals = { currency: string; source: string; adjustment: string; total: string };
export type Adjustment = Totals & {
  id: string;
  customer: string;
  contract: string;
  candidate: string;
  candidate_digest: string;
  period: string;
  revision: number;
  subject: string;
  digest: string;
  opener: string;
  state: string;
  flags: string[];
  resolution: string;
  replaces: string;
  replaced_by: string;
  replaces_subject: string;
  replaced_by_subject?: string;
  request?: string;
  request_digest?: string;
  requester?: string;
  approver?: string;
};
export type Detail = Adjustment & {
  rate_mode?:string; rate_scale?:number;
  lines: { id: string; charge?: string; amount: string; adjusted: string }[];
  entries: {
    id: string;
    kind: string;
    line: string;
    amount: string;
    target: string;
    author: string;
    reason: string;
    finding: string;
    evidence: string[];
    active: boolean;
    description?: string;
    alias?: string;
    input_rate?: string;
    input_basis?: "scope" | "percent" | "base_line" | "base_scope";
    written_at: string;
    removed_by: string;
    removed_at: string;
  }[];
  history: { actor: string; action: string; reason: string; at: string; request: string }[];
  differences: { entry: string; amount: string; line: string }[];
  check: null | { tax: string; allocation: string; final: string; tax_amount: string };
};
export type Page = {
  period: string;
  months: string[];
  closed: boolean;
  missing: boolean;
  partial: boolean;
  rows: Adjustment[];
  contracts: Row[];
  totals?: Totals[];
  detail?: Detail;
  next: string;
  request: string;
};
const id = (v: unknown) => typeof v === "string" && /^[a-zA-Z0-9._:-]{1,128}$/.test(v);
const hash = (v: unknown) => typeof v === "string" && /^[a-f0-9]{64}$/.test(v);
const decimal = (v: unknown) => typeof v === "string" && /^-?\d+(\.\d+)?$/.test(v);
function need(ok: unknown): asserts ok {
  if (!ok) throw new Malformed("adjustments");
}
function amounts(r: Totals) {
  need(typeof r.currency === "string" && /^[A-Z]{3}$/.test(r.currency) && [r.source, r.adjustment, r.total].every(decimal));
}
function validate(r: Adjustment, period: string, contract: string) {
  amounts(r);
  need(
    [r.id, r.customer, r.contract, r.candidate, r.opener].every(id) &&
      hash(r.candidate_digest) &&
      r.period === period &&
      (!contract || r.contract === contract) &&
      Number.isSafeInteger(r.revision) &&
      r.revision > 0 &&
      ["open", "submitted", "released", "withdrawn"].includes(r.state) &&
      Array.isArray(r.flags) &&
      r.flags.every(id),
  );
  need(["", "retired", "replaced"].includes(r.resolution) && hash(r.digest));
  if (r.state === "submitted" || r.state === "released") need(hash(r.subject));
  if (r.request) need(id(r.request) && id(r.requester) && hash(r.request_digest));
}
export function detailOf(raw: Record<string, unknown>, selected: string, period: string, contract: string) {
  const r = raw.adjustment as Detail;
  validate(r, period, contract);
  need(
    (r.rate_scale===undefined && r.rate_mode===undefined || Number.isInteger(r.rate_scale) && typeof r.rate_mode==="string") &&
    r.id === selected &&
      typeof raw.partial === "boolean" &&
      Array.isArray(r.lines) &&
      r.lines.length > 0 &&
      r.lines.every((x) => id(x.id) && decimal(x.amount) && decimal(x.adjusted)),
  );
  need(
    Array.isArray(r.entries) &&
      r.entries.every(
        (e) =>
          id(e.id) &&
          (e.alias === undefined || typeof e.alias === "string") &&
          ((e.input_basis === undefined && e.input_rate === undefined) ||
           ((e.input_basis === "percent" || e.input_basis === "scope" || e.input_basis==="base_line" || e.input_basis==="base_scope") && typeof e.input_rate==="string" && decimal(e.input_rate))) &&
          (e.description === undefined || typeof e.description === "string") &&
          id(e.author) &&
          id(e.line) &&
          typeof e.active === "boolean" &&
          Array.isArray(e.evidence) &&
          e.evidence.every(id) &&
          decimal(e.amount || e.target),
      ),
  );
  need(
    Array.isArray(r.history) &&
      r.history.every((h) => id(h.actor) && id(h.action) && typeof h.reason === "string") &&
      Array.isArray(r.differences) &&
      r.differences.every((d) => decimal(d.amount)),
  );
  if (r.state === "submitted")
    need(r.check && decimal(r.check.final) && decimal(r.check.tax_amount) && hash(r.check.tax) && hash(r.check.allocation));
  return r;
}
export async function readPage(api: Reader, month: string, contract: string, after: string, selected: string): Promise<Page> {
  const months: string[] = [];
  let cursor = "";
  const seen = new Set<string>();
  do {
    need(!seen.has(cursor));
    seen.add(cursor);
    const part = await loadRuns(api, cursor);
    months.push(...part.runs.map((r) => r.period));
    cursor = part.next;
  } while (cursor);
  const period = month || months[0] || "";
  const page: Page = { period, months, closed: false, missing: true, partial: false, rows: [], contracts: [], request: "", next: "" };
  if (!period) return page;
  need(validPeriod(period));
  const q = new URLSearchParams({ period });
  if (contract) q.set("contract", contract);
  if (after) q.set("after", after);
  const raw = await api.read("/adjustments?" + q);
  page.request = String(raw.request_id ?? "");
  need(
    typeof raw.partial === "boolean" &&
      typeof raw.no_bill_run === "boolean" &&
      Array.isArray(raw.adjustments) &&
      (raw.next === "" || id(raw.next)),
  );
  if (raw.no_bill_run) {
    need(!raw.adjustments.length && !raw.partial);
    return page;
  }
  page.missing = false;
  page.partial = raw.partial;
  page.next = String(raw.next);
  page.rows = raw.adjustments;
  page.rows.forEach((r) => validate(r, period, contract));
  need(new Set(page.rows.map((r) => r.id)).size === page.rows.length);
  if (raw.totals !== undefined) {
    need(Array.isArray(raw.totals));
    raw.totals.forEach(amounts);
    page.totals = raw.totals;
  }
  seen.clear();
  do {
    need(!seen.has(cursor));
    seen.add(cursor);
    const run = await loadRun(api, period, cursor);
    page.closed ||= run.run.status === "closed";
    page.contracts.push(...run.rows);
    cursor = run.next;
  } while (cursor);
  if (selected) {
    const row = page.rows.find((r) => r.id === selected);
    need(row);
    const response = await api.read("/adjustments/" + encodeURIComponent(selected));
    page.detail = detailOf(response, selected, period, row.contract);
    need(
      page.detail.revision === row.revision &&
        page.detail.digest === row.digest &&
        page.detail.state === row.state &&
        page.detail.request === row.request &&
        page.detail.resolution === row.resolution,
    );
    page.partial ||= response.partial === true;
  }
  return page;
}
export function latestRead() {
  let seq = 0;
  return {
    start() {
      const key = ++seq;
      return () => seq === key;
    },
    cancel() {
      seq++;
    },
  };
}

export function chargeBlock(row?: Pick<Row, "items" | "status">) {
  if (!row) return "unknown";
  if (row.status === "invoiced" || row.items.some((i) => i.stage === "issue" && i.state === "done")) return "issued";
  if (row.status === "waived" || row.items.some((i) => ["approve", "issue"].includes(i.stage) && i.state === "waived"))
    return "waived";
  return ["issue", "approve"].every((s) => row.items.some((i) => i.stage === s)) ? "" : "unknown";
}
