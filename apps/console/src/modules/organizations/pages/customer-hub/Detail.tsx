import { operationsSuffix } from "../../../../shared/scope-query";
import { CasePanel } from "../../../customer-portal/pages/workspace/CasePanel";
import { useService } from "../../../../service/context";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { problemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";
import { loadDetail, type Detail, type Reader } from "./hub-api";
import { detailHref, landingOf, listHref, listScope, tabs, type Tab } from "./hub-model";
import { typeLabel, useHubCopy } from "./hub-copy";
import { CustomerHeader, HeaderFacts, SummaryBody } from "./Summary";
import { NextLink, Status } from "./Parts";
import { PageHeader } from "../../../../shared/page-header/PageHeader";
import { useSelectedTabInView } from "../../../../shared/tabs/selected-tab";
import { AccountsTab, ApprovalsTab, ChargesTab } from "./DetailTabs";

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
  const { t } = useHubCopy();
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
  const { t, tabLabel } = useHubCopy();
  const ref = useRef<HTMLElement>(null);
  useSelectedTabInView(ref, current);
  return (
    <nav ref={ref} className="tab-list o04-tabs" aria-label={t(l, "tabsLabel")}>
      {tabs.map((tab) => (
        <a key={tab} href={detailHref(id, query, tab)} aria-current={tab === current ? "page" : undefined}>{tabLabel(l, tab)}</a>
      ))}
    </nav>
  );
}

export function DetailHead({ l, id, query, detail }: { l: Locale; id: string; query: URLSearchParams; detail: Detail | null }) {
  const { t } = useHubCopy();
  const name = detail ? detail.header.name || detail.header.id : id;
  const s = detail?.summary ?? null;
  return (
    <PageHeader
      l={l}
      crumbs={[{ label: t(l, "pageLabel"), href: listHref(query, { view: null, row: null }) }, { label: name }]}
      title={<><span dir="auto">{name}</span>{s && s.status ? <> <Status l={l} status={s.status} /></> : null}</>}
      tags={detail ? [{ label: typeLabel(l, detail.header.type), cue: "plain" }] : []}
      actions={s?.next ? [<NextLink key="next" l={l} next={s.next} customer={detail!.header.id} query={query} period={detail!.period} button />] : undefined}
    />
  );
}

export function DetailPage({ l, reader, id, query, narrow, onPhase }: {
  l: Locale; reader: Reader; id: string; query: URLSearchParams; narrow: boolean; onPhase: (p: DetailPhase, tab: Tab) => void;
}) {
  const { t, tabLabel } = useHubCopy();
  const session=useService()?.session;
  const [turn, setTurn] = useState(0);
  const period = listScope(query).period;
  const phase = useDetail(reader, id, period, turn);
  const landing = landingOf(query.get("view"));
  const names = useMemo(() => new Map(phase.kind === "loaded" ? phase.detail.contracts.filter((c) => c.name).map((c) => [c.id, c.name] as [string, string]) : []), [phase]);
  useEffect(() => { returnFocus.id = id; }, [id]);
  useEffect(() => onPhase(phase, landing.tab), [onPhase, phase, landing.tab]);
  useEffect(() => {
    if (phase.kind !== "loaded" || !landing.panel) return;
    const el = document.getElementById(`o04-panel-${landing.panel}`);
    if (!el) return;
    el.scrollIntoView({ block: "start" });
    el.focus({ preventScroll: true });
  }, [phase.kind, landing.panel]);
  if (phase.kind === "loading") return <div className="o04-detail"><DetailHead l={l} id={id} query={query} detail={null} /><StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loadingOne")} /></div>;
  if (phase.kind === "problem") return <div className="o04-detail"><DetailHead l={l} id={id} query={query} detail={null} /><DetailProblem l={l} problem={phase.problem} query={query} onRetry={() => setTurn((n) => n + 1)} /></div>;
  const d = phase.detail;
  const docs = "#/invoices?"+new URLSearchParams({customer:id,period:d.period,lang:l}) + operationsSuffix(query);
  const body: Record<Tab, ReactNode> = {
    summary: <SummaryBody l={l} detail={d} query={query} />,
    accounts: <AccountsTab l={l} detail={d} narrow={narrow} />,
    charges: <ChargesTab l={l} detail={d} query={query} names={names} narrow={narrow} />,
    approvals: <ApprovalsTab l={l} detail={d} query={query} narrow={narrow} />,
    invoices: <div className="o04-tab-body customer-task">
      <bdi>{d.header.name || id} · {d.period}</bdi>
      <a href={docs}>{l==="ko"?"이 고객의 청구 예정액과 발행 문서 확인":l==="ar"?"عرض الرسوم والفواتير لهذا العميل":"View this customer’s charges and invoices"}</a>
    </div>,
    inquiries: <div className="o04-tab-body customer-task">
      {session?.role==="administrator" && d.header.id===id && id && d.period && (!period || period===d.period) ?
        <CasePanel key={JSON.stringify([id,d.period])} session={session} locale={l} scope={{customer:id,period:d.period}}/> :
        <p role="status">{l==="ko"?"문의 조회 권한과 청구 월을 확인하세요.":l==="ar"?"تحقق من صلاحية الاستفسارات وشهر الفاتورة.":"Check inquiry access and billing month."}</p>}
      <a href={docs}>{l==="ko"?"이 고객의 문서 확인":l==="ar"?"عرض مستندات العميل":"Check this customer’s documents"}</a>
    </div>,
  };
  return (
    <div className="o04-detail" data-o04-tab={landing.tab}>
      <DetailHead l={l} id={id} query={query} detail={d} />
      <details className="o04-block o04-head-block">
        <summary>{l==="ko"?"청구 프로필과 통화":l==="ar"?"ملف الفوترة والعملة":"Billing profile and currency"}</summary>
        <HeaderFacts l={l} header={d.header} />
      </details>
      <TabNav l={l} id={id} query={query} current={landing.tab} />
      <section className="o04-tab" aria-labelledby={`o04-tab-title-${landing.tab}`}>
        <h2 id={`o04-tab-title-${landing.tab}`} className="sr-only">{tabLabel(l, landing.tab)}</h2>
        {body[landing.tab]}
      </section>
    </div>
  );
}

export function SummaryPane({ l, reader, id, query, onClose }: { l: Locale; reader: Reader; id: string; query: URLSearchParams; onClose: () => void }) {
  const { t } = useHubCopy();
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
          <SummaryBody l={l} detail={phase.detail} query={query} pane />
        </>
      )}
    </aside>
  );
}
