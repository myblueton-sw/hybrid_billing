import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import type { PoolSummary } from "./api";
import { poolHref } from "./model";
import { c } from "./copy";
import { CalcBadge, Id, Money, Period, StateBadge } from "./Parts";

function latestRow(p: PoolSummary) {
  return p.versions.find((r) => r.version === p.latest) ?? p.versions[p.versions.length - 1];
}

function Unshown({ l, p }: { l: Locale; p: PoolSummary }) {
  if (p.calculation === "withdrawn") return <span className="b01-muted">{c.withdrawnNone(l)}</span>;
  return <span className="b01-unshown"><strong>{c.notCalculated(l)}</strong></span>;
}

function Lines({ l, total, idle, unattributed, currency }: { l: Locale; total: string; idle: string; unattributed: string; currency: string }) {
  return (
    <span className="b01-amount-lines">
      <span><span className="b01-muted">{c.totalShort(l)}</span> <Money amount={total} currency={currency} /></span>
      <span><span className="b01-muted">{c.idleShort(l)}</span> <Money amount={idle} currency={currency} /></span>
      <span><span className="b01-muted">{c.unattributedShort(l)}</span> <Money amount={unattributed} currency={currency} /></span>
    </span>
  );
}

function Amounts({ l, p }: { l: Locale; p: PoolSummary }) {
  if (p.total === null || p.idle === null || p.unattributed === null) return <Unshown l={l} p={p} />;
  return <Lines l={l} total={p.total} idle={p.idle} unattributed={p.unattributed} currency={p.currency} />;
}

function Current({ l, p }: { l: Locale; p: PoolSummary }) {
  if (!p.current) {
    const latest = latestRow(p);
    return latest.standing.result === "current" ? <span>{c.sameAsLatest(l)}</span> : <span className="b01-muted">{c.noApproved(l)}</span>;
  }
  const a = p.current;
  return (
    <span className="b01-lines">
      <strong>{c.currentLine(l, a.version)} · <Period l={l} start={a.start} end={a.end} /></strong>
      <Lines l={l} total={a.total} idle={a.idle} unattributed={a.unattributed} currency={p.currency} />
    </span>
  );
}

export function PoolList({ l, pools, next, query, more, moreFailed, onMore, chooseFor }: {
  l: Locale; pools: readonly PoolSummary[]; next: string; query: URLSearchParams; more: boolean; moreFailed: boolean; onMore: () => void; chooseFor: string;
}) {
  if (pools.length === 0) {
    return (
      <section className="b01-panel b01-empty" aria-labelledby="b01-empty-title" data-b01-state="empty">
        <h2 id="b01-empty-title">{c.emptyTitle(l)}</h2>
        <p className="b01-text">{c.emptyText(l)}</p>
        <details>
          <summary>{l==="ko"?"생성 요청에 필요한 정보":l==="ar"?"معلومات طلب الإنشاء":"What to include in the request"}</summary>
          <p>{l==="ko"?"관리자에게 청구월, 대상 자산, 통화와 배분 기준을 전달하세요. 관리자는 원가 풀 API에서 생성합니다.":l==="ar"?"أرسل الشهر والأصول والعملة وأساس التوزيع إلى المسؤول لإنشاء التجمّع عبر الواجهة البرمجية.":"Send the administrator the billing month, assets, currency and allocation basis. The administrator creates the pool through the API."} <code dir="ltr">cost_pool.open</code></p>
        </details>
      </section>
    );
  }
  const columns: Column<PoolSummary>[] = [
    {
      key: "pool", header: c.colPool(l), label: c.colPool(l), rowHeader: true, cell: (p) => {
        const r = latestRow(p);
        return <span className="b01-lines"><a href={poolHref(query, p.id)}><Id v={p.id} /></a><span className="b01-muted">{c.versionOf(l, p.latest, p.versions.length)} · <Period l={l} start={r.start} end={r.end} /></span></span>;
      },
    },
    {
      key: "state", header: c.colState(l), label: c.colState(l), cell: (p) => {
        const r = latestRow(p);
        return <span className="b01-lines"><StateBadge l={l} state={r.state} />{r.superseded && <span className="b01-muted">{c.superseded(l)}</span>}</span>;
      },
    },
    {
      key: "calc", header: c.colCalc(l), label: c.colCalc(l), cell: (p) => (
        p.calculation === "withdrawn" ? <span className="b01-muted">—</span>
          : <span className="b01-lines"><CalcBadge l={l} state={p.calculation} />{p.calculation === "not_ready" && <span className="b01-muted">{c.notCalculatedWhy(l)}</span>}</span>
      ),
    },
    { key: "amounts", header: c.colAmounts(l), label: c.colAmounts(l), cell: (p) => <Amounts l={l} p={p} /> },
    { key: "current", header: c.colCurrent(l), label: c.colCurrent(l), cell: (p) => <Current l={l} p={p} /> },
  ];
  return (
    <section className="b01-panel" aria-labelledby="b01-list-title" data-b01-state="loaded">
      <h2 id="b01-list-title">{c.listTitle(l)}</h2>
      <p className="b01-muted b01-text">{c.listNote(l)}</p>
      {chooseFor && <p className="b01-text" role="status">{c.chooseFor(l, chooseFor)}</p>}
      <div className="b01-wide">
        <DataTable id="b01-pools" l={l} label={c.listTitle(l)} columns={columns} rows={pools} rowKey={(p) => p.id} />
      </div>
      <ul className="b01-stack" aria-label={c.listTitle(l)}>
        {pools.map((p) => {
          const r = latestRow(p);
          return (
            <li key={p.id} className="b01-card" data-b01-pool={p.id}>
              <p><a href={poolHref(query, p.id)}><Id v={p.id} /></a> · {c.versionOf(l, p.latest, p.versions.length)} · <Period l={l} start={r.start} end={r.end} /></p>
              <p className="b01-badges"><StateBadge l={l} state={r.state} />{p.calculation !== "withdrawn" && <CalcBadge l={l} state={p.calculation} />}</p>
              {r.superseded && <p className="b01-muted">{c.superseded(l)}</p>}
              {p.calculation === "not_ready" && <p className="b01-muted">{c.notCalculatedWhy(l)}</p>}
              <div><p className="b01-muted">{c.colAmounts(l)}</p><Amounts l={l} p={p} /></div>
              <div><p className="b01-muted">{c.colCurrent(l)}</p><Current l={l} p={p} /></div>
            </li>
          );
        })}
      </ul>
      <p className="b01-muted b01-text">{c.amountsNote(l)}</p>
      <p className="b01-count" role="status">{next ? c.shownMore(l, pools.length) : c.shownEnd(l, pools.length)}</p>
      {moreFailed && <p className="b01-error" role="alert">{c.moreFailed(l)}</p>}
      {next && <Button busy={more} onClick={onMore}>{c.more(l)}</Button>}
    </section>
  );
}
