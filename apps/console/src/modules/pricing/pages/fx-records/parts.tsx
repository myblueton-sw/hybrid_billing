import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { o } from "../../../organizations/pages/organizations/live-copy";
import { countOf } from "../../../organizations/pages/organizations/live-model";
import { countText, MoreBar } from "../../../organizations/pages/organizations/filters";
import type { Pager } from "../../../organizations/pages/organizations/use-pages";
import { f } from "./copy";
import { problemOf } from "./model";
import { Button } from "../../../../shared/controls/Button";

export const Ltr = ({ children }: { children: string }) => <bdi dir="ltr" className="cell-id">{children}</bdi>;

export function ProblemText({ l, error, onRetry }: { l: Locale; error: unknown; onRetry?: () => void }) {
  const code = error && typeof error === "object" && "code" in error ? String((error as { code: unknown }).code) : "";
  return (
    <div className="live-error" role="alert">
      <p>{f.problem(l, problemOf(error))}</p>
      {code && <p className="live-meta"><Ltr>{code}</Ltr></p>}
      {onRetry && <Button type="button" onClick={onRetry}>{o.tryAgain(l)}</Button>}
    </div>
  );
}

export type Col = { label: string; num?: boolean; col?: "amount" | "date" | "state" | "count"; ltr?: boolean };

export function Table({ cols, children }: { cols: Col[]; children: ReactNode }) {
  return (
    <div className="table-wrap">
      <table className="data-table row-list fx-table">
        <colgroup>{cols.map((c, i) => <col key={i} className={c.col ? `col-${c.col}` : undefined} />)}</colgroup>
        <thead><tr>{cols.map((c) => <th scope="col" key={c.label} className={c.num ? "cell-num" : undefined}>{c.ltr ? <bdi dir="ltr">{c.label}</bdi> : c.label}</th>)}</tr></thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

export function Paged<T>({ l, pager, cols, empty, row }: { l: Locale; pager: Pager<T>; cols: Col[]; empty: string; row: (item: T) => ReactNode }) {
  if (!pager.current || pager.status === "loading") return <p className="live-meta" role="status">{f.loading(l)}</p>;
  if (pager.status === "error") return <ProblemText l={l} error={pager.error} onRetry={pager.retry} />;
  if (pager.rows.length === 0) return <p className="live-empty">{empty}</p>;
  return (
    <>
      <p className="live-meta">{countText(l, countOf(pager))}</p>
      <Table cols={cols}>{pager.rows.map(row)}</Table>
      <MoreBar l={l} next={pager.next} stopped={false} status={pager.status} count="" compact={false} onMore={pager.more} />
    </>
  );
}

export type Loaded<T> = { status: "idle" } | { status: "loading" } | { status: "ready"; value: T } | { status: "error"; error: unknown };

export function useDetail<T>(key: string | null, load: () => Promise<T>): [Loaded<T>, () => void] {
  const [state, setState] = useState<Loaded<T>>({ status: "idle" });
  const [turn, setTurn] = useState(0);
  const loader = useRef(load);
  loader.current = load;
  useEffect(() => {
    if (key === null) { setState({ status: "idle" }); return; }
    let live = true;
    setState({ status: "loading" });
    loader.current().then((value) => { if (live) setState({ status: "ready", value }); }, (error) => { if (live) setState({ status: "error", error }); });
    return () => { live = false; };
  }, [key, turn]);
  return [state, () => setTurn((n) => n + 1)];
}

export function Detail<T>({ l, id, title, state, onRetry, onClose, children }: { l: Locale; id: string; title: ReactNode; state: Loaded<T>; onRetry: () => void; onClose: () => void; children: (value: T) => ReactNode }) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus(); }, [id]);
  if (state.status === "idle") return null;
  return (
    <section className="fx-detail" aria-labelledby={id}>
      <div className="fx-detail-head">
        <h3 id={id} ref={heading} tabIndex={-1}>{title}</h3>
        <Button type="button" onClick={onClose}>{f.close(l)}</Button>
      </div>
      {state.status === "loading" && <p className="live-meta" role="status">{f.loading(l)}</p>}
      {state.status === "error" && <ProblemText l={l} error={state.error} onRetry={onRetry} />}
      {state.status === "ready" && children(state.value)}
    </section>
  );
}

export function Facts({ rows }: { rows: [string, ReactNode][] }) {
  return <dl className="fx-facts">{rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>;
}
