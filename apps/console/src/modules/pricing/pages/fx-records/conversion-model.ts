import type { Entry } from "./api";
import type { ConvertedCharge, RecordedFx } from "./conversion-api";

export type Total = { part: "rated" | "billed"; amount: string; currency: string };

export const totalsOf = (c: ConvertedCharge): [Total, Total] => [
  { part: "rated", amount: c.rated, currency: c.ratedCurrency },
  { part: "billed", amount: c.billed, currency: c.billedCurrency },
];

export type Figure = { amount: string; currency: string };
export type Components = {
  spread: { quoted: string; sales: string; spread: string; unit: number; from: string; to: string } | null;
  fee: { rate: string; total: Figure | null };
  rounding: { mode: string; quantum: string; amounts: Figure | null; fees: Figure | null };
};

const figure = (amount: string | undefined, currency: string): Figure | null => (amount ? { amount, currency } : null);

export function componentsOf(c: ConvertedCharge, entry: Entry | null, fx: RecordedFx | null): Components {
  const rate = fx?.rate ?? null, currency = fx?.currency || c.billedCurrency;
  const quoted = entry?.quotedRate || rate?.quotedRate || "", sales = entry?.salesRate || rate?.salesRate || "";
  return {
    spread: quoted && sales ? { quoted, sales, spread: entry?.spread ?? "", unit: entry?.unit || rate?.unit || 1, from: c.ratedCurrency, to: c.billedCurrency } : null,
    fee: { rate: entry?.fee || rate?.fee || "", total: figure(fx?.fees, currency) },
    rounding: { mode: entry?.amountMode || rate?.amountMode || "", quantum: entry?.quantum || rate?.quantum || "", amounts: figure(fx?.amountDifference, currency), fees: figure(fx?.feeDifference, currency) },
  };
}

export const fxReasons = ["source_currency_mixed", "fx_snapshot_not_released", "fx_snapshot_ambiguous", "fx_line_held", "unapproved_feed_rate"] as const;
export type FxReason = (typeof fxReasons)[number];
export const shownCode = (r: FxReason) => (r === "fx_snapshot_not_released" ? "evidence_stale" : r);

export const pageSize = 50;
export const shownOf = (total: number, pages: number) => Math.min(total, pages * pageSize);
