export const periodSources = ["query", "oldest_open_run", "newest_run", "server_clock"] as const;
export const actionKinds = [
  "approvals_waiting", "accounts_with_data_no_charge", "customers_not_calculated", "reconciliations_to_confirm",
  "inquiries_open", "invoices_not_issued_after_close", "close_deadline", "data_not_received",
] as const;
export const actionStates = ["ok", "unavailable", "not_applicable"] as const;
export const dueBucketNames = ["1_30", "31_60", "61_90", "91_plus"] as const;
const runStatuses = ["no_bill_run", "open", "calculated", "in_review", "approved", "closed"] as const;

export type PeriodSource = (typeof periodSources)[number];
export type ActionKind = (typeof actionKinds)[number];
export type ActionState = (typeof actionStates)[number];
export type RunStatus = (typeof runStatuses)[number];

export type ChargeRow = {
  currency: string; charge: string; previous: string; change: string; changePercent: string; changeAbsent: string; percentAbsent: string;
};
export type MarginFigure = { charge: string; cost: string; margin: string; percent: string; absent: string };
export type MarginRow = {
  currency: string; basis: string; current: MarginFigure | null; previous: MarginFigure | null;
  chargeChange: string; costChange: string; marginChange: string; changeAbsent: string;
};
export type Money = {
  state: "ok" | "no_bill_run" | "adjustment_blocked"; charge: ChargeRow[]; margin: MarginRow[]; waived: { currency: string; amount: string }[];
  customers: number; notCalculated: number; held: number; waivedCount: number; previousPeriod: string; previousState: "ok" | "no_bill_run" | "adjustment_blocked";
};
export type Counts = Record<string, number>;
export type BillRun = {
  period: string; cycle: string; status: RunStatus; customers: number; counts: Counts | null; ready: number; approvalsPending: number;
  closeReady: boolean; closeRefusal: string; blockers: { code: string; period: string }[];
  previous: { period: string; status: RunStatus; customers: number; counts: Counts | null };
};
export type Target = { screen: string; filters: Record<string, string> };
export type Action = {
  kind: ActionKind; state: ActionState; reason: string; count: number | null; dueAt: string; pastDue: boolean; target: Target; act: { right: string; kind: string }[];
};
export type Bucket = { count: number; amount: string; staleCount: number; staleAmount: string };
export type DueCurrency = {
  currency: string; notDue: Bucket; dueToday: Bucket; overdue: Bucket; unknown: Bucket; replaced: Bucket; buckets: Record<string, Bucket>; count: number; total: string;
};
export type Dues = { state: "ok" | "unavailable"; reason: string; evaluatedAt: string; currencies: DueCurrency[] };
export type Summary = {
  period: string; source: PeriodSource; asOf: string; money: Money; billRun: BillRun; actions: Action[]; dues: Dues | null;
};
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
const filterValue = /^[A-Za-z0-9._:-]{0,128}$/;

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
function shaped(o: Obj, k: string, form: RegExp, where: string, optional = false): string {
  const v = o[k];
  if (v === undefined && optional) return "";
  need(typeof v === "string" && form.test(v), `${where}.${k}`);
  return v as string;
}
function count(o: Obj, k: string, where: string): number {
  const v = o[k];
  need(typeof v === "number" && Number.isSafeInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}
function oneOf<T extends string>(o: Obj, k: string, values: readonly T[], where: string): T {
  const v = o[k];
  need(typeof v === "string" && (values as readonly string[]).includes(v), `${where}.${k}`);
  return v as T;
}
function countsOf(v: unknown, where: string): Counts | null {
  if (v === null || v === undefined) return null;
  const o = obj(v, where);
  return Object.fromEntries(Object.keys(o).map((k) => [k, count(o, k, where)]));
}

function figureOf(v: unknown, where: string): MarginFigure | null {
  if (v === null || v === undefined) return null;
  const o = obj(v, where);
  const f = {
    charge: shaped(o, "charge", decimalForm, where), cost: shaped(o, "cost", decimalForm, where, true), margin: shaped(o, "margin", decimalForm, where, true),
    percent: shaped(o, "margin_percent", decimalForm, where, true), absent: shaped(o, "absent_reason", idForm, where, true),
  };
  need(f.absent ? !f.cost && !f.margin && !f.percent : !!f.cost && !!f.margin, `${where}.absent_reason`);
  return f;
}

function chargeOf(v: unknown, where: string): ChargeRow {
  const o = obj(v, where);
  const r = {
    currency: shaped(o, "currency", currencyForm, where), charge: shaped(o, "charge", decimalForm, where, true), previous: shaped(o, "previous_charge", decimalForm, where, true),
    change: shaped(o, "change", decimalForm, where, true), changePercent: shaped(o, "change_percent", decimalForm, where, true),
    changeAbsent: shaped(o, "change_absent_reason", idForm, where, true), percentAbsent: shaped(o, "change_percent_absent_reason", idForm, where, true),
  };
  need(!!r.change !== !!r.changeAbsent, `${where}.change_absent_reason`);
  need(!r.changePercent || !!r.change, `${where}.change_percent`);
  return r;
}

function marginOf(v: unknown, where: string): MarginRow {
  const o = obj(v, where);
  const r = {
    currency: shaped(o, "currency", currencyForm, where), basis: shaped(o, "cost_basis", idForm, where),
    current: figureOf(o.current, `${where}.current`), previous: figureOf(o.previous, `${where}.previous`),
    chargeChange: shaped(o, "charge_change", decimalForm, where, true), costChange: shaped(o, "cost_change", decimalForm, where, true),
    marginChange: shaped(o, "margin_change", decimalForm, where, true), changeAbsent: shaped(o, "change_absent_reason", idForm, where, true),
  };
  need(!!r.marginChange !== !!r.changeAbsent, `${where}.change_absent_reason`);
  return r;
}

function moneyOf(v: unknown): Money {
  const o = obj(v, "money");
  need((o.amount_basis === "rated_candidate_total" || o.amount_basis === "charge_after_adjustments") && o.cost_rule === "candidate_input_cost", "money.basis");
  return {
    state: oneOf(o, "state", ["ok", "no_bill_run", "adjustment_blocked"] as const, "money"),
    charge: list(o.charge, "money.charge").map((x, i) => chargeOf(x, `money.charge[${i}]`)),
    margin: list(o.margin, "money.margin").map((x, i) => marginOf(x, `money.margin[${i}]`)),
    waived: list(o.waived, "money.waived").map((x, i) => {
      const w = obj(x, `money.waived[${i}]`);
      return { currency: shaped(w, "currency", currencyForm, "money.waived"), amount: shaped(w, "amount", decimalForm, "money.waived") };
    }),
    customers: count(o, "customers", "money"), notCalculated: count(o, "customers_not_calculated", "money"), held: count(o, "customers_held", "money"),
    waivedCount: count(o, "customers_waived", "money"), previousPeriod: shaped(o, "previous_period", periodForm, "money"),
    previousState: oneOf(o, "previous_state", ["ok", "no_bill_run", "adjustment_blocked"] as const, "money"),
  };
}

function billRunOf(v: unknown): BillRun {
  const o = obj(v, "bill_run");
  const p = obj(o.previous, "bill_run.previous");
  return {
    period: shaped(o, "period", periodForm, "bill_run"), cycle: shaped(o, "cycle", idForm, "bill_run", true), status: oneOf(o, "status", runStatuses, "bill_run"),
    customers: count(o, "customers", "bill_run"), counts: countsOf(o.counts, "bill_run.counts"), ready: count(o, "ready", "bill_run"),
    approvalsPending: count(o, "approvals_pending", "bill_run"), closeReady: o.close_ready === true, closeRefusal: shaped(o, "close_refusal", idForm, "bill_run", true),
    blockers: list(o.blockers, "bill_run.blockers").map((x, i) => {
      const b = obj(x, `bill_run.blockers[${i}]`);
      return { code: shaped(b, "code", idForm, "bill_run.blockers"), period: shaped(b, "period", periodForm, "bill_run.blockers", true) };
    }),
    previous: {
      period: shaped(p, "period", periodForm, "bill_run.previous"), status: oneOf(p, "status", runStatuses, "bill_run.previous"),
      customers: count(p, "customers", "bill_run.previous"), counts: countsOf(p.counts, "bill_run.previous.counts"),
    },
  };
}

function actionOf(v: unknown, where: string): Action {
  const o = obj(v, where);
  const t = obj(o.target, `${where}.target`);
  const filters = obj(t.filters ?? {}, `${where}.target.filters`);
  const raw = o.count;
  need(raw === undefined || (typeof raw === "number" && Number.isSafeInteger(raw)), `${where}.count`);
  const a: Action = {
    kind: oneOf(o, "kind", actionKinds, where), state: oneOf(o, "state", actionStates, where), reason: shaped(o, "reason", idForm, where, true),
    count: raw === undefined ? null : (raw as number), dueAt: shaped(o, "due_at", timeForm, where, true), pastDue: o.past_due === true,
    target: {
      screen: shaped(t, "screen", /^[A-Z]\d{2}$/, `${where}.target`),
      filters: Object.fromEntries(Object.keys(filters).map((k) => {
        need(idForm.test(k), `${where}.target.filters`);
        return [k, shaped(filters, k, filterValue, `${where}.target.filters`)];
      })),
    },
    act: list(o.act ?? [], `${where}.act`).map((x, i) => {
      const r = obj(x, `${where}.act[${i}]`);
      return { right: shaped(r, "right", idForm, `${where}.act`), kind: shaped(r, "kind", idForm, `${where}.act`) };
    }),
  };
  need(a.state === "ok" ? a.count !== null && !a.reason : a.count === null && !!a.reason, `${where}.state`);
  need(a.count === null || a.count >= 0 || a.kind === "close_deadline", `${where}.count`);
  return a;
}

function bucketOf(v: unknown, where: string): Bucket {
  const o = obj(v, where);
  return {
    count: count(o, "count", where), amount: shaped(o, "amount", decimalForm, where), staleCount: count(o, "stale_count", where),
    staleAmount: shaped(o, "stale_amount", decimalForm, where),
  };
}

function duesOf(v: unknown): Dues | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, "due_dates");
  const d: Dues = {
    state: oneOf(o, "state", ["ok", "unavailable"] as const, "due_dates"), reason: shaped(o, "reason", idForm, "due_dates", true),
    evaluatedAt: shaped(o, "evaluated_at", timeForm, "due_dates", true),
    currencies: list(o.currencies ?? [], "due_dates.currencies").map((x, i) => {
      const where = `due_dates.currencies[${i}]`;
      const c = obj(x, where);
      const b = obj(c.overdue_buckets ?? {}, `${where}.overdue_buckets`);
      return {
        currency: shaped(c, "currency", currencyForm, where), notDue: bucketOf(c.not_due, `${where}.not_due`), dueToday: bucketOf(c.due_today, `${where}.due_today`),
        overdue: bucketOf(c.overdue, `${where}.overdue`), unknown: bucketOf(c.unknown, `${where}.unknown`), replaced: bucketOf(c.replaced, `${where}.replaced`),
        buckets: Object.fromEntries(dueBucketNames.filter((n) => b[n] !== undefined).map((n) => [n, bucketOf(b[n], `${where}.overdue_buckets.${n}`)])),
        count: count(c, "count", where), total: shaped(c, "total", decimalForm, where),
      };
    }),
  };
  need(d.state === "ok" ? !d.reason : !!d.reason, "due_dates.reason");
  return d;
}

export function summaryOf(body: Record<string, unknown>, asked = ""): Summary {
  need(body.schema === 1 && body.read_only === true, "envelope");
  const s: Summary = {
    period: shaped(body, "period", periodForm, "envelope"), source: oneOf(body, "period_source", periodSources, "envelope"),
    asOf: shaped(body, "as_of", timeForm, "envelope"), money: moneyOf(body.money), billRun: billRunOf(body.bill_run),
    actions: list(body.actions, "actions").map((x, i) => actionOf(x, `actions[${i}]`)), dues: duesOf(body.due_dates),
  };
  need(!asked || (s.period === asked && s.source === "query"), "envelope.period");
  need(s.billRun.period === s.period, "bill_run.period");
  need(new Set(s.actions.map((a) => a.kind)).size === s.actions.length, "actions.kind");
  return s;
}

export async function loadSummary(reader: Reader, period = ""): Promise<Summary> {
  return summaryOf(await reader.read("/settlement/summary" + (period ? "?period=" + encodeURIComponent(period) : "")), period);
}
