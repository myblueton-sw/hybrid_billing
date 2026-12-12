import { DataTable, type Column } from "../../../../shared/table/DataTable";
import type { Locale } from "../../../../shared/types";
import type { ContractTrace, Trace, View } from "./contract";
import { applicationState, billingLabel, c, holdKind, holdState, kindLabel, modeLabel, reversalState, revisionState } from "./copy";
import { appliedRows, referenceRows, reversalRows, scopeRows, sourceRows, summaryOf, type AppliedRow, type ExternalRow, type HoldRow, type ReversalRow, type ScopeRow, type SourceRow } from "./model";
import { ContractCell, Empty, Failures, MoneyText, Named, Period, QuantityText, Section, Word, ltr } from "./Parts";

type Props = { l: Locale; trace: Trace; contracts: ContractTrace[]; lang: string };

const labelled = <R,>(columns: Column<R>[]): Column<R>[] => columns.map((col) => ({ ...col, label: typeof col.header === "string" ? col.header : undefined }));

const href = (path: string, lang: string) => `#/${path}${lang ? `?lang=${lang}` : ""}`;

function CoverageCell({ l, row }: { l: Locale; row: ScopeRow }) {
  switch (row.coverage) {
    case "applied":
      return <span className="b10-strong">{c.appliedCount(l, row.applications.length)}{row.more ? ` · ${c.moreExist(l)}` : ""}</span>;
    case "none":
      return <span>{c.noneApplied(l)}</span>;
    case "failed":
      return <span className="b10-strong">{c.notRead(l)}</span>;
    case "not-applicable":
      return <span className="b10-muted" title={c.notApplicableWhy(l)}>{c.notApplicable(l)}</span>;
    case "scope-failed":
      return <span className="b10-strong">{c.scopeFailed(l)}</span>;
    default:
      return <span className="b10-muted">{c.notApplicable(l)}</span>;
  }
}

function scopeColumns(l: Locale): Column<ScopeRow>[] {
  return [
    { key: "contract", header: c.contract(l), rowHeader: true, col: "b10-col-name", cell: (r) => <ContractCell l={l} contract={r.contract} id={r.contract.id} /> },
    {
      key: "component", header: c.component(l), col: "b10-col-name",
      cell: (r) => r.component
        ? <Named name={kindLabel(l, r.component.kind)} id={r.component.id} sub={r.multiple ? <>{c.instance(l)} {ltr(r.instance)}</> : undefined} />
        : <span className="b10-named"><span className="b10-strong">{r.coverage === "scope-failed" ? c.scopeFailed(l) : c.noScope(l)}</span>{r.coverage === "no-scope" && <span className="b10-sub">{c.noScopeWhy(l)}</span>}</span>,
    },
    { key: "billing", header: c.billing(l), cell: (r) => (r.component ? <Word text={billingLabel(l, r.component.billing)} raw={r.component.billing} /> : <span className="b10-muted">{c.notRecorded(l)}</span>) },
    {
      key: "period", header: c.scopePeriod(l),
      cell: (r) => r.revision ? <span className="b10-named"><Period l={l} from={r.revision.from} to={r.revision.effective_to || r.revision.to} /><span className="b10-sub">{c.revision(l, r.revision.number)} · <Word text={revisionState(l, r.revision.state)} raw={r.revision.state} /></span></span> : <span className="b10-muted">{c.notApplicable(l)}</span>,
    },
    { key: "applied", header: c.applied(l), cell: (r) => <CoverageCell l={l} row={r} /> },
    {
      key: "amount", header: c.appliedAmount(l), kind: "amount",
      cell: (r) => r.totals.length ? <span className="b10-stack">{r.totals.map((x) => <MoneyText key={x.currency} l={l} amount={x.amount} currency={x.currency} />)}</span> : <span className="b10-muted">—</span>,
    },
  ];
}

function appliedColumns(l: Locale): Column<AppliedRow>[] {
  return [
    { key: "contract", header: c.contract(l), rowHeader: true, col: "b10-col-name", cell: (r) => <ContractCell l={l} contract={r.contract} id={r.application.scope.contract} /> },
    { key: "component", header: c.component(l), cell: (r) => <Named name="" id={r.application.scope.component} sub={<>{c.instance(l)} {ltr(r.application.scope.instance)}</>} /> },
    { key: "period", header: c.period(l), cell: (r) => <Period l={l} from={r.application.start} to={r.application.end} /> },
    { key: "how", header: c.how(l), show: "wide", cell: (r) => <Word text={modeLabel(l, r.application.mode)} raw={r.application.mode} /> },
    { key: "state", header: c.state(l), cell: (r) => <Word text={applicationState(l, r.application.state)} raw={r.application.state} /> },
    { key: "quantity", header: c.quantity(l), kind: "num", show: "wide", cell: (r) => <QuantityText l={l} value={r.application.quantity} /> },
    {
      key: "amount", header: c.amount(l), kind: "amount",
      cell: (r) => (
        <span className="b10-stack">
          <MoneyText l={l} amount={r.application.amount} currency={r.application.currency} />
          {r.application.reversed_amount && r.application.reversed_amount !== "0" && <span className="b10-sub">{c.reversedPart(l)} <MoneyText l={l} amount={r.application.reversed_amount} currency={r.application.currency} /></span>}
        </span>
      ),
    },
    { key: "calculation", header: c.calculation(l), kind: "id", show: "wide", cell: (r) => (r.application.calculation ? ltr(r.application.calculation) : <span className="b10-muted">{c.notStated(l)}</span>) },
  ];
}

export function LedgerPanel({ l, trace, contracts, lang }: Props) {
  const rows = scopeRows(contracts, trace.today);
  const applied = appliedRows(trace, contracts);
  const summary = summaryOf(rows, contracts);
  return (
    <>
      <Section id="b10-scope" title={c.scopeTitle(l)} lead={c.scopeLead(l)} count={c.scopeShown(l, contracts.length, rows.filter((r) => r.component).length, trace.contractsMore)}>
        <DataTable id="b10-scope-table" l={l} label={c.scopeTitle(l)} columns={labelled(scopeColumns(l))} rows={rows} rowKey={(r) => r.key} className="b10-table" />
      </Section>
      <Section id="b10-applied" title={c.appliedTitle(l)} count={applied.length ? c.shown(l, applied.length, rows.some((r) => r.more)) : undefined}>
        {applied.length ? (
          <DataTable id="b10-applied-table" l={l} label={c.appliedTitle(l)} columns={labelled(appliedColumns(l))} rows={applied} rowKey={(r) => r.application.id} className="b10-table" />
        ) : (
          <Empty id="b10-applied-empty" title={c.emptyApplied(l)} text={c.emptyAppliedText(l)} why={summary.billable > 0 ? c.emptyAppliedWhy(l) : undefined}
            action={<a href={href("billing-runs", lang)}>{c.openBillRuns(l)}</a>} />
        )}
      </Section>
    </>
  );
}

function sourceColumns(l: Locale): Column<SourceRow>[] {
  return [
    { key: "source", header: c.source(l), rowHeader: true, col: "b10-col-name", cell: (r) => <Named name="" id={r.id} sub={r.contracts.map((x) => x.name || x.id).join(", ")} /> },
    { key: "capacity", header: c.capacity(l), kind: "amount", cell: (r) => (r.source ? <MoneyText l={l} amount={r.source.amount} currency={r.source.currency} /> : <span className="b10-strong">{c.notRead(l)}</span>) },
    { key: "used", header: c.used(l), kind: "amount", cell: (r) => (r.source ? <MoneyText l={l} amount={r.source.used_amount} currency={r.source.currency} /> : <span className="b10-muted">—</span>) },
    {
      key: "held", header: c.held(l),
      cell: (r) => r.holders.length
        ? <ul className="b10-list">{r.holders.map((x) => (
            <li key={x.application}>
              <Named name={x.customer} id={x.application} sub={x.start ? <Period l={l} from={x.start} to={x.end} /> : undefined} />
              <MoneyText l={l} amount={x.amount} currency={r.source?.currency ?? ""} />
            </li>
          ))}</ul>
        : <span className="b10-muted">—</span>,
    },
  ];
}

export function SourcePanel({ l, trace, contracts, lang }: Props) {
  const rows = sourceRows(trace, contracts);
  return (
    <Section id="b10-sources" title={c.sourcesTitle(l)} lead={c.sourcesLead(l)} count={rows.length ? c.shown(l, rows.length, false) : undefined}>
      {rows.length ? (
        <DataTable id="b10-sources-table" l={l} label={c.sourcesTitle(l)} columns={labelled(sourceColumns(l))} rows={rows} rowKey={(r) => r.id} className="b10-table" />
      ) : (
        <Empty id="b10-sources-empty" title={c.emptySources(l)} text={c.emptySourcesText(l)} action={<a href={href("billing-runs", lang)}>{c.openBillRuns(l)}</a>} />
      )}
    </Section>
  );
}

function reversalColumns(l: Locale): Column<ReversalRow>[] {
  return [
    { key: "contract", header: c.contract(l), rowHeader: true, col: "b10-col-name", cell: (r) => <ContractCell l={l} contract={r.contract} id={r.application.scope.contract} /> },
    { key: "reversal", header: c.reversal(l), kind: "id", cell: (r) => ltr(r.reversal.id) },
    { key: "of", header: c.ofCharge(l), cell: (r) => <Named name="" id={r.application.id} sub={<Period l={l} from={r.application.start} to={r.application.end} />} /> },
    { key: "state", header: c.state(l), cell: (r) => <Word text={reversalState(l, r.reversal.state)} raw={r.reversal.state} /> },
    { key: "quantity", header: c.quantity(l), kind: "num", show: "wide", cell: (r) => <QuantityText l={l} value={r.reversal.quantity} /> },
    { key: "amount", header: c.amount(l), kind: "amount", cell: (r) => <MoneyText l={l} amount={r.reversal.amount} currency={r.application.currency} /> },
    { key: "approver", header: c.approvedBy(l), show: "wide", cell: (r) => (r.reversal.approver ? ltr(r.reversal.approver) : <span className="b10-muted">—</span>) },
  ];
}

export function ReversalPanel({ l, trace, contracts, lang }: Props) {
  const { rows, failed } = reversalRows(trace, contracts);
  const notes = [...(failed.length ? [c.detailsFailed(l, failed.length)] : []), ...(trace.detailsCapped ? [c.detailsCapped(l)] : [])];
  return (
    <Section id="b10-reversals" title={c.reversalsTitle(l)} lead={c.reversalsLead(l)} count={rows.length ? c.shown(l, rows.length, trace.detailsCapped) : undefined}>
      <Failures items={notes} />
      {rows.length ? (
        <DataTable id="b10-reversals-table" l={l} label={c.reversalsTitle(l)} columns={labelled(reversalColumns(l))} rows={rows} rowKey={(r) => r.reversal.id} className="b10-table" />
      ) : (
        <Empty id="b10-reversals-empty" title={c.emptyReversals(l)} text={c.emptyReversalsText(l)} action={<a href={href("billing-runs", lang)}>{c.openBillRuns(l)}</a>} />
      )}
    </Section>
  );
}

function externalColumns(l: Locale): Column<ExternalRow>[] {
  return [
    { key: "contract", header: c.contract(l), rowHeader: true, col: "b10-col-name", cell: (r) => <ContractCell l={l} contract={r.contract} id={r.contract.id} /> },
    { key: "reference", header: c.reference(l), cell: (r) => (r.application.reference ? <bdi>{r.application.reference}</bdi> : <span className="b10-muted">{c.notStated(l)}</span>) },
    { key: "component", header: c.component(l), show: "wide", cell: (r) => <Named name="" id={r.application.scope.component} sub={<>{c.instance(l)} {ltr(r.application.scope.instance)}</>} /> },
    { key: "period", header: c.period(l), cell: (r) => <Period l={l} from={r.application.start} to={r.application.end} /> },
    { key: "state", header: c.state(l), cell: (r) => <Word text={applicationState(l, r.application.state)} raw={r.application.state} /> },
    { key: "amount", header: c.amount(l), kind: "amount", cell: (r) => <MoneyText l={l} amount={r.application.amount} currency={r.application.currency} /> },
  ];
}

function holdColumns(l: Locale): Column<HoldRow>[] {
  return [
    { key: "contract", header: c.contract(l), rowHeader: true, col: "b10-col-name", cell: (r) => <ContractCell l={l} contract={r.contract} id={r.contract.id} /> },
    { key: "hold", header: c.hold(l), cell: (r) => <Named name={holdKind(l, r.hold.kind)} id={r.hold.id} /> },
    { key: "component", header: c.component(l), show: "wide", cell: (r) => <Named name="" id={r.hold.scope.component} sub={<>{c.instance(l)} {ltr(r.hold.scope.instance)}</>} /> },
    { key: "period", header: c.period(l), cell: (r) => (r.hold.start ? <Period l={l} from={r.hold.start} to={r.hold.end} /> : <span className="b10-muted">{c.notStated(l)}</span>) },
    { key: "state", header: c.state(l), cell: (r) => <Word text={holdState(l, r.hold.state)} raw={r.hold.state} /> },
    { key: "reason", header: c.reason(l), show: "wide", cell: (r) => (r.hold.reason ? ltr(r.hold.reason) : <span className="b10-muted">—</span>) },
    { key: "count", header: c.seen(l), kind: "num", show: "wide", cell: (r) => ltr(String(r.hold.count)) },
  ];
}

export function ReferencePanel({ l, contracts, lang }: Props) {
  const { externals, holds, failed, more } = referenceRows(contracts);
  const notes = failed.map((f) => c.readFailed(l, f.what === "externals" ? c.externalsTitle(l) : c.holdsTitle(l), f.contract.name || f.contract.id));
  return (
    <>
      <Failures items={notes} />
      <Section id="b10-externals" title={c.externalsTitle(l)} lead={c.externalsLead(l)} count={externals.length ? c.shown(l, externals.length, more) : undefined}>
        {externals.length ? (
          <DataTable id="b10-externals-table" l={l} label={c.externalsTitle(l)} columns={labelled(externalColumns(l))} rows={externals} rowKey={(r) => r.application.id} className="b10-table" />
        ) : (
          <Empty id="b10-externals-empty" title={c.emptyExternals(l)} text={c.emptyExternalsText(l)} action={<a href={href("contracts", lang)}>{c.openContracts(l)}</a>} />
        )}
      </Section>
      <Section id="b10-holds" title={c.holdsTitle(l)} lead={c.holdsLead(l)} count={holds.length ? c.shown(l, holds.length, more) : undefined}>
        {holds.length ? (
          <DataTable id="b10-holds-table" l={l} label={c.holdsTitle(l)} columns={labelled(holdColumns(l))} rows={holds} rowKey={(r) => `${r.contract.id}/${r.hold.id}`} className="b10-table" />
        ) : (
          <Empty id="b10-holds-empty" title={c.emptyHolds(l)} text={c.emptyHoldsText(l)} />
        )}
      </Section>
    </>
  );
}

export function TracePanel({ view, ...props }: Props & { view: View }) {
  if (view === "partial") return <SourcePanel {...props} />;
  if (view === "reversals") return <ReversalPanel {...props} />;
  if (view === "references") return <ReferencePanel {...props} />;
  return <LedgerPanel {...props} />;
}
