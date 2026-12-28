import { useEffect, useRef, useState } from "react";
import { useService } from "../../../../service/context";
import { useLocation } from "../../../../shared/navigation";
import { loadExplorer, type AWSMonth } from "./aws";
import { ServiceError, type Basis, type OverviewData } from "../../collected-focus/api";
import { focusQuery, queryKeys } from "../../collected-focus/query";

export type ExplorerRead = { key: string; aws?: AWSMonth[]; data?: OverviewData; error?: string };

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
  const service = useService();
  const session = service?.session;
  const live = !!service?.ownerCosts;
  const query = live ? new URLSearchParams() : focusQuery(params);
  const key = live ? "aws" : query.toString();
  const csrf = live ? session?.csrf : undefined;
  const generation = useRef(0);
  const [retry, setRetry] = useState(0);
  const [state, setState] = useState<ExplorerRead>({ key });
  useEffect(() => {
    const controller = new AbortController();
    const current = ++generation.current;
    setState({ key });
    loadExplorer(new URLSearchParams(live ? "" : key), controller.signal, csrf)
      .then((data) => {
        if (!controller.signal.aborted && current === generation.current) setState({ key, ...data });
      })
      .catch((e) => {
        if (!controller.signal.aborted && current === generation.current)
          setState({ key, error: e instanceof ServiceError ? e.code : "service_unavailable" });
      });
    return () => controller.abort();
  }, [key, live, csrf, retry]);
  useEffect(() => {
    if (!live) return;
    const clear = () => { generation.current++; setState({ key }); };
    const recheck = () => { clear(); if (!document.hidden) setRetry(n => n+1); };
    const channel = typeof BroadcastChannel !== "undefined" ? new BroadcastChannel("hb-console-session") : null;
    if (channel) channel.onmessage = recheck;
    document.addEventListener("visibilitychange", recheck);
    const timer = window.setInterval(recheck, 60000);
    return () => { channel?.close(); document.removeEventListener("visibilitychange", recheck); window.clearInterval(timer); };
  }, [key, live]);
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
    endSession:service?.endSession, live, params, query, key, data, aws:state.key===key?state.aws:undefined, error, basis, change, refresh,
    reset: () => { location.hash = clearedHash(location.hash); },
    currency: chartCurrencyOf(data, params.get("focus-currency")),
  };
}

export type ExplorerScope = ReturnType<typeof useExplorerScope>;
