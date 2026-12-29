import { billedScope, coefficient, type FocusQuery } from "../shared/focus-query";
import type { View } from "./portfolio-model";

function cents(sum: string) {
  const value = coefficient(sum);
  const scale = 10n ** 16n;
  const result = Number(value / scale);
  if (!Number.isSafeInteger(result) || value % scale) throw Error("precision");
  return result;
}

export function portfolioQuery(data: View & { focusQuery: FocusQuery }) {
  const q = data.focusQuery;
  const part = billedScope(q, "allocated", data.AccountCount, "USD", data.Month);
  const cost = part ? cents(part.sum!) : 0;
  if ((data.Detail ?? data.Summary).Cost !== cost) throw Error("cost");
  const groups = new Map(part?.groups.map(g => [g.key[0], cents(g.sum!)]));
  for (const row of data.Providers ?? []) {
    if ((groups.get(row.ID) ?? 0) !== row.Cost) throw Error("provider");
    groups.delete(row.ID);
  }
  if ([...groups.values()].some(v => v !== 0)) throw Error("provider");
  const trend = new Map(q.trend?.map(b => [b.start, cents(b.sum!)]));
  if (trend.size !== (q.trend?.length ?? 0)) throw Error("period");
  data.Analysis.History = data.Analysis.History.map(point => {
    const value = trend.get(point.Month) ?? 0;
    trend.delete(point.Month);
    if (value !== point.Cost) throw Error("period");
    return { ...point, Cost: value };
  });
  if (trend.size || data.Analysis.History.at(-1)?.Cost !== cost) throw Error("period");
  return data;
}
