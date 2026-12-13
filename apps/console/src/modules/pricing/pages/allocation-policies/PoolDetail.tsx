import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import type { PoolDetail as Detail } from "./api";
import type { Tab } from "./model";
import { c, purposeLabel, runStateLabel } from "./copy";
import { ApprovalBadge, CalcBadge, Facts, Id, Money, Period, Person, StateBadge } from "./Parts";
import { PoolActions } from "./Actions";
import { ConservationPanel, Status } from "./Conservation";
import { History, VersionSection } from "./Version";
import { RunFacts, RunsTable, Settlements } from "./Runs";
import { SharesSection, TotalsSection, UsesSection } from "./Shares";
import { PublicationSection, ReviewSection } from "./Review";

function Header({ l, detail, viewer }: { l: Locale; detail: Detail; viewer: string }) {
  const v = detail.version;
  const run = detail.run;
  const items: [string, ReactNode][] = [
    [c.facts.version(l), c.versionOf(l, v.version, detail.versions.length)],
    [c.facts.period(l), <Period l={l} start={v.start} end={v.end} />],
    [c.facts.total(l), <Money amount={v.total} currency={v.currency} />],
    [c.facts.opener(l), <Person l={l} id={v.opener} viewer={viewer} />],
  ];
  if (run) items.push([c.runLabel(l), <><Id v={run.id} /> · {purposeLabel(l, run.purpose)}</>], [c.facts.starter(l), <Person l={l} id={run.starter} viewer={viewer} />]);
  return (
    <header className="b03-panel b03-detail-head" data-b03-section="header">
      <div className="b03-title-row">
        <h2><span className="b03-muted">{c.poolLabel(l)}</span> <Id v={detail.id} /></h2>
        <span className="b03-badge-scope" data-b03-scope="version"><span className="b03-muted">{c.scoped(l, c.facts.version(l))}</span> <ApprovalBadge l={l} approval={v.approval} /></span>
        {run && (
          <span className="b03-badge-scope" data-b03-scope="run">
            <span className="b03-muted">{c.scoped(l, c.runLabel(l))}</span> <StateBadge l={l} state={run.state} />
            {run.state !== "withdrawn" && run.state !== "published" && <><span className="b03-muted" aria-hidden="true">·</span><CalcBadge l={l} state={run.calculation.state} /></>}
          </span>
        )}
      </div>
      <Facts items={items} />
    </header>
  );
}

export function PoolDetail({ l, api, detail, revision, chosen, query, tab, viewer, onChanged, onReload }: {
  l: Locale; api: AdminClient; detail: Detail; revision: string; chosen: boolean; query: URLSearchParams; tab: Tab; viewer: string; onChanged: (message: string) => void; onReload: () => void;
}) {
  const run = detail.run;
  const cur = detail.version.currency;
  return (
    <div className="b03-detail" data-b03-tab={tab} data-b03-run-state={run?.state ?? "none"}>
      <Header l={l} detail={detail} viewer={viewer} />
      {chosen && run && <p className="b03-notice" role="status">{c.chosenRun(l, run.id, runStateLabel(l, run.state))}</p>}
      <ConservationPanel l={l} version={detail.version} run={run} />
      <PoolActions l={l} api={api} detail={detail} revision={revision} viewer={viewer} onChanged={onChanged} onReload={onReload} />
      <div className="b03-panel b03-body">
        {run && <Status l={l} run={run} />}
        {tab === "policies" ? (
          <>
            <VersionSection l={l} detail={detail} viewer={viewer} />
            <History l={l} detail={detail} query={query} viewer={viewer} />
          </>
        ) : tab === "pools" ? (
          run ? (
            <>
              <SharesSection l={l} run={run} currency={cur} />
              <TotalsSection l={l} run={run} currency={cur} />
              <UsesSection l={l} run={run} />
            </>
          ) : <p className="b03-text"><strong>{c.notCalculated(l)}</strong> {c.noRun(l)}</p>
        ) : tab === "simulation" ? (
          <>
            <RunsTable l={l} detail={detail} query={query} />
            {run && <RunFacts l={l} detail={detail} run={run} viewer={viewer} query={query} />}
            {run && <Settlements l={l} run={run} viewer={viewer} />}
          </>
        ) : run ? (
          <>
            <ReviewSection l={l} detail={detail} run={run} viewer={viewer} query={query} />
            <PublicationSection l={l} run={run} viewer={viewer} />
          </>
        ) : <p className="b03-text"><strong>{c.notCalculated(l)}</strong> {c.noRun(l)}</p>}
      </div>
    </div>
  );
}
