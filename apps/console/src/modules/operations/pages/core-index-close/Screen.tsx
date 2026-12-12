import { useCallback, useMemo } from "react";
import type { ScreenProps } from "../../../../shared/types";
import { useLocation } from "../../../../shared/navigation";
import { useAdminClient } from "../../../../service/context";
import type { Reader } from "./api";
import { selectionOf } from "./model";
import { c } from "./copy";
import { Fill } from "./Parts";
import { CycleList } from "./CycleList";
import { CycleView } from "./CycleView";
import "./closing.css";

export const items = [
  "U02:list:months", "U02:list:close", "U02:section:policy", "U02:cycle:header", "U02:cycle:close", "U02:cycle:steps", "U02:cycle:customers",
  "U02:link:bill-run", "U02:state:loading", "U02:state:empty", "U02:state:missing", "U02:state:failed", "U02:state:denied",
];

export default function Screen({ locale: l, onState }: ScreenProps) {
  const hash = useLocation();
  const query = useMemo(() => new URLSearchParams(hash.split("?")[1] ?? ""), [hash]);
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const selection = selectionOf(query);
  const review = useCallback((state: string) => onState(JSON.stringify({ screen: "U02", review: JSON.parse(state) }), items), [onState]);
  const billRuns = <a href={"#/billing-runs" + (query.get("lang") ? "?lang=" + encodeURIComponent(query.get("lang")!) : "")}>{c.billRuns(l)}</a>;
  return (
    <section className="u02-screen" data-layout="containers" data-u02-route={selection.kind} aria-label={c.pageLabel(l)}>
      <div className="u02-head">
        <p className="u02-rights"><Fill text={c.rights(l)} values={{ link: billRuns }} /></p>
        <p className="u02-muted">{c.unavailable(l)}</p>
      </div>
      {selection.kind === "unknown" && <p className="u02-notice" role="status">{c.unknownCycle(l)}</p>}
      {selection.kind === "cycle" ? (
        <CycleView key={selection.id} l={l} reader={reader} id={selection.id} query={query} onReview={review} />
      ) : (
        <CycleList l={l} reader={reader} query={query} onReview={review} />
      )}
    </section>
  );
}
