import { Malformed, type Money, type Reader } from "../../../calculation/pages/billing-runs/runs-api";

export type { Money, Reader };

export const dimensions = ["month", "customer", "provider"] as const;
export type Dimension = (typeof dimensions)[number];
export type Basis = "final" | "provisional";
export const providerNone = "~none";

export type MarginEntry = {
  currency: string; costBasis: string; kind: string; path: string; charge: string; cost: string; margin: string; percent: string; absent: string; percentAbsent: string;
};
export type BilledEntry = { currency: string; total: string; converted: string; notConverted: string; absent: string };
export type FxEntry = {
  source: string; currency: string; candidates: number; snapshots: string[]; truncated: boolean; sourceTotal: string; atQuoted: string; spread: string; fee: string;
  billed: string; roundingAmount: string; roundingFee: string; absent: string;
};
export type Figures = { candidates: number; margin: MarginEntry[]; billed: BilledEntry[]; fx: FxEntry[] };
export type MonthState = "final" | "provisional" | "no_bill_run" | "unavailable";
export type Month = { period: string; state: MonthState; reason: string; customers: number; waivedCustomers: number | null; waivedLive: Money[] | null };
export type Row = { cursor: string; basis: Basis; key: string; name: string; recorded: boolean; figures: Figures };
export type Report = {
  by: Dimension; from: string; to: string; asOf: string; amountBasis: string; costRule: string; months: Month[]; rows: Row[]; totals: { final: Figures; provisional: Figures };
  next: string;
};
export type Query = { from: string; to: string; by: Dimension; customer: string; provider: string; after: string };

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const decimalForm = /^-?(0|[1-9]\d*)(\.\d{1,38})?$/;
const currencyForm = /^[A-Z]{3}$/;
const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
export const validPeriod = (v: string) => periodForm.test(v);
export const validId = (v: string) => idForm.test(v);

function obj(v: unknown, where: string): Obj {
  if (!isObj(v)) throw new Malformed(where);
  return v;
}
function list(v: unknown, where: string): unknown[] {
  if (!Array.isArray(v)) throw new Malformed(where);
  return v;
}
function text(o: Obj, key: string, where: string, form?: RegExp): string {
  const v = o[key];
  if (v === undefined) return "";
  if (typeof v !== "string" || (form && v !== "" && !form.test(v))) throw new Malformed(`${where}.${key}`);
  return v;
}
function count(o: Obj, key: string, where: string): number {
  const v = o[key] ?? 0;
  if (typeof v !== "number" || !Number.isInteger(v) || v < 0) throw new Malformed(`${where}.${key}`);
  return v;
}
const money = (o: Obj, key: string, where: string) => text(o, key, where, decimalForm);

function marginOf(v: unknown, where: string): MarginEntry {
  const o = obj(v, where);
  return {
    currency: text(o, "currency", where, currencyForm), costBasis: text(o, "cost_basis", where), kind: text(o, "kind", where), path: text(o, "path", where), charge: money(o, "charge", where),
    cost: money(o, "cost", where), margin: money(o, "margin", where), percent: money(o, "margin_percent", where), absent: text(o, "absent_reason", where),
    percentAbsent: text(o, "percent_absent_reason", where),
  };
}

function billedOf(v: unknown, where: string): BilledEntry {
  const o = obj(v, where);
  return { currency: text(o, "currency", where, currencyForm), total: money(o, "total", where), converted: money(o, "converted", where), notConverted: money(o, "not_converted", where), absent: text(o, "absent_reason", where) };
}

function fxOf(v: unknown, where: string): FxEntry {
  const o = obj(v, where);
  return {
    source: text(o, "source_currency", where, currencyForm), currency: text(o, "currency", where, currencyForm), candidates: count(o, "candidates", where),
    snapshots: list(o.snapshots ?? [], `${where}.snapshots`).map((s, i) => { if (typeof s !== "string") throw new Malformed(`${where}.snapshots[${i}]`); return s; }),
    truncated: o.snapshots_truncated === true, sourceTotal: money(o, "source_total", where), atQuoted: money(o, "at_quoted", where), spread: money(o, "spread", where), fee: money(o, "fee", where),
    billed: money(o, "billed", where), roundingAmount: money(o, "rounding_amount", where), roundingFee: money(o, "rounding_fee", where), absent: text(o, "absent_reason", where),
  };
}

export function figuresOf(v: unknown, where: string): Figures {
  const o = obj(v, where);
  return {
    candidates: count(o, "candidates", where), margin: list(o.margin ?? [], `${where}.margin`).map((m, i) => marginOf(m, `${where}.margin[${i}]`)),
    billed: list(o.billed ?? [], `${where}.billed`).map((b, i) => billedOf(b, `${where}.billed[${i}]`)), fx: list(o.fx ?? [], `${where}.fx`).map((f, i) => fxOf(f, `${where}.fx[${i}]`)),
  };
}

const monthStates: readonly MonthState[] = ["final", "provisional", "no_bill_run", "unavailable"];

function monthOf(v: unknown, where: string): Month {
  const o = obj(v, where);
  const state = text(o, "state", where) as MonthState;
  if (!monthStates.includes(state)) throw new Malformed(`${where}.state`);
  const waived = o.waived_live === undefined ? null : list(o.waived_live, `${where}.waived_live`).map((m, i) => {
    const mo = obj(m, `${where}.waived_live[${i}]`);
    return { currency: text(mo, "currency", where, currencyForm), amount: money(mo, "amount", where) };
  });
  return {
    period: text(o, "period", where, periodForm), state, reason: text(o, "reason", where), customers: count(o, "customers", where),
    waivedCustomers: o.waived_customers === undefined ? null : count(o, "waived_customers", where), waivedLive: waived,
  };
}

function rowOf(v: unknown, by: Dimension, where: string): Row {
  const o = obj(v, where);
  const basis = text(o, "basis", where);
  if (basis !== "final" && basis !== "provisional") throw new Malformed(`${where}.basis`);
  const key = by === "month" ? text(o, "month", where, periodForm) : by === "customer" ? text(o, "customer", where, idForm) : text(o, "provider", where);
  return {
    cursor: text(o, "cursor", where), basis, key, name: by === "customer" ? text(o, "customer_name", where) : "", recorded: by !== "provider" || o.provider_recorded === true,
    figures: figuresOf(o.figures, `${where}.figures`),
  };
}

export function reportOf(body: Obj): Report {
  if (body.schema !== 1 || body.read_only !== true) throw new Malformed("report.schema");
  const by = text(body, "by", "report") as Dimension;
  if (!dimensions.includes(by)) throw new Malformed("report.by");
  const totals = obj(body.totals, "report.totals");
  return {
    by, from: text(body, "from", "report", periodForm), to: text(body, "to", "report", periodForm), asOf: text(body, "as_of", "report"), amountBasis: text(body, "amount_basis", "report"),
    costRule: text(body, "cost_rule", "report"), months: list(body.months, "report.months").map((m, i) => monthOf(m, `months[${i}]`)),
    rows: list(body.rows, "report.rows").map((r, i) => rowOf(r, by, `rows[${i}]`)), totals: { final: figuresOf(totals.final, "totals.final"), provisional: figuresOf(totals.provisional, "totals.provisional") },
    next: text(body, "next", "report"),
  };
}

export function reportPath(q: Query): string {
  const p = new URLSearchParams({ from: q.from, to: q.to, by: q.by });
  if (q.customer) p.set("customer", q.customer);
  if (q.provider) p.set("provider", q.provider);
  if (q.after) p.set("after", q.after);
  return `/reports/margin?${p}`;
}

export const maxPages = 10;

export async function loadReport(reader: Reader, q: Query): Promise<Report & { partial: boolean }> {
  const first = reportOf(await reader.read(reportPath(q)));
  const rows = [...first.rows];
  let last = first;
  let pages = 1;
  while (last.next && pages < maxPages) {
    last = reportOf(await reader.read(reportPath({ ...q, after: last.next })));
    rows.push(...last.rows);
    pages++;
  }
  return { ...last, rows, partial: !!last.next };
}
