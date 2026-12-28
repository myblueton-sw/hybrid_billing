import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import type { Run } from "./runs-api";
import { dueOf, monthHref, readyCount } from "./runs-model";
import { c } from "./runs-copy";
import { MarginShort, MoneyLines, RunBadge, Sentence, when } from "./RunParts";

export function RunList({ l, runs, next, query, exact, more, moreFailed, onMore }: {
  l: Locale; runs: readonly Run[]; next: string; query: URLSearchParams; exact: boolean; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  const closing = `#/closing${query.get("lang") ? "?lang=" + query.get("lang") : ""}`;
  if (runs.length === 0) {
    return (
      <section className="b08r-empty" aria-labelledby="b08r-empty-title">
        <h2 id="b08r-empty-title">{c.emptyTitle(l)}</h2>
        <p>{c.emptyText(l)}</p>
        <p><a href={closing}>{c.closingLink(l)}</a></p>
      </section>
    );
  }
  const anyClosed = runs.some((r) => r.status === "closed");
  const columns: Column<Run>[] = [
    { key: "period", header: c.colPeriod(l), label: c.colPeriod(l), rowHeader: true, cell: (r) => <a href={monthHref(r.period, query)}><bdi dir="ltr">{r.period}</bdi></a> },
    { key: "status", header: c.colStatus(l), label: c.colStatus(l), cell: (r) => <RunBadge l={l} status={r.status} /> },
    { key: "ready", header: c.colReady(l), label: c.colReady(l), cell: (r) => c.readyOf(l, readyCount(r), r.customers) },
    { key: "charge", header: c.colCharge(l), label: c.colCharge(l), kind: "amount", cell: (r) => <MoneyLines l={l} money={r.adjustmentBlocked?[]:r.adjusted??r.charge} exact={exact} /> },
    { key: "margin", header: c.colMargin(l), label: c.colMargin(l), show: "wide", cell: (r) => <MarginShort l={l} margins={r.margin} exact={exact} /> },
    { key: "pending", header: c.colPending(l), label: c.colPending(l), kind: "num", show: "wide", cell: (r) => (r.approvalsPending ? <bdi dir="ltr">{r.approvalsPending}</bdi> : c.none(l)) },
    { key: "due", header: c.colDue(l), label: c.colDue(l), kind: "date", show: "wide", cell: (r) => <bdi dir="ltr">{when(dueOf(r, "approve"))}</bdi> },
  ];
  if (anyClosed) columns.push({ key: "invoiced", header: c.colInvoiced(l), label: c.colInvoiced(l), show: "wide", cell: (r) => (r.status === "closed" ? c.invoicedOf(l, r.counts.invoiced, r.customers) : "—") });
  return (
    <section className="b08r-list" aria-labelledby="b08r-list-title">
      <h2 id="b08r-list-title">{c.listLabel(l)}</h2>
      <p className="b08r-muted"><Sentence text={c.openNext(l)} link={<a href={closing}>{c.closingLink(l)}</a>} /></p>
      <DataTable id="b08r-runs" l={l} label={c.listLabel(l)} columns={columns} rows={runs} rowKey={(r) => r.period} />
      <p className="b08r-count" role="status">{next ? c.shownMore(l, runs.length) : c.shownEnd(l, runs.length)}</p>
      {moreFailed && <p className="b08r-error-line" role="alert">{c.moreFailed(l)}</p>}
      {next && <Button busy={more} onClick={onMore}>{c.older(l)}</Button>}
    </section>
  );
}
