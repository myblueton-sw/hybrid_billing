import type { AmountInput } from "../amount/amount-model";
import { ranges } from "./copy";

export type Range = keyof typeof ranges;

export type TotalLine = { currency: string; amount: AmountInput };

export type RangeTotal =
  | { range: Range; state: "ready"; revision: string; audience: string; rows: number; lines: readonly TotalLine[] }
  | { range: Range; state: "waiting"; revision?: string; audience?: string };

export type Problem = "duplicate-currency" | "currency-mismatch" | "missing-currency" | "repeated-range";

export type RangeView = { total: RangeTotal; problems: Problem[]; lines: readonly TotalLine[] };

export type TotalsView = { ranges: RangeView[]; separated: boolean };

export function totalsView(totals: readonly RangeTotal[]): TotalsView {
  const count = new Map<string, number>();
  for (const t of totals) count.set(t.range, (count.get(t.range) ?? 0) + 1);
  const views = totals.map((total): RangeView => {
    const problems: Problem[] = (count.get(total.range) ?? 0) > 1 ? ["repeated-range"] : [];
    if (total.state === "waiting") return { total, problems, lines: [] };
    const seen = new Set<string>();
    for (const line of total.lines) {
      const code = line.currency.trim().toUpperCase();
      if (!code) problems.push("missing-currency");
      if (seen.has(code)) problems.push("duplicate-currency");
      seen.add(code);
      if (line.amount.currency !== undefined && line.amount.currency.trim().toUpperCase() !== code) problems.push("currency-mismatch");
    }
    const unique = [...new Set(problems)];
    return { total, problems: unique, lines: unique.length ? [] : total.lines };
  });
  const bases = new Set(views.filter((v) => v.total.state === "ready" && !v.problems.includes("repeated-range")).map((v) => v.total.state === "ready" ? `${v.total.revision}\u0000${v.total.audience}` : ""));
  return { ranges: views, separated: bases.size > 1 };
}
