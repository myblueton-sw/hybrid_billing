export function canonicalScope(query: URLSearchParams, screen: string) {
  const result = new URLSearchParams(query);
  const periodKey =
    screen === "U01"
      ? "overview-period"
      : screen === "U02"
        ? "close-period"
        : null;
  if (periodKey) {
    if (!result.has("period") && result.has(periodKey))
      result.set("period", result.get(periodKey)!);
    result.delete(periodKey);
  }
  if (screen === "U01") {
    if (!result.has("ccy") && result.has("ov-currency"))
      result.set("ccy", result.get("ov-currency")!);
    result.delete("ov-currency");
  }
  return result;
}

export function operationsQuery(source: URLSearchParams) {
  const result = new URLSearchParams();
  if (source.get("practice") !== "1") return result;
  result.set("practice", "1");
  const profile = source.get("portfolio") ?? "";
  const month = source.get("returnMonth") ?? "";
  if (["msp", "single_enterprise", "group", "personal"].includes(profile)) result.set("portfolio", profile);
  if (["2025-11", "2025-12", "2026-01", "2026-02"].includes(month)) result.set("returnMonth", month);
  return result;
}

export function operationsSuffix(source: URLSearchParams) {
  const context = operationsQuery(source).toString();
  return context ? "&" + context : "";
}
