import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import type { PoolDetail as Detail, Registered } from "./api";
import { poolHref, type Tab } from "./model";
import { c, standingReasonLabel, withdrawReasonLabel } from "./copy";
import { CalcBadge, Facts, Id, Ltr, Period, Person, StateBadge, When } from "./Parts";
import { PoolActions, AssetApprove } from "./Actions";
import { Status, SummaryTab } from "./Figures";
import { CostsTab, ProductsTab } from "./CostItems";
import { ApprovalsTab } from "./Approvals";
import type { ReactNode } from "react";

function Header({ l, detail, viewer, query }: { l: Locale; detail: Detail; viewer: string; query: URLSearchParams }) {
  const v = detail.version;
  const items: [string, ReactNode][] = [
    [c.facts.version(l), c.versionOf(l, v.version, detail.versions.length)],
    [c.facts.period(l), <Period l={l} start={v.start} end={v.end} />],
    [c.facts.currency(l), <Ltr v={v.currency} />],
    [c.facts.owner(l), <Id v={v.owner} />],
    [c.facts.quantum(l), <Ltr v={v.quantum} />],
    [c.facts.standing(l), v.standing.result === "current" ? <strong>{c.current(l)}</strong> : <>{v.standing.reasons.map((r) => standingReasonLabel(l, r)).join(", ")}</>],
    [c.facts.opener(l), <Person l={l} id={v.opener} viewer={viewer} />],
    [c.facts.writers(l), v.writers.length ? <span className="b01-lines">{v.writers.map((w) => <span key={w}><Person l={l} id={w} viewer={viewer} /></span>)}</span> : c.none(l)],
    [c.facts.opened(l), <When v={v.openedAt} />],
    [c.facts.changed(l), <When v={v.changedAt} />],
  ];
  if (v.supersedes) items.push([c.facts.supersedes(l), <a href={poolHref(query, detail.id, v.supersedes)}><Ltr v={"v" + v.supersedes} /></a>]);
  if (v.supersededBy) items.push([c.facts.supersededBy(l), <a href={poolHref(query, detail.id, v.supersededBy)}><Ltr v={"v" + v.supersededBy} /></a>]);
  if (v.state === "withdrawn") {
    items.push([c.facts.withdrawnBy(l), <Person l={l} id={v.withdrawnBy} viewer={viewer} />]);
    items.push([c.facts.withdrawReason(l), withdrawReasonLabel(l, v.withdrawReason)]);
  }
  return (
    <header className="b01-panel b01-detail-head" data-b01-section="header">
      <div className="b01-title-row">
        <h2><span className="b01-muted">{c.poolLabel(l)}</span> <Id v={detail.id} /></h2>
        <StateBadge l={l} state={v.state} />
        {v.state !== "withdrawn" && <CalcBadge l={l} state={v.calculation.state} />}
      </div>
      <Facts items={items} />
    </header>
  );
}

export function PoolDetail({ l, api, detail, revision, query, tab, viewer, onChanged, onReload }: {
  l: Locale; api: AdminClient; detail: Detail; revision: string; query: URLSearchParams; tab: Tab; viewer: string; onChanged: (message: string) => void; onReload: () => void;
}) {
  const assetAction = (asset: Registered) => <AssetApprove l={l} api={api} asset={asset} revision={revision} viewer={viewer} onChanged={onChanged} onReload={onReload} />;
  return (
    <div className="b01-detail" data-b01-tab={tab} data-b01-state={detail.version.state}>
      <Header l={l} detail={detail} viewer={viewer} query={query} />
      <PoolActions l={l} api={api} detail={detail} revision={revision} viewer={viewer} onChanged={onChanged} onReload={onReload} />
      <div className="b01-panel b01-body">
        <Status l={l} v={detail.version} />
        {tab === "summary" ? <SummaryTab l={l} detail={detail} />
          : tab === "costs" ? <CostsTab l={l} detail={detail} viewer={viewer} assetAction={assetAction} />
          : tab === "products" ? <ProductsTab l={l} detail={detail} />
          : <ApprovalsTab l={l} detail={detail} viewer={viewer} query={query} />}
      </div>
    </div>
  );
}
