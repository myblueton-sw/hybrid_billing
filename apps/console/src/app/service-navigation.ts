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
  for(const key of ["practice","exercise"])if(source.get(key)==="1") next.set(key,"1");
  if (next.has("practice") || next.has("exercise")) {
    const profile = source.get("portfolio") ?? "";
    const previous = source.get("returnMonth") ?? "";
    if (["msp", "single_enterprise", "group", "personal"].includes(profile)) next.set("portfolio", profile);
    if (["2025-11", "2025-12", "2026-01", "2026-02"].includes(previous)) next.set("returnMonth", previous);
  }
  const month=source.get("cycle-month")
  if (month && ["2025-11","2025-12","2026-01","2026-02"].includes(month)) next.set("cycle-month",month);
  if(next.has("practice") && next.get("portfolio")==="msp"){
    if(month && next.has("cycle-month"))next.set("returnMonth",month);
    for(const k of ["account","provider","customer","business"])if(source.get(k)) next.set(k,source.get(k)!);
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

export function collectionScope(query: URLSearchParams, path: string): Record<string,string> {
  if (query.get("schedule") !== "1" || !["/onboarding", "/source-data", "/billing-runs"].includes(path)) return {};
  const result: Record<string,string> = { schedule: "1" };
  for (const key of ["connection", "window", "billingMonth", "currency"]) {
    const value = query.get(key);
    if (key === "billingMonth" && value === "") result[key] = "unknown";
    else if (value) result[key] = value;
  }
  return result;
}
