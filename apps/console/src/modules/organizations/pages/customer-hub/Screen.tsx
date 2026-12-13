import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useOperatingMode } from "../../../../service/context";
import { useWide } from "../../../issuance/pages/approval-inbox/use-wide";
import type { Reader } from "./hub-api";
import { validId } from "./hub-api";
import { addCustomerHref, listHref } from "./hub-model";
import { t, tm } from "./hub-copy";
import { DetailPage, DetailProblem, type DetailPhase } from "./Detail";
import { ListView, type ListPhase } from "./List";
import type { Tab } from "./hub-model";
import "./hub.css";

export const items = [
  "O04:action:add-customer", "O04:scope:period", "O04:scope:period-source", "O04:scope:search", "O04:scope:type", "O04:scope:refresh",
  "O04:list:name", "O04:list:type", "O04:list:accounts", "O04:list:charge", "O04:list:change", "O04:list:status", "O04:list:inquiries-note", "O04:list:order", "O04:list:next",
  "O04:list:paging", "O04:list:split", "O04:list:stacked", "O04:detail:back", "O04:detail:header", "O04:detail:tabs", "O04:summary:money", "O04:summary:next",
  "O04:summary:run", "O04:summary:contract", "O04:summary:pricing", "O04:accounts:table", "O04:charges:table", "O04:approvals:table", "O04:invoices:interim",
  "O04:inquiries:interim", "O04:anchor:panel-keys", "O04:state:loading", "O04:state:empty", "O04:state:missing", "O04:state:failed", "O04:state:denied", "O04:state:withheld",
];

const narrowQuery = "(max-width: 767px)";
function useNarrow(): boolean {
  return useSyncExternalStore(
    (callback) => {
      if (typeof window === "undefined" || !window.matchMedia) return () => undefined;
      const list = window.matchMedia(narrowQuery);
      list.addEventListener("change", callback);
      return () => list.removeEventListener("change", callback);
    },
    () => (typeof window !== "undefined" && !!window.matchMedia ? window.matchMedia(narrowQuery).matches : false),
    () => false,
  );
}

export default function Screen({ locale: l, params, objectId, onState, onDirty }: {
  locale: Locale; params: URLSearchParams; objectId?: string; onState: (s: string, i: string[]) => void; onDirty: (d: boolean) => void;
}) {
  const mode = useOperatingMode().profile;
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const wide = useWide();
  const narrow = useNarrow();
  useEffect(() => onDirty(false), [onDirty]);
  const report = useCallback((state: Record<string, unknown>) => onState(JSON.stringify({ screen: "O04", read: "customers", wide, narrow, ...state }), items), [onState, wide, narrow]);
  const onList = useCallback((p: ListPhase) => report({
    route: "list", status: p.kind === "problem" ? p.problem.kind : p.kind, period: p.kind === "loaded" ? p.page.period : null, source: p.kind === "loaded" ? p.page.source : null,
    rows: p.kind === "loaded" ? p.rows.map((r) => [r.id, r.status, r.next?.code ?? null]) : [], next: p.kind === "loaded" ? !!p.next : false, row: params.get("row"),
  }), [report, params]);
  const onDetail = useCallback((p: DetailPhase, tab: Tab) => report({
    route: "detail", customer: objectId ?? "", tab, view: params.get("view"), status: p.kind === "problem" ? p.problem.kind : p.kind,
    omitted: p.kind === "loaded" ? p.detail.omitted : [], period: p.kind === "loaded" ? p.detail.period : null,
  }), [report, objectId, params]);
  const detail = objectId !== undefined;
  return (
    <section className="o04-screen" data-layout="containers" data-o04-route={detail ? "detail" : "list"} aria-label={tm(l, "pageLabel", mode)}>
      {!detail && (
        <div className="o04-top">
          <a className="button o04-add" data-variant="primary" href={addCustomerHref(params)}>{tm(l, "addCustomer", mode)}</a>
        </div>
      )}
      {!detail ? (
        <ListView l={l} reader={reader} query={params} width={wide ? "wide" : narrow ? "narrow" : "mid"} onPhase={onList} />
      ) : validId(objectId) ? (
        <DetailPage key={objectId} l={l} reader={reader} id={objectId} query={params} narrow={narrow} onPhase={onDetail} />
      ) : (
        <>
          <p className="o04-back"><a href={listHref(params, { row: null, view: null })}>{tm(l, "back", mode)}</a></p>
          <DetailProblem l={l} problem={{ kind: "missing" }} query={params} onRetry={() => undefined} />
        </>
      )}
    </section>
  );
}
