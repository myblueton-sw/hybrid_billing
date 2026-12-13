import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import type { PoolSummary } from "./api";
import { poolHref } from "./model";
import { c, purposeLabel } from "./copy";
import { ApprovalBadge, CalcBadge, Id, Money, Period, Person, StateBadge } from "./Parts";
import { Equation } from "./Conservation";

function PoolCell({ l, p, query, viewer, fold = false }: { l: Locale; p: PoolSummary; query: URLSearchParams; viewer: string; fold?: boolean }) {
  return (
    <span className="b03-lines">
      <a href={poolHref(query, p.id)}><Id v={p.id} /></a>
      <span className="b03-muted">{c.versionOf(l, p.latest.version, p.versions)} · <Period l={l} start={p.latest.start} end={p.latest.end} /></span>
      <span><span className="b03-muted">{c.facts.total(l)}</span> <Money amount={p.latest.total} currency={p.latest.currency} /></span>
      {fold && <span className="b03-at-fold" data-b03-folded="approval"><ApprovalCell l={l} p={p} viewer={viewer} /></span>}
    </span>
  );
}

function ApprovalCell({ l, p, viewer }: { l: Locale; p: PoolSummary; viewer: string }) {
  return (
    <span className="b03-lines">
      <ApprovalBadge l={l} approval={p.latest.approval} />
      {p.latest.approver && <span className="b03-muted">{c.facts.approver(l)} <Person l={l} id={p.latest.approver} viewer={viewer} /></span>}
    </span>
  );
}

function Runs({ l, p, query }: { l: Locale; p: PoolSummary; query: URLSearchParams }) {
  if (p.runs.length === 0) return <span className="b03-muted">{c.noRuns(l)}</span>;
  return (
    <ul className="b03-plain">
      {p.runs.map((r) => (
        <li key={r.id} className="b03-run-line">
          <a href={poolHref(query, p.id, p.latest.version, r.id)}><Id v={r.id} /></a>
          <span className="b03-muted">{purposeLabel(l, r.purpose)}</span>
          <span className="b03-badges"><StateBadge l={l} state={r.state} />{r.state !== "withdrawn" && <CalcBadge l={l} state={r.calculation.state} />}</span>
        </li>
      ))}
    </ul>
  );
}

function Chargebacks({ l, p, query }: { l: Locale; p: PoolSummary; query: URLSearchParams }) {
  if (p.chargebacks.length === 0) return <span className="b03-muted">{c.noChargebacks(l)}</span>;
  return (
    <ul className="b03-plain">
      {p.chargebacks.map((cb) => (
        <li key={cb.version + "|" + cb.run} className="b03-lines" data-b03-chargeback={cb.run}>
          <span><a href={poolHref(query, p.id, cb.version, cb.run)}>{c.refLine(l, cb.version, cb.run)}</a> · <Period l={l} start={cb.start} end={cb.end} />{cb.version < p.latest.version && <span className="b03-muted"> {c.earlierVersion(l)}</span>}</span>
          <Equation l={l} value={cb.conservation} />
        </li>
      ))}
    </ul>
  );
}

export function PoolList({ l, pools, next, query, viewer, more, moreFailed, onMore, chooseFor }: {
  l: Locale; pools: readonly PoolSummary[]; next: string; query: URLSearchParams; viewer: string; more: boolean; moreFailed: boolean; onMore: () => void; chooseFor: string;
}) {
  if (pools.length === 0) {
    return (
      <section className="b03-panel b03-empty" aria-labelledby="b03-empty-title" data-b03-state="empty">
        <h2 id="b03-empty-title">{c.emptyTitle(l)}</h2>
        <p className="b03-text">{c.emptyText(l)}</p>
      </section>
    );
  }
  const columns: Column<PoolSummary>[] = [
    { key: "pool", header: c.colPool(l), label: c.colPool(l), rowHeader: true, cell: (p) => <PoolCell l={l} p={p} query={query} viewer={viewer} fold /> },
    { key: "approval", header: c.colApproval(l), label: c.colApproval(l), col: "col-text b03-at-wide", headerClass: "b03-at-wide", cellClass: () => "b03-at-wide", cell: (p) => <ApprovalCell l={l} p={p} viewer={viewer} /> },
    { key: "runs", header: c.colRuns(l), label: c.colRuns(l), cell: (p) => <Runs l={l} p={p} query={query} /> },
    { key: "chargebacks", header: c.colChargebacks(l), label: c.colChargebacks(l), cell: (p) => <Chargebacks l={l} p={p} query={query} /> },
  ];
  return (
    <section className="b03-panel" aria-labelledby="b03-list-title" data-b03-state="loaded">
      <h2 id="b03-list-title">{c.listTitle(l)}</h2>
      <p className="b03-muted b03-text">{c.listNote(l)}</p>
      {chooseFor && <p className="b03-text" role="status">{c.chooseFor(l, chooseFor)}</p>}
      <div className="b03-wide">
        <DataTable id="b03-pools" l={l} label={c.listTitle(l)} columns={columns} rows={pools} rowKey={(p) => p.id} />
      </div>
      <ul className="b03-stack" aria-label={c.listTitle(l)}>
        {pools.map((p) => (
          <li key={p.id} className="b03-card" data-b03-pool={p.id}>
            <PoolCell l={l} p={p} query={query} viewer={viewer} />
            <div><p className="b03-muted">{c.colApproval(l)}</p><ApprovalCell l={l} p={p} viewer={viewer} /></div>
            <div><p className="b03-muted">{c.colRuns(l)}</p><Runs l={l} p={p} query={query} /></div>
            <div><p className="b03-muted">{c.colChargebacks(l)}</p><Chargebacks l={l} p={p} query={query} /></div>
          </li>
        ))}
      </ul>
      <p className="b03-count" role="status">{next ? c.shownMore(l, pools.length) : c.shownEnd(l, pools.length)}</p>
      {moreFailed && <p className="b03-error-text" role="alert">{c.moreFailed(l)}</p>}
      {next && <Button busy={more} onClick={onMore}>{c.more(l)}</Button>}
    </section>
  );
}
