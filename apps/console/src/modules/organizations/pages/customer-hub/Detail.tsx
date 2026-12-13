import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { problemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";
import { loadDetail, type Detail, type Reader } from "./hub-api";
import { detailHref, landingOf, listHref, listScope, tabs, type Tab } from "./hub-model";
import { t, tabLabel } from "./hub-copy";
import { CustomerHeader, SummaryBody } from "./Summary";
import { AccountsTab, ApprovalsTab, ChargesTab, InterimTab } from "./DetailTabs";

export type DetailPhase = { kind: "loading" } | { kind: "loaded"; detail: Detail } | { kind: "problem"; problem: Problem };

export const returnFocus = { id: "" };

export function useDetail(reader: Reader, id: string, period: string, turn: number): DetailPhase {
  const [phase, setPhase] = useState<DetailPhase>({ kind: "loading" });
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    loadDetail(reader, id, period).then(
      (detail) => { if (mine === seq.current) setPhase({ kind: "loaded", detail }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, id, period, turn]);
  return phase;
}

export function DetailProblem({ l, problem, query, onRetry }: { l: Locale; problem: Problem; query: URLSearchParams; onRetry: () => void }) {
  if (problem.kind === "signed-out") return <SignedOut l={l} />;
  if (problem.kind === "denied") return <Denied l={l} id="o04-denied" target={t(l, "pageLabel")} error={problem.error} onRecheck={onRetry} />;
  if (problem.kind === "missing") {
    return (
      <section className="o04-block" aria-labelledby="o04-missing-title">
        <h2 id="o04-missing-title">{t(l, "missingTitle")}</h2>
        <p>{t(l, "missingText")}</p>
        <p><a href={listHref(query, { row: null, view: null })}>{t(l, "back")}</a></p>
      </section>
    );
  }
  return (
    <section className="o04-block" role="alert" aria-labelledby="o04-failed-title">
      <h2 id="o04-failed-title">{t(l, "failedTitle")}</h2>
      <p>{t(l, "failedText")}</p>
      <Button onClick={onRetry}>{t(l, "retry")}</Button>
      <TechnicalRef l={l} code={problem.code} />
    </section>
  );
}

function TabNav({ l, id, query, current }: { l: Locale; id: string; query: URLSearchParams; current: Tab }) {
  return (
    <nav className="tab-list o04-tabs" aria-label={t(l, "tabsLabel")}>
      {tabs.map((tab) => (
        <a key={tab} href={detailHref(id, query, tab)} aria-current={tab === current ? "page" : undefined}>{tabLabel(l, tab)}</a>
      ))}
    </nav>
  );
}

export function DetailPage({ l, reader, id, query, onPhase }: { l: Locale; reader: Reader; id: string; query: URLSearchParams; onPhase: (p: DetailPhase, tab: Tab) => void }) {
  const [turn, setTurn] = useState(0);
  const period = listScope(query).period;
  const phase = useDetail(reader, id, period, turn);
  const landing = landingOf(query.get("view"));
  const back = listHref(query, { view: null, row: null });
  const names = useMemo(() => new Map(phase.kind === "loaded" ? phase.detail.contracts.filter((c) => c.name).map((c) => [c.id, c.name] as [string, string]) : []), [phase]);
  useEffect(() => onPhase(phase, landing.tab), [onPhase, phase, landing.tab]);
  useEffect(() => {
    if (phase.kind !== "loaded" || !landing.panel) return;
    const el = document.getElementById(`o04-panel-${landing.panel}`);
    if (!el) return;
    el.scrollIntoView({ block: "start" });
    el.focus({ preventScroll: true });
  }, [phase.kind, landing.panel]);
  const backLink = <p className="o04-back"><a href={back} onClick={() => { returnFocus.id = id; }}>{t(l, "back")}</a></p>;
  if (phase.kind === "loading") return <div className="o04-detail">{backLink}<StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loadingOne")} /></div>;
  if (phase.kind === "problem") return <div className="o04-detail">{backLink}<DetailProblem l={l} problem={phase.problem} query={query} onRetry={() => setTurn((n) => n + 1)} /></div>;
  const d = phase.detail;
  const body: Record<Tab, ReactNode> = {
    summary: <SummaryBody l={l} detail={d} query={query} />,
    accounts: <AccountsTab l={l} detail={d} />,
    charges: <ChargesTab l={l} detail={d} query={query} names={names} />,
    approvals: <ApprovalsTab l={l} detail={d} query={query} />,
    invoices: <InterimTab l={l} which="invoices" state={d.invoices} query={query} />,
    inquiries: <InterimTab l={l} which="inquiries" state={d.inquiries} query={query} />,
  };
  return (
    <div className="o04-detail" data-o04-tab={landing.tab}>
      {backLink}
      <div className="o04-block o04-head-block">
        <CustomerHeader l={l} header={d.header} titleId="o04-detail-title" />
      </div>
      <TabNav l={l} id={id} query={query} current={landing.tab} />
      <section className="o04-tab" aria-labelledby={`o04-tab-title-${landing.tab}`}>
        <h2 id={`o04-tab-title-${landing.tab}`} className="sr-only">{tabLabel(l, landing.tab)}</h2>
        {body[landing.tab]}
      </section>
    </div>
  );
}

export function SummaryPane({ l, reader, id, query, onClose }: { l: Locale; reader: Reader; id: string; query: URLSearchParams; onClose: () => void }) {
  const [turn, setTurn] = useState(0);
  const phase = useDetail(reader, id, listScope(query).period, turn);
  return (
    <aside className="o04-pane" aria-labelledby={phase.kind === "loaded" ? "o04-pane-title" : undefined} aria-label={phase.kind === "loaded" ? undefined : t(l, "pageLabel")}>
      <div className="o04-pane-bar">
        <a href={detailHref(id, query)}>{t(l, "openFull")}</a>
        <Button size="compact" variant="secondary" aria-label={t(l, "closePaneLabel")} onClick={onClose}>{t(l, "closePane")}</Button>
      </div>
      {phase.kind === "loading" && <StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loadingOne")} />}
      {phase.kind === "problem" && <DetailProblem l={l} problem={phase.problem} query={query} onRetry={() => setTurn((n) => n + 1)} />}
      {phase.kind === "loaded" && (
        <>
          <CustomerHeader l={l} header={phase.detail.header} level={3} titleId="o04-pane-title" />
          <SummaryBody l={l} detail={phase.detail} query={query} />
        </>
      )}
    </aside>
  );
}
