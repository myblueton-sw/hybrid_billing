import { operationsQuery } from "../../../shared/scope-query";
export const queryKeys = [
  "period",
  "provider",
  "account",
  "basis",
  "q",
  "after",
  "account_after",
  "snapshot",
] as const;
export function focusQuery(params: URLSearchParams) {
  const q = new URLSearchParams();
  for (const k of queryKeys)
    if (params.has(`focus-${k}`))
      q.set(
        k,
        k === "q"
          ? params.get(`focus-${k}`)!.trim()
          : params.get(`focus-${k}`)!,
      );
  return q;
}
export function focusHref(
  path: "/home" | "/source-data",
  params: URLSearchParams,
  snapshot?: string,
) {
  const next = operationsQuery(params);
  next.set("lang", params.get("lang") ?? "en");
  for (const [k, v] of focusQuery(params))
    if (!["after", "account_after"].includes(k)) next.set(`focus-${k}`, v);
  if (snapshot) next.set("focus-snapshot", snapshot);
  if (path === "/source-data") next.set("view", "rows");
  return `#${path}?${next}`;
}
function withView(href: string, view: string, extra: Record<string, string> = {}) {
  const [path, query] = href.split("?");
  const next = new URLSearchParams(query);
  next.set("view", view);
  for (const [k, v] of Object.entries(extra)) next.set(k, v);
  return `${path}?${next}`;
}
export function explorerHref(params: URLSearchParams) {
  return withView(focusHref("/source-data", params), "overview");
}
export function collectedRowsHref(params: URLSearchParams, snapshot?: string) {
  return withView(focusHref("/source-data", params, snapshot), "rows", { source: "collected" });
}

export function clearFocusFilters(params: URLSearchParams) {
  const next = new URLSearchParams(params);
  for (const key of queryKeys) {
    if (key !== "basis") next.delete("focus-" + key);
  }
  return next;
}


export function uniqueBillingAccount(
  accounts: readonly { id: string; provider: string; billing_account: string }[],
  provider: string, billing: string, matches: number,
) {
  if (accounts.length !== matches || !provider || !billing) return "";
  const exact = accounts.filter(a => a.provider === provider && a.billing_account === billing);
  return exact.length === 1 ? exact[0].id : "";
}
