import { operationsQuery } from "../../../../shared/scope-query";
import type { AmountInput } from "../../../../shared/amount/amount-model";
import { currencyDigits, grouped, moneyIsRounded, roundHalfEven } from "../../../calculation/pages/billing-runs/runs-model";
import { providerNone, validId, validPeriod, type Basis, type Dimension, type BilledEntry, type Figures, type FxEntry, type MarginEntry, type Month, type Query, type Report, type Row } from "./api";
import type { Key } from "./copy";

export const tabs: readonly Dimension[] = ["month", "customer", "provider"];
export const tabKeys: Record<Dimension, Key> = { month: "tabMonth", customer: "tabCustomer", provider: "tabProvider" };
export type Legacy = "" | "later" | "terms" | "recognition";

export function tabOf(view: string): Dimension {
  return view === "customer" || view === "provider" ? view : "month";
}

export function legacyOf(view: string): Legacy {
  if (view === "payment-terms") return "terms";
  if (view === "recognition") return "recognition";
  if (view === "comparison" || view === "views" || view === "exports") return "later";
  return "";
}

export function shiftMonth(period: string, by: number): string {
  const [y, m] = period.split("-").map(Number);
  const index = y * 12 + (m - 1) + by;
  return `${String(Math.floor(index / 12)).padStart(4, "0")}-${String((index % 12) + 1).padStart(2, "0")}`;
}

export const monthsBetween = (from: string, to: string) => {
  const [fy, fm] = from.split("-").map(Number);
  const [ty, tm] = to.split("-").map(Number);
  return (ty * 12 + tm) - (fy * 12 + fm) + 1;
};

export const maxMonths = 12;
export const defaultMonths = 6;

export function currentMonth(now: Date): string {
  return `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, "0")}`;
}

export type Scope = { query: Query; shortened: boolean };

export function scopeOf(params: URLSearchParams, newest: string): Scope {
  const rawTo = params.get("to") ?? "";
  const to = validPeriod(rawTo) ? rawTo : newest;
  const rawFrom = params.get("from") ?? "";
  let from = validPeriod(rawFrom) && rawFrom <= to ? rawFrom : shiftMonth(to, -(defaultMonths - 1));
  let shortened = false;
  if (monthsBetween(from, to) > maxMonths) {
    from = shiftMonth(to, -(maxMonths - 1));
    shortened = true;
  }
  const customer = params.get("customer") ?? "";
  const provider = params.get("provider") ?? "";
  return {
    query: { from, to, by: tabOf(params.get("view") ?? ""), customer: validId(customer) ? customer : "", provider: provider === providerNone || validId(provider) ? provider : "", after: "" },
    shortened,
  };
}

export function reportHref(params: URLSearchParams, changes: Record<string, string | null>): string {
  const next = new URLSearchParams(params);
  for (const [k, v] of Object.entries(changes)) {
    if (v === null || v === "") next.delete(k);
    else next.set(k, v);
  }
  next.delete("row");
  if ("row" in changes && changes.row) next.set("row", changes.row);
  const q = next.toString();
  return `#/reports${q ? "?" + q : ""}`;
}

function carried(params: URLSearchParams, extra: Record<string, string> = {}): string {
  const next = operationsQuery(params);
  for (const k of ["lang", "service"]) {
    const v = params.get(k);
    if (v !== null) next.set(k, v);
  }
  for (const [k, v] of Object.entries(extra)) next.set(k, v);
  const q = next.toString();
  return q ? "?" + q : "";
}

export const billRunsHref = (params: URLSearchParams) => `#/billing-runs${carried(params)}`;
export function billRunHref(period: string, params: URLSearchParams) {
  if (!period) return billRunsHref(params);
  const customer = params.get("customer") ?? "";
  return `#/billing-runs/${encodeURIComponent(period)}${carried(params, validId(customer) ? { customer } : {})}`;
}
export const fxRecordsHref = (params: URLSearchParams) => `#/exchange-rates${carried(params, { view: "records", fx: "charges" })}`;
export const homeHref = (params: URLSearchParams) => `#/home${carried(params)}`;

export const chargeKey = (kind: string): Key => (kind === "chargeback" ? "colChargeBack" : "colChargeSale");

export function marginShown(sets: readonly Figures[]): boolean {
  return sets.some((f) => f.margin.some((m) => m.margin !== ""));
}

export const isZero = (amount: string) => /^-?0(\.0+)?$/.test(amount);

export type FxLine =
  | { kind: "pair"; entry: FxEntry }
  | { kind: "unconverted"; currency: string; amount: string }
  | { kind: "billed-absent"; currency: string; absent: string };

export function fxLines(f: Figures): FxLine[] {
  const out: FxLine[] = f.fx.map((entry) => ({ kind: "pair", entry }));
  for (const b of f.billed) {
    if (b.absent) out.push({ kind: "billed-absent", currency: b.currency, absent: b.absent });
    else if (!isZero(b.notConverted)) out.push({ kind: "unconverted", currency: b.currency, amount: b.notConverted });
  }
  return out;
}

export type MonthLine = { month: Month; final: Row | null; provisional: Row | null };

export function monthLines(report: Report): MonthLine[] {
  return report.months.map((month) => ({
    month,
    final: report.rows.find((r) => r.key === month.period && r.basis === "final") ?? null,
    provisional: report.rows.find((r) => r.key === month.period && r.basis === "provisional") ?? null,
  }));
}

export const marginReasonKey: Record<string, Key> = {
  issuance_path_unknown: "reasonPath",
  not_a_sale: "reasonNotSale",
  not_resale: "reasonNotResale",
  different_currencies_no_recorded_conversion: "reasonCurrencies",
};

export const notApplicable = (absent: string) => absent === "not_a_sale" || absent === "not_resale";

export const fxReasonKey: Record<string, Key> = {
  spread_not_recorded: "reasonSpread",
  fx_record_inconsistent: "reasonFx",
  billed_record_inconsistent: "reasonBilled",
  billing_currency_not_recorded: "reasonNoCurrency",
};

export const monthReasonKey = (m: Month): Key | "" =>
  m.state === "no_bill_run" ? "noBillRun" : m.state === "unavailable" ? (m.reason === "close_record_inconsistent" ? "closeMismatch" : "notRetained") : "";

const costBases = ["billed", "effective", "list", "contracted"] as const;
type CostBasis = (typeof costBases)[number];
export const knownBasis = (basis: string): basis is CostBasis => (costBases as readonly string[]).includes(basis);

export function amountInput(amount: string, currency: string, basis: Basis, role: "sale" | "cost", costBasis = ""): AmountInput {
  const rounded = moneyIsRounded(amount, currency);
  const display = grouped(roundHalfEven(amount, currencyDigits(currency)));
  const value = isZero(amount) ? { kind: "verified-zero" as const, display, basis: "recorded" } : { kind: "decimal" as const, display, rounded };
  const exact = rounded ? { exactPermitted: true as const, exact: amount } : { exactPermitted: false as const };
  if (role === "cost") {
    const meaning = basis === "final" ? "provider-final" : "provider-provisional";
    return { meaning, costBasis: knownBasis(costBasis) ? costBasis : undefined, currency, value, ...exact };
  }
  return basis === "final" ? { meaning: "sales-final", currency, value, ...exact } : { currency, value, ...exact };
}

export type TotalsLine = { currency: string; margin: MarginEntry | null; billed: BilledEntry | null };

export function totalsLines(f: Figures): TotalsLine[] {
  const out: TotalsLine[] = [];
  const used = new Set<string>();
  for (const m of f.margin) {
    const billed = used.has(m.currency) ? null : (f.billed.find((b) => b.currency === m.currency) ?? null);
    used.add(m.currency);
    out.push({ currency: m.currency, margin: m, billed });
  }
  for (const b of f.billed) if (!used.has(b.currency)) out.push({ currency: b.currency, margin: null, billed: b });
  return out;
}

export const monthWord = (m: Month): Key => (m.state === "final" ? "final" : m.state === "provisional" ? "provisional" : m.state === "no_bill_run" ? "noBillRunWord" : "unavailableWord");

export const drillTabs = (by: Dimension): Dimension[] => tabs.filter((t) => t !== by);

export function drillHref(params: URLSearchParams, row: Row, by: Dimension, target: Dimension): string {
  const changes: Record<string, string | null> = { view: target };
  if (by === "month") Object.assign(changes, { from: row.key, to: row.key });
  if (by === "customer") changes.customer = row.key;
  if (by === "provider") changes.provider = row.recorded ? row.key : providerNone;
  return reportHref(params, changes);
}


