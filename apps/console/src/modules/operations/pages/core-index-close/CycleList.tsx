import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { loadCycles, type Cycle, type Policy, type Reader } from "./api";
import { cycleHref, monthHref, newestFirst, when } from "./model";
import { problemOf, type Problem } from "./read";
import { c } from "./copy";
import { CloseBadge, Fill, Ltr, PolicyPanel } from "./Parts";

type Phase = { kind: "loading" } | { kind: "loaded"; policy: Policy; cycles: Cycle[]; next: string } | { kind: "problem"; problem: Problem };

export function Failed({ l, code, onRetry }: { l: Locale; code: string; onRetry: () => void }) {
  return (
    <section className="u02-failed u02-card" role="alert" aria-labelledby="u02-failed-title">
      <h2 id="u02-failed-title">{c.failedTitle(l)}</h2>
      <p>{c.failedText(l)}</p>
      <Button onClick={onRetry}>{c.retry(l)}</Button>
      <TechnicalRef l={l} code={code} />
    </section>
  );
}

export function CycleTable({ l, cycles, next, query, more, moreFailed, onMore }: {
  l: Locale; cycles: readonly Cycle[]; next: string; query: URLSearchParams; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  if (cycles.length === 0) {
    return (
      <section className="u02-empty u02-card" aria-labelledby="u02-empty-title">
        <h2 id="u02-empty-title">{c.emptyTitle(l)}</h2>
        <p>{c.emptyText(l)}</p>
      </section>
    );
  }
  const columns: Column<Cycle>[] = [
    { key: "month", header: c.colMonth(l), label: c.colMonth(l), rowHeader: true, cell: (r) => <a href={cycleHref(r.id, query)}><Ltr v={r.period} /></a> },
    { key: "close", header: c.colClose(l), label: c.colClose(l), cell: (r) => <CloseBadge l={l} cycle={r} /> },
    { key: "customers", header: c.colCustomers(l), label: c.colCustomers(l), kind: "num", cell: (r) => <Ltr v={r.targets} /> },
    { key: "calendar", header: c.colCalendar(l), label: c.colCalendar(l), show: "wide", cell: (r) => <Fill text={c.calendarRevision(l)} values={{ calendar: <Ltr v={r.calendar} />, revision: <Ltr v={r.calendarRevision} /> }} /> },
    { key: "opened", header: c.colOpened(l), label: c.colOpened(l), show: "wide", cell: (r) => <Fill text={c.openedBy(l)} values={{ when: <Ltr v={when(r.openedAt)} />, who: <Ltr v={r.opener} /> }} /> },
    { key: "run", header: c.colBillRun(l), label: c.colBillRun(l), cell: (r) => <a href={monthHref(r.period, query)}><Fill text={c.openMonth(l)} values={{ period: <Ltr v={r.period} /> }} /></a> },
  ];
  return (
    <section className="u02-list u02-card" aria-labelledby="u02-list-title">
      <h2 id="u02-list-title">{c.listTitle(l)}</h2>
      <DataTable id="u02-cycles" l={l} label={c.listTitle(l)} columns={columns} rows={cycles} rowKey={(r) => r.id} className="u02-cards" />
      <p className="u02-count" role="status">{next ? c.shownMore(l, cycles.length) : c.shownEnd(l, cycles.length)}</p>
      {moreFailed && <p className="u02-error-line" role="alert">{c.moreFailed(l)}</p>}
      {next && <Button busy={more} onClick={onMore}>{c.moreMonths(l)}</Button>}
    </section>
  );
}

export function CycleList({ l, reader, query, onReview }: { l: Locale; reader: Reader; query: URLSearchParams; onReview: (state: string) => void }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    loadCycles(reader).then(
      (page) => { if (mine === seq.current) setPhase({ kind: "loaded", policy: page.policy, cycles: page.cycles, next: page.next }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, turn]);
  useEffect(() => {
    onReview(JSON.stringify({ phase: "closing-list", status: phase.kind === "problem" ? phase.problem.kind : phase.kind,
      cycles: phase.kind === "loaded" ? phase.cycles.map((x) => [x.period, x.close?.state ?? "none", x.targets]) : [], next: phase.kind === "loaded" ? phase.next : "" }));
  }, [onReview, phase]);
  const loadMore = () => {
    if (phase.kind !== "loaded" || !phase.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadCycles(reader, phase.next).then(
      (page) => {
        if (mine !== seq.current) return;
        const seen = new Set(phase.cycles.map((x) => x.id));
        setPhase({ kind: "loaded", policy: page.policy, cycles: [...phase.cycles, ...page.cycles.filter((x) => !seen.has(x.id))], next: page.next });
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  if (phase.kind === "loading") return <StateView l={l} evidence={{ kind: "loading" }} note={c.loading(l)} />;
  if (phase.kind === "problem") {
    const p = phase.problem;
    if (p.kind === "signed-out") return <SignedOut l={l} />;
    if (p.kind === "denied") return <Denied l={l} id="u02-denied" target={c.pageLabel(l)} error={p.error} onRecheck={() => setTurn((n) => n + 1)} />;
    return <Failed l={l} code={p.kind === "failed" ? p.code : "unsupported_command"} onRetry={() => setTurn((n) => n + 1)} />;
  }
  return (
    <>
      <CycleTable l={l} cycles={newestFirst(phase.cycles)} next={phase.next} query={query} more={more === "busy"} moreFailed={more === "failed"} onMore={loadMore} />
      <PolicyPanel l={l} policy={phase.policy} />
    </>
  );
}
