export const rowStatuses = ["not_calculated", "held", "calculated", "in_review", "approved", "waived", "invoiced"] as const;
export const runStatuses = ["no_bill_run", "open", "calculated", "in_review", "approved", "closed"] as const;
export type RowStatus = (typeof rowStatuses)[number];
export type RunStatus = (typeof runStatuses)[number];
export type ApprovalState = "approved" | "pending" | "none";

export type Money = { currency: string; amount: string };
export type Margin = { currency: string; basis: string; charge: string; cost: string; margin: string; percent: string; absent: string };
export type RateBase = {amount:string; scale:number; mode:string; bundle:boolean};
export type Candidate = {
  selfIssue?: boolean;
  adjustmentLocked?: boolean;
  rateBase?: RateBase;
  id: string; digest: string; total: string; currency: string; basis: string; cost: string; approvalState: ApprovalState; approval: string; rejected: boolean;
  converted: string; convertedCurrency: string; snapshot: string;
};
export type Item = { stage: string; state: string; waiverPending: boolean };
export type Row = {
  contract: string; name: string; customer: string; profile: string; status: RowStatus; held: { stage: string; reason: string } | null; blockers: string[];
  items: Item[]; candidates: Candidate[]; adjusted?: Money[]; adjustmentBlocked?: boolean; charge: Money[]; margin: Margin[];
};
export type Close = { state: "pending" | "closed"; proposer: string; proposedAt: string; approver: string; approvedAt: string; digest: string; customers: number };
export type Due = { stage: string; original: string; current: string };
export type RunBlocker = { code: string; period: string };
export type Run = {
  period: string; cycle: string; status: RunStatus; customers: number; counts: Record<RowStatus, number>; adjusted?: Money[]; adjustmentBlocked?: boolean; charge: Money[]; margin: Margin[]; waived: Money[];
  approvalsPending: number; blockers: RunBlocker[]; closeReady: boolean; closeRefusal: string; close: Close | null; dues: Due[];
};
export type RunPage = { runs: Run[]; next: string };
export type RunDetail = { run: Run; rows: Row[]; next: string };
export type Reader = { read(path: string): Promise<Record<string, unknown>> };

export class Malformed extends Error {
  constructor(readonly where: string) {
    super("invalid_response:" + where);
  }
}

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);
const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const currencyForm = /^[A-Z]{3}$/;
const decimalForm = /^-?(0|[1-9]\d*)(\.\d{1,38})?$/;
const timeForm = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;
const digestForm = /^[a-f0-9]{64}$/;

export const validPeriod = (v: string) => periodForm.test(v);

function need(ok: boolean, where: string): void {
  if (!ok) throw new Malformed(where);
}
function obj(v: unknown, where: string): Obj {
  need(isObj(v), where);
  return v as Obj;
}
function list(v: unknown, where: string): unknown[] {
  need(Array.isArray(v), where);
  return v as unknown[];
}
function text(o: Obj, k: string, where: string, optional = false): string {
  const v = o[k];
  if (v === undefined && optional) return "";
  need(typeof v === "string" && v.length <= 4096 && !/[\u0000-\u001f\u007f]/.test(v), `${where}.${k}`);
  return v as string;
}
function shaped(o: Obj, k: string, form: RegExp, where: string, optional = false): string {
  const v = text(o, k, where, optional);
  need(v === "" ? optional : form.test(v), `${where}.${k}`);
  return v;
}
function count(o: Obj, k: string, where: string): number {
  const v = o[k];
  need(typeof v === "number" && Number.isSafeInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}
function flag(o: Obj, k: string, where: string): boolean {
  need(typeof o[k] === "boolean", `${where}.${k}`);
  return o[k] as boolean;
}
function oneOf<T extends string>(o: Obj, k: string, values: readonly T[], where: string): T {
  const v = text(o, k, where);
  need((values as readonly string[]).includes(v), `${where}.${k}`);
  return v as T;
}

function moneyOf(v: unknown, where: string): Money {
  const o = obj(v, where);
  return { currency: shaped(o, "currency", currencyForm, where), amount: shaped(o, "amount", decimalForm, where) };
}

function marginOf(v: unknown, where: string): Margin {
  const o = obj(v, where);
  const m = {
    currency: shaped(o, "currency", currencyForm, where), basis: shaped(o, "cost_basis", idForm, where), charge: shaped(o, "charge", decimalForm, where),
    cost: shaped(o, "cost", decimalForm, where, true), margin: shaped(o, "margin", decimalForm, where, true), percent: shaped(o, "margin_percent", decimalForm, where, true),
    absent: shaped(o, "absent_reason", idForm, where, true),
  };
  need(m.absent ? !m.cost && !m.margin && !m.percent : !!m.cost && !!m.margin, `${where}.absent_reason`);
  return m;
}

function candidateOf(v: unknown, where: string): Candidate {
  const o = obj(v, where);
  const base=o.rate_base===undefined?null:obj(o.rate_base,where);
  return {
    ...(o.self_issue === undefined ? {} : {selfIssue: flag(o,"self_issue",where)}),
    ...(o.adjustment_locked === undefined ? {} : {adjustmentLocked: flag(o, "adjustment_locked", where)}),
    ...(base?{rateBase:{amount:shaped(base,"amount",decimalForm,where),scale:count(base,"scale",where),mode:shaped(base,"mode",idForm,where),bundle:flag(base,"bundle",where)}}:{}),
    id: shaped(o, "id", idForm, where), digest: shaped(o, "digest", digestForm, where), total: shaped(o, "rating_total", decimalForm, where),
    currency: shaped(o, "currency", currencyForm, where), basis: shaped(o, "cost_basis", idForm, where), cost: shaped(o, "cost", decimalForm, where, true),
    approvalState: oneOf(o, "approval_state", ["approved", "pending", "none"] as const, where), approval: shaped(o, "approval", idForm, where, true),
    rejected: flag(o, "rejected_request", where), converted: shaped(o, "converted_total", decimalForm, where, true),
    convertedCurrency: shaped(o, "converted_currency", currencyForm, where, true), snapshot: shaped(o, "fx_snapshot", idForm, where, true),
  };
}

export function rowOf(v: unknown, where: string): Row {
  const o = obj(v, where);
  const held = o.held === null ? null : obj(o.held, `${where}.held`);
  return {
    contract: shaped(o, "contract", idForm, where), name: text(o, "contract_name", where), customer: shaped(o, "customer", idForm, where, true),
    profile: shaped(o, "billing_profile", idForm, where, true), status: oneOf(o, "status", rowStatuses, where),
    held: held && { stage: shaped(held, "stage", idForm, `${where}.held`), reason: text(held, "reason", `${where}.held`) },
    blockers: list(o.blockers, `${where}.blockers`).map((b, i) => { need(typeof b === "string" && idForm.test(b), `${where}.blockers[${i}]`); return b as string; }),
    items: list(o.closing_items, `${where}.closing_items`).map((x, i) => {
      const it = obj(x, `${where}.closing_items[${i}]`);
      return { stage: shaped(it, "stage", idForm, `${where}.item`), state: shaped(it, "state", idForm, `${where}.item`), waiverPending: flag(it, "waiver_pending", `${where}.item`) };
    }),
    candidates: list(o.candidates, `${where}.candidates`).map((x, i) => candidateOf(x, `${where}.candidates[${i}]`)),
    ...(o.charge_after_adjustments!==undefined ? {adjusted:list(o.charge_after_adjustments,where).map((x,i)=>moneyOf(x,where+".adjusted["+i+"]"))}:{}),
    ...(o.adjustment_blocked!==undefined?{adjustmentBlocked:flag(o,"adjustment_blocked",where)}:{}),
    charge: list(o.charge, `${where}.charge`).map((x, i) => moneyOf(x, `${where}.charge[${i}]`)),
    margin: list(o.margin, `${where}.margin`).map((x, i) => marginOf(x, `${where}.margin[${i}]`)),
  };
}

function closeOf(v: unknown, where: string): Close | null {
  if (v === null) return null;
  const o = obj(v, where);
  const c = {
    state: oneOf(o, "state", ["pending", "closed"] as const, where), proposer: shaped(o, "proposer", idForm, where), proposedAt: shaped(o, "proposed_at", timeForm, where),
    approver: shaped(o, "approver", idForm, where, true), approvedAt: shaped(o, "approved_at", timeForm, where, true), digest: shaped(o, "digest", digestForm, where),
    customers: count(o, "customers", where),
  };
  need(c.state === "closed" ? !!c.approver && !!c.approvedAt : !c.approver, `${where}.approver`);
  return c;
}

export function runOf(v: unknown, where = "run"): Run {
  const o = obj(v, where);
  const counts = obj(o.counts, `${where}.counts`);
  const run: Run = {
    period: shaped(o, "period", periodForm, where), cycle: shaped(o, "cycle", idForm, where), status: oneOf(o, "status", runStatuses, where), customers: count(o, "customers", where),
    counts: Object.fromEntries(rowStatuses.map((s) => [s, count(counts, s, `${where}.counts`)])) as Record<RowStatus, number>,
    ...(o.charge_after_adjustments!==undefined ? {adjusted:list(o.charge_after_adjustments,where).map((x,i)=>moneyOf(x,where+".adjusted["+i+"]"))}:{}),
    ...(o.adjustment_blocked!==undefined?{adjustmentBlocked:flag(o,"adjustment_blocked",where)}:{}),
    charge: list(o.charge, `${where}.charge`).map((x, i) => moneyOf(x, `${where}.charge[${i}]`)),
    margin: list(o.margin, `${where}.margin`).map((x, i) => marginOf(x, `${where}.margin[${i}]`)),
    waived: list(o.waived, `${where}.waived`).map((x, i) => moneyOf(x, `${where}.waived[${i}]`)),
    approvalsPending: count(o, "approvals_pending", where),
    blockers: list(o.blockers, `${where}.blockers`).map((x, i) => {
      const b = obj(x, `${where}.blockers[${i}]`);
      return { code: shaped(b, "code", idForm, `${where}.blockers`), period: shaped(b, "period", periodForm, `${where}.blockers`, true) };
    }),
    closeReady: flag(o, "close_ready", where), closeRefusal: shaped(o, "close_refusal", idForm, where, true), close: closeOf(o.close, `${where}.close`),
    dues: list(o.stage_dues, `${where}.stage_dues`).map((x, i) => {
      const d = obj(x, `${where}.stage_dues[${i}]`);
      return { stage: shaped(d, "stage", idForm, `${where}.due`), original: shaped(d, "original_due", timeForm, `${where}.due`), current: shaped(d, "current_due", timeForm, `${where}.due`) };
    }),
  };
  need(rowStatuses.reduce((n, s) => n + run.counts[s], 0) === run.customers, `${where}.counts`);
  need(run.closeReady ? !run.closeRefusal : !!run.closeRefusal, `${where}.close_refusal`);
  need((run.status === "closed") === (run.close?.state === "closed"), `${where}.status`);
  return run;
}

function envelope(body: Record<string, unknown>): void {
  need(body.schema === 1 && body.read_only === true, "envelope");
  need(body.amount_basis === "rated_candidate_total" && body.cost_rule === "candidate_input_cost", "envelope.basis");
}

function nextOf(body: Record<string, unknown>): string {
  return shaped(body, "next", idForm, "envelope", true);
}

export function runPageOf(body: Record<string, unknown>): RunPage {
  envelope(body);
  const runs = list(body.runs, "runs").map((x, i) => runOf(x, `runs[${i}]`));
  need(new Set(runs.map((r) => r.period)).size === runs.length, "runs.period");
  return { runs, next: nextOf(body) };
}

export function runDetailOf(body: Record<string, unknown>, period: string): RunDetail {
  envelope(body);
  const run = runOf(body.run);
  need(run.period === period, "run.period");
  const rows = list(body.rows, "rows").map((x, i) => rowOf(x, `rows[${i}]`));
  need(new Set(rows.map((r) => r.contract)).size === rows.length, "rows.contract");
  return { run, rows, next: nextOf(body) };
}

export async function loadRuns(reader: Reader, after = ""): Promise<RunPage> {
  return runPageOf(await reader.read("/bill-runs" + (after ? "?after=" + encodeURIComponent(after) : "")));
}

export async function loadRun(reader: Reader, period: string, after = ""): Promise<RunDetail> {
  return runDetailOf(await reader.read("/bill-runs/" + encodeURIComponent(period) + (after ? "?after=" + encodeURIComponent(after) : "")), period);
}
