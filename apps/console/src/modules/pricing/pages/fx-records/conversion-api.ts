import type { Reader } from "./api";

type Raw = Record<string, unknown>;

const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : "");
const num = (v: unknown): number => (typeof v === "number" && Number.isFinite(v) ? v : 0);
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const decimal = (v: unknown): string => (typeof v === "string" && /^-?\d+(\.\d+)?$/.test(v) ? v : "");

export type ConvertedCharge = {
  id: string; customer: string; from: string; to: string;
  rated: string; ratedCurrency: string; billed: string; billedCurrency: string; snapshot: string;
};
export type ChargeList = { converted: ConvertedCharge[]; unconverted: number };

export type RecordedRate = { policy: string; version: number; dateUsed: string; quotedRate: string; salesRate: string; fee: string; unit: number; quantum: string; amountMode: string };
export type RecordedFx = {
  snapshot: string; use: string; sourceCurrency: string; sourceTotal: string; currency: string;
  amounts: string; amountOnce: string; amountDifference: string; fees: string; feeOnce: string; feeDifference: string; total: string; rate: RecordedRate | null;
};
export type Explained = { state: "recorded"; fx: RecordedFx } | { state: "not_converted" } | { state: "not_listed" };

export function convertedOf(v: unknown): ConvertedCharge | null {
  const r = obj(v);
  const billed = decimal(r.converted_total), billedCurrency = str(r.converted_currency), snapshot = str(r.fx_snapshot);
  if (!str(r.id) || !billed || !billedCurrency || !snapshot) return null;
  return {
    id: str(r.id), customer: str(r.customer), from: str(r.from), to: str(r.to),
    rated: decimal(r.rating_total), ratedCurrency: str(r.currency), billed, billedCurrency, snapshot,
  };
}

export function chargeListOf(body: Raw): ChargeList {
  const rows = list(body.records);
  const converted = rows.map(convertedOf).filter((c): c is ConvertedCharge => c !== null);
  return { converted, unconverted: rows.length - converted.length };
}

function rateOf(v: unknown): RecordedRate | null {
  if (!v || typeof v !== "object") return null;
  const r = obj(v);
  return {
    policy: str(r.policy), version: num(r.version), dateUsed: str(r.date_used) || str(r.month) || str(r.date), quotedRate: str(r.quoted_rate), salesRate: str(r.sales_rate),
    fee: str(r.fee), unit: num(r.unit), quantum: str(r.quantum), amountMode: str(r.amount_mode),
  };
}

export function recordedFxOf(v: unknown): RecordedFx | null {
  if (!v || typeof v !== "object") return null;
  const x = obj(v);
  const fx: RecordedFx = {
    snapshot: str(x.snapshot), use: str(x.use), sourceCurrency: str(x.source_currency), sourceTotal: decimal(x.source_total), currency: str(x.currency),
    amounts: decimal(x.amounts), amountOnce: decimal(x.amount_once), amountDifference: decimal(x.amount_difference),
    fees: decimal(x.fees), feeOnce: decimal(x.fee_once), feeDifference: decimal(x.fee_difference), total: decimal(x.total), rate: rateOf(x.rate),
  };
  return fx.currency && fx.total ? fx : null;
}

export function explainedOf(body: Raw, candidate: string): Explained {
  const layer = list(body.layers).map(obj).find((x) => str(x.candidate) === candidate);
  if (!layer) return { state: "not_listed" };
  const fx = recordedFxOf(layer.fx);
  return fx ? { state: "recorded", fx } : { state: "not_converted" };
}

export const periodOf = (date: string) => (/^\d{4}-\d{2}-\d{2}$/.test(date) ? date.slice(0, 7) : "");

export function conversionReads(api: Reader) {
  const seg = (s: string) => encodeURIComponent(s);
  return {
    charges: async (): Promise<ChargeList> => chargeListOf(await api.read("/charge-candidates")),
    explained: async (period: string, contract: string, candidate: string): Promise<Explained> =>
      explainedOf(await api.read(`/bill-runs/${seg(period)}/customers/${seg(contract)}`), candidate),
  };
}
export type ConversionReads = ReturnType<typeof conversionReads>;
