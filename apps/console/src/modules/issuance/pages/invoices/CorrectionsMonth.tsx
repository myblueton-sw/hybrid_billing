import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { StateView } from "../../../../shared/state-view/StateView";
import { loadDocuments, loadRunRows, problemOf, type Documents, type DraftReader, type Reader, type RunRead } from "./api";
import { loadCorrections, type CorrectionRead } from "./corrections-api";
import { correctionOrder } from "./corrections-model";
import { useCorrectionCopy } from "./corrections-copy";
import { ChainTable, ChainTotals, CorrectionCard } from "./CorrectionParts";
import { chosenPeriod, customerName, detailHref, monthHref, periodsOf, scopeOf } from "./model";
import { ListProblem, type ListPhase } from "./List";
import { Ltr } from "./Parts";

export function correctionsHref(query: URLSearchParams, period: string): string {
  const next = new URLSearchParams();
  for (const k of ["lang", "service", "review"]) {
    const v = query.get(k);
    if (v !== null) next.set(k, v);
  }
  if (period) next.set("period", period);
  next.set("view", "corrections");
  return `#/invoices?${next.toString()}`;
}

export type MonthPhase = { docs: ListPhase; run: RunRead | null; corrections: CorrectionRead | null; period: string };

export function MonthBody({ l, docs, run, corrections, period, query, onRefresh, busy = false }: { l: Locale; docs: Documents; run: RunRead | null; corrections: CorrectionRead | null; period: string; query: URLSearchParams; onRefresh?: () => void; busy?: boolean }) {
  const { c, blocker } = useCorrectionCopy();
  const periods = periodsOf(docs.rows);
  const names = new Map(docs.rows.map((r) => [r.draft, customerName(r)]));
  const go = (p: string) => { location.hash = correctionsHref(query, p); };
  const scope = (
    <div className="i01-scope" role="group" aria-label={c(l, "monthScope")}>
      {periods.length > 0 && (
        <label className="i01-field">
          <span>{c(l, "month")}</span>
          <select value={period} onChange={(e) => go(e.target.value)}>
            {periods.map((p) => <option key={p} value={p}>{p}</option>)}
          </select>
        </label>
      )}
      {onRefresh && <div className="i01-scope-end"><Button onClick={onRefresh} busy={busy}>{c(l, "refresh")}</Button></div>}
    </div>
  );
  if (!period) return <>{scope}<section className="i01-block"><p className="i01-text">{c(l, "monthNoDocuments")}</p></section></>;
  if (!run) return <>{scope}<StateView l={l} evidence={{ kind: "loading" }} note={c(l, "loading")} /></>;
  if (run.kind !== "loaded") {
    return <>{scope}<section className="i01-block"><p className="i01-unknown">{run.kind === "missing" ? c(l, "monthNoRun", { period }) : blocker(l, "run_unknown")}</p></section></>;
  }
  if (run.run.status !== "closed") {
    return (
      <>
        {scope}
        <section className="i01-block" aria-labelledby="i01-month-title">
          <h2 id="i01-month-title">{c(l, "monthTitle", { period })}</h2>
          <p className="i01-text" data-i01-gate="run_open">{blocker(l, "run_open")}</p>
          <p><a href={monthHref(period, query)}>{c(l, "openRun", { period })}</a></p>
        </section>
      </>
    );
  }
  if (!corrections) return <>{scope}<StateView l={l} evidence={{ kind: "loading" }} note={c(l, "loading")} /></>;
  if (corrections.kind !== "loaded") {
    return <>{scope}<section className="i01-block" role="alert"><p className="i01-unknown">{corrections.kind === "denied" ? c(l, "readDenied") : c(l, "readFailed")}</p>{corrections.kind === "failed" && <span className="i01-id"><Ltr v={corrections.code} /></span>}</section></>;
  }
  const list = corrections.list;
  const rows = [...list.corrections].sort(correctionOrder);
  return (
    <>
      {scope}
      <section className="i01-block i01-corrections" aria-labelledby="i01-month-title" data-i01-section="month-corrections">
        <h2 id="i01-month-title">{c(l, "monthTitle", { period })}</h2>
        <p className="i01-text">{c(l, "monthIntro")}</p>
        <ChainTotals l={l} totals={list.totals} />
        {list.chains.length === 0 ? <p>{c(l, "monthNone")}</p> : list.chains.map((chain) => (
          <div key={chain.root} className="i01-corr-month-chain">
            <p className="i01-corr-role" dir="auto">{names.get(chain.root) ?? chain.root}</p>
            <ChainTable l={l} chain={chain} draft="" query={query} />
          </div>
        ))}
        <h3 id="i01-month-list">{c(l, "monthList")}</h3>
        {rows.length === 0 ? <p>{c(l, "monthNoRows")}</p> : (
          <ul className="i01-corr-list" aria-labelledby="i01-month-list">
            {rows.map((item) => (
              <CorrectionCard key={item.id} l={l} item={item} actions={
                <p><a href={detailHref(item.original, query)}>{c(l, item.state === "requested" ? "openToAct" : "openDocument", { id: item.original })}</a></p>
              } />
            ))}
          </ul>
        )}
        {rows.length > 0 && <p className="i01-count" role="status">{corrections.more ? c(l, "listMore", { n: rows.length }) : c(l, "listEnd", { n: rows.length })}</p>}
        {list.partial ? <p className="i01-unknown">{c(l, "monthPartial")}</p> : (
          <>
            <h3>{c(l, "suggestedHead")}</h3>
            {list.suggested.length === 0 ? <p>{c(l, "suggestedNone")}</p> : (
              <ul className="i01-corr-plain">{list.suggested.map((contract) => <li key={contract}>{c(l, "suggestedItem")} <Ltr v={contract} /></li>)}</ul>
            )}
            <h3>{c(l, "unlinkedHead")}</h3>
            {list.unlinked.length === 0 ? <p>{c(l, "unlinkedNone")}</p> : (
              <ul className="i01-corr-plain">{list.unlinked.map((draft) => <li key={draft}><a href={detailHref(draft, query)}><Ltr v={draft} /></a> <span dir="auto">{names.get(draft) ?? ""}</span></li>)}</ul>
            )}
            <p className="i01-muted i01-text">{c(l, "unlinkedNote")}</p>
          </>
        )}
        <p className="i01-muted i01-text">{c(l, "synthetic")}</p>
      </section>
    </>
  );
}

export function CorrectionsMonth({ l, client, reader, query, onPhase }: { l: Locale; client: DraftReader; reader: Reader; query: URLSearchParams; onPhase: (p: MonthPhase) => void }) {
  const { c } = useCorrectionCopy();
  const [docs, setDocs] = useState<ListPhase>({ kind: "loading" });
  const [run, setRun] = useState<RunRead | null>(null);
  const [corrections, setCorrections] = useState<CorrectionRead | null>(null);
  const [turn, setTurn] = useState(0);
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setDocs({ kind: "loading" });
    loadDocuments(client).then(
      (d) => { if (mine === seq.current) setDocs({ kind: "loaded", docs: d }); },
      (error) => { if (mine === seq.current) setDocs({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [client, turn]);
  const period = docs.kind === "loaded" ? chosenPeriod(scopeOf(query), docs.docs.rows) : "";
  useEffect(() => {
    setRun(null);
    setCorrections(null);
    if (!period) return;
    let live = true;
    loadRunRows(reader, period).then((r) => {
      if (!live) return;
      setRun(r);
      if (r.kind === "loaded" && r.run.status === "closed") loadCorrections(reader, { period }).then((x) => { if (live) setCorrections(x); });
    });
    return () => { live = false; };
  }, [reader, period, turn]);
  useEffect(() => onPhase({ docs, run, corrections, period }), [onPhase, docs, run, corrections, period]);
  return (
    <>
      <p className="i01-rights i01-text">{c(l, "rights")}</p>
      {docs.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={c(l, "loading")} />
        : docs.kind === "problem" ? <ListProblem l={l} problem={docs.problem} onRetry={() => setTurn((n) => n + 1)} />
        : <MonthBody l={l} docs={docs.docs} run={run} corrections={corrections} period={period} query={query} onRefresh={() => setTurn((n) => n + 1)} busy={!run || (run.kind === "loaded" && run.run.status === "closed" && !corrections)} />}
    </>
  );
}
