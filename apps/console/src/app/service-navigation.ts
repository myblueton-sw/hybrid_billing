import { canonicalScope } from "../shared/scope-query";
export function serviceQuery(query: URLSearchParams, screen: string) {
  const source = canonicalScope(query, screen),
    next = new URLSearchParams();
  for (const key of [
    "lang",
    "mode",
    "scope",
    "period",
    "le",
    "ccy",
    "service",
    "review",
  ]) {
    const value = source.get(key);
    if (value !== null) next.set(key, value);
  }
  return next;
}

export function billingContext(source: string, target: string, query: URLSearchParams, objectId?: string) {
  const fromRun = source === "B08" && (target === "S06" || target === "U02");
  const toRun = target === "B08" && ["S06","U02","O03","B04","B08"].includes(source);
  const changes: Record<string, string> = {};
  if (!fromRun && !toRun) return { suffix: "", changes };
  const period = fromRun ? objectId : query.get("bill-month");
  if (!period || !/^\d{4}-(0[1-9]|1[0-2])$/.test(period)) return { suffix: "", changes };
  const row = query.get(fromRun ? "row" : "bill-contract");
  if (toRun && (source==="O03" || source==="B04") && row !== query.get("contract")) return {suffix:"", changes};
  if (fromRun) changes["bill-month"] = period;
  if (row && /^[A-Za-z0-9._:-]{1,128}$/.test(row)) changes[fromRun ? "bill-contract" : "row"] = row;
  return { suffix: toRun ? "/" + period : "", changes };
}
