import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { loadContractNames, loadCycle, type CycleDetail, type Reader, type Stage } from "./api";
import { closeStanding, finished, itemRows, listHref, mergeItems, monthHref, moved, orderedStages, pastDue, when, type ItemRow } from "./model";
import { problemOf, type Problem } from "./read";
import { c, eventLabel, stageLabel } from "./copy";
import { CloseBadge, Fill, ItemBadge, Ltr, PolicyPanel } from "./Parts";
import { Failed } from "./CycleList";

type Phase = { kind: "loading" } | { kind: "loaded"; detail: CycleDetail } | { kind: "problem"; problem: Problem };

function CloseLine({ l, detail, monthLink }: { l: Locale; detail: CycleDetail; monthLink: ReactNode }) {
  const close = detail.cycle.close;
  const standing = closeStanding(detail.cycle);
  if (standing === "closed" && close) {
    return <p><Fill text={c.closeClosedBy(l)} values={{ proposer: <Ltr v={close.proposer} />, proposed: <Ltr v={when(close.proposedAt)} />, approver: <Ltr v={close.approver} />, approved: <Ltr v={when(close.approvedAt)} />, customers: <Ltr v={close.customers} /> }} /></p>;
  }
  if (standing === "proposed" && close) {
    return <p><Fill text={c.closePendingText(l)} values={{ proposer: <Ltr v={close.proposer} />, proposed: <Ltr v={when(close.proposedAt)} />, customers: <Ltr v={close.customers} />, link: monthLink }} /></p>;
  }
  return <p><Fill text={c.closeNoneText(l)} values={{ link: monthLink }} /></p>;
}

export function StagesTable({ l, stages }: { l: Locale; stages: readonly Stage[] }) {
  const columns: Column<Stage>[] = [
    { key: "step", header: c.colStep(l), label: c.colStep(l), rowHeader: true, cell: (s) => stageLabel(l, s.stage) },
    { key: "due", header: c.colDue(l), label: c.colDue(l), cell: (s) => (
      <span className="u02-lines">
        <Ltr v={when(s.progress.currentDue)} />
        <span className="u02-muted">{c.rule(l, s.days, s.business)}</span>
        {moved(s.progress) && <span className="u02-muted"><Fill text={c.movedFrom(l)} values={{ when: <Ltr v={when(s.progress.originalDue)} /> }} /></span>}
      </span>
    ) },
    { key: "finished", header: c.colFinished(l), label: c.colFinished(l), cell: (s) => (
      <span className="u02-progress">
        <progress max={Math.max(s.progress.targets, 1)} value={finished(s.progress)} aria-hidden="true" />
        <span><Fill text={c.ofTargets(l)} values={{ n: <Ltr v={finished(s.progress)} />, total: <Ltr v={s.progress.targets} /> }} /></span>
      </span>
    ) },
    { key: "held", header: c.colHeld(l), label: c.colHeld(l), kind: "num", cell: (s) => (s.progress.held ? <Ltr v={s.progress.held} /> : c.none(l)) },
    { key: "open", header: c.colOpen(l), label: c.colOpen(l), kind: "num", cell: (s) => (s.progress.open ? <Ltr v={s.progress.open} /> : c.none(l)) },
    { key: "late", header: c.colPastDue(l), label: c.colPastDue(l), kind: "num", cell: (s) => (pastDue(s.progress) ? <strong><Ltr v={pastDue(s.progress)} /></strong> : c.none(l)) },
  ];
  return (
    <section className="u02-stages" aria-labelledby="u02-stages-title">
      <h2 id="u02-stages-title">{c.stagesTitle(l)}</h2>
      <DataTable id="u02-stages" l={l} label={c.stagesTitle(l)} columns={columns} rows={orderedStages(stages)} rowKey={(s) => s.stage} />
    </section>
  );
}

export function ItemsTable({ l, detail, names, more, moreFailed, onMore }: {
  l: Locale; detail: CycleDetail; names: ReadonlyMap<string, string>; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  const stages = orderedStages(detail.stages);
  const rows = itemRows(detail.items);
  const columns: Column<ItemRow>[] = [
    { key: "contract", header: c.colCustomer(l), label: c.colCustomer(l), rowHeader: true, cell: (r) => (
      <span className="u02-lines">
        <span dir="auto">{names.get(r.contract) ?? r.contract}</span>
        {names.has(r.contract) && <span className="u02-muted"><Ltr v={r.contract} /></span>}
      </span>
    ) },
    ...stages.map((s): Column<ItemRow> => ({ key: "s-" + s.stage, header: stageLabel(l, s.stage), label: stageLabel(l, s.stage), cell: (r) => {
      const item = r.byStage.get(s.stage);
      if (!item) return <span className="u02-muted">{c.notListed(l)}</span>;
      return (
        <span className="u02-lines">
          <ItemBadge l={l} state={item.state} />
          {item.waiverPending && <span>{c.waiverPending(l)}</span>}
          {item.last && item.last.kind !== "added" && (
            <span className="u02-muted"><Fill text={c.lastBy(l)} values={{ event: eventLabel(l, item.last.kind), who: <Ltr v={item.last.actor} />, when: <Ltr v={when(item.last.at)} /> }} /></span>
          )}
        </span>
      );
    } })),
  ];
  return (
    <section className="u02-items" aria-labelledby="u02-items-title">
      <h2 id="u02-items-title">{c.itemsTitle(l)}</h2>
      {rows.length === 0 ? <p>{c.emptyText(l)}</p> : (
        <>
          <DataTable id="u02-items" l={l} label={c.itemsTitle(l)} columns={columns} rows={rows} rowKey={(r) => r.contract} />
          <p className="u02-count" role="status">{detail.next ? c.shownMore(l, rows.length) : c.shownEnd(l, rows.length)}</p>
          <p className="u02-muted">{c.namesNote(l)}</p>
          {moreFailed && <p className="u02-error-line" role="alert">{c.moreFailed(l)}</p>}
          {detail.next && <Button busy={more} onClick={onMore}>{c.moreCustomers(l)}</Button>}
        </>
      )}
    </section>
  );
}

export function CycleBody({ l, detail, names, query, more, moreFailed, onMore }: {
  l: Locale; detail: CycleDetail; names: ReadonlyMap<string, string>; query: URLSearchParams; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  const cycle = detail.cycle;
  const href = monthHref(cycle.period, query);
  const monthLink = <a href={href}>{c.billRuns(l)}</a>;
  return (
    <>
      <section className="u02-cycle-head" aria-labelledby="u02-cycle-title">
        <div className="u02-title-row">
          <h2 id="u02-cycle-title"><Fill text={c.detailTitle(l)} values={{ period: <Ltr v={cycle.period} /> }} /></h2>
          <CloseBadge l={l} cycle={cycle} />
        </div>
        <p className="u02-muted">
          <Fill text={c.detailLine(l)} values={{
            calendar: <Fill text={c.calendarRevision(l)} values={{ calendar: <Ltr v={cycle.calendar} />, revision: <Ltr v={cycle.calendarRevision} /> }} />,
            opened: <Fill text={c.openedBy(l)} values={{ when: <Ltr v={when(cycle.openedAt)} />, who: <Ltr v={cycle.opener} /> }} />, customers: <Ltr v={cycle.targets} />,
          }} />
        </p>
        <CloseLine l={l} detail={detail} monthLink={monthLink} />
        <p><a href={href}><Fill text={c.openMonth(l)} values={{ period: <Ltr v={cycle.period} /> }} /></a></p>
      </section>
      <StagesTable l={l} stages={detail.stages} />
      <ItemsTable l={l} detail={detail} names={names} more={more} moreFailed={moreFailed} onMore={onMore} />
      <PolicyPanel l={l} policy={detail.policy} />
    </>
  );
}

export function CycleView({ l, reader, id, query, onReview }: { l: Locale; reader: Reader; id: string; query: URLSearchParams; onReview: (state: string) => void }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [names, setNames] = useState<ReadonlyMap<string, string>>(new Map());
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    loadCycle(reader, id).then(
      (detail) => {
        if (mine !== seq.current) return;
        setPhase({ kind: "loaded", detail });
        loadContractNames(reader, detail.cycle.period).then((found) => { if (mine === seq.current) setNames(found); }, () => undefined);
      },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, id, turn]);
  useEffect(() => {
    onReview(JSON.stringify({ phase: "closing-cycle", cycle: id, status: phase.kind === "problem" ? phase.problem.kind : phase.kind,
      close: phase.kind === "loaded" ? phase.detail.cycle.close?.state ?? "none" : null,
      stages: phase.kind === "loaded" ? orderedStages(phase.detail.stages).map((s) => [s.stage, finished(s.progress), s.progress.targets, pastDue(s.progress)]) : [] }));
  }, [onReview, phase, id]);
  const loadMore = () => {
    if (phase.kind !== "loaded" || !phase.detail.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    const current = phase.detail;
    loadCycle(reader, id, current.next).then(
      (page) => {
        if (mine !== seq.current) return;
        setPhase({ kind: "loaded", detail: { ...page, items: mergeItems(current.items, page.items) } });
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  const back = <p><a href={listHref(query)}>{c.allMonths(l)}</a></p>;
  if (phase.kind === "loading") return <>{back}<StateView l={l} evidence={{ kind: "loading" }} note={c.loadingCycle(l)} /></>;
  if (phase.kind === "problem") {
    const p = phase.problem;
    return (
      <>
        {back}
        {p.kind === "signed-out" ? <SignedOut l={l} /> : p.kind === "denied" ? <Denied l={l} id="u02-denied" target={c.pageLabel(l)} error={p.error} onRecheck={() => setTurn((n) => n + 1)} /> : p.kind === "missing" ? (
          <section className="u02-empty" aria-labelledby="u02-missing-title">
            <h2 id="u02-missing-title">{c.missingTitle(l)}</h2>
            <p>{c.missingText(l)}</p>
          </section>
        ) : <Failed l={l} code={p.code} onRetry={() => setTurn((n) => n + 1)} />}
      </>
    );
  }
  return <>{back}<CycleBody l={l} detail={phase.detail} names={names} query={query} more={more === "busy"} moreFailed={more === "failed"} onMore={loadMore} /></>;
}
