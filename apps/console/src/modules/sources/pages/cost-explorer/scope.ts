import { useEffect, useRef, useState } from "react";
import { useLocation } from "../../../../shared/navigation";
import { loadOverview, ServiceError, type Basis, type OverviewData } from "../../collected-focus/api";
import { focusQuery, queryKeys } from "../../collected-focus/query";

export type ExplorerRead = { key: string; data?: OverviewData; error?: string };

export function nextHash(hash: string, values: Record<string, string>, continuation: boolean): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const next = new URLSearchParams(query);
  if (!continuation) for (const name of ["after", "account_after", "snapshot"]) next.delete(`focus-${name}`);
  for (const [name, value] of Object.entries(values)) value ? next.set(`focus-${name}`, value) : next.delete(`focus-${name}`);
  return `#${path}?${next}`;
}

export function clearedHash(hash: string): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const next = new URLSearchParams(query);
  for (const k of [...queryKeys, "currency"]) next.delete(`focus-${k}`);
  return `#${path}?${next}`;
}

export function chartCurrencyOf(data: OverviewData | undefined, requested: string | null): string {
  const listed = data?.options.currencies ?? [];
  if (requested && listed.includes(requested)) return requested;
  return listed.includes("USD") ? "USD" : (listed[0] ?? "USD");
}

export function useExplorerScope() {
  const hash = useLocation();
  const params = new URLSearchParams(hash.split("?")[1]);
  const query = focusQuery(params);
  const key = query.toString();
  const generation = useRef(0);
  const [retry, setRetry] = useState(0);
  const [state, setState] = useState<ExplorerRead>({ key });
  useEffect(() => {
    const controller = new AbortController();
    const current = ++generation.current;
    setState({ key });
    loadOverview(new URLSearchParams(key), controller.signal)
      .then((data) => {
        if (!controller.signal.aborted && current === generation.current) setState({ key, data });
      })
      .catch((e) => {
        if (!controller.signal.aborted && current === generation.current)
          setState({ key, error: e instanceof ServiceError ? e.code : "service_unavailable" });
      });
    return () => controller.abort();
  }, [key, retry]);
  const data = state.key === key ? state.data : undefined;
  const error = state.key === key ? state.error : undefined;
  const basis: Basis = data?.selection.basis ?? (query.get("basis") === "effective_cost" ? "effective_cost" : "billed_cost");
  const change = (values: Record<string, string>, continuation = false) => {
    location.hash = nextHash(location.hash, values, continuation);
  };
  const refresh = () => {
    if (query.has("snapshot") || query.has("after") || query.has("account_after")) change({});
    else {
      setState({ key });
      setRetry((n) => n + 1);
    }
  };
  return {
    params, query, key, data, error, basis, change, refresh,
    reset: () => { location.hash = clearedHash(location.hash); },
    currency: chartCurrencyOf(data, params.get("focus-currency")),
  };
}

export type ExplorerScope = ReturnType<typeof useExplorerScope>;
