import { lc } from "../../../../shared/list/list-copy";
import { PeriodPicker } from "../../../../shared/controls/PeriodPicker";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { BeforeDraft, reviewRows } from "./BeforeDraft";
import { loadRuns } from "../../../calculation/pages/billing-runs/runs-api";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { loadDocuments, loadRunRows, problemOf, type DraftReader, type Documents, type Problem, type Reader, type RunRead, type Summary } from "./api";
import { approvedTotals, customerName, customersOf, detailHref, draftsHref, listHref, periodsOf, runLinkOf, scopeOf, shownRows, withName } from "./model";
import { useInvoiceCopy } from "./copy";
import { Amount, ChargeLink, ReviewBadge, RunCell } from "./Parts";
import { loadCorrections, type CorrectionRead } from "./corrections-api";
import { correctionsHref, markerOf } from "./corrections-model";
import { useCorrectionCopy } from "./corrections-copy";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

function Marker({ l, read, draft }: { l: Locale; read: CorrectionRead | null | undefined; draft: string }) {
  const { marker } = useCorrectionCopy();
  const m = markerOf(read ?? null, draft);
  if (!m) return null;
  return m === "pending" ? <StatusBadge tone="info"><span data-i01-marker={m}>{marker(l, m)}</span></StatusBadge> : <span className="i01-corr-marker" data-i01-marker={m}>{marker(l, m)}</span>;
}

export type ListPhase = { kind: "loading" } | { kind: "loaded"; docs: Documents } | { kind: "problem"; problem: Problem };
export type ListWidth = "wide" | "narrow";

const go = (href: string) => { location.hash = href; };

function invoicePeriods(rows: Summary[], runs: string[], requested: string) {
  return [...new Set([...periodsOf(rows), ...runs, requested].filter(Boolean))].sort().reverse();
}

export function ScopeBar({ l, query, docs, busy, onRefresh, runPeriods = [], run, names }: { run?: RunRead | null; names?: ReadonlyMap<string, string>; runPeriods?: string[]; l: Locale; query: URLSearchParams; docs: Documents | null; busy: boolean; onRefresh: () => void }) {
  const { t } = useInvoiceCopy();
  const scope = scopeOf(query);
  const rows = docs?.rows ?? [];
  const periods = invoicePeriods(rows, runPeriods, scope.period);
  const period = scope.period || periods[0] || "";
  const customers = customersOf(rows, period);
  const operations = query.get("practice") === "1";
  if (operations && docs && run?.kind === "loaded" && run.run.period === period && !run.partial) {
    const seen = new Set(customers.map(c => c.id));
    for (const { customer } of reviewRows(docs, run)) {
      if (seen.has(customer)) continue;
      seen.add(customer);
      customers.push({ id: customer, name: names?.get(customer) || customer });
    }
    customers.sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
  }
  if (scope.customer && docs && !customers.some(c => c.id === scope.customer)) return (
    <div className="i01-scope">
      <p><bdi>{period}</bdi> · <bdi>{scope.customer}</bdi></p>
      <a href={listHref(query, {customer:null})}>{l === "ko" ? "모든 고객 보기" : l === "ar" ? "عرض كل العملاء" : "Show all customers"}</a>
      <RefreshButton onClick={onRefresh} busy={busy}>{t(l, "refresh")}</RefreshButton>
    </div>
  );
  return (
    <div className="i01-scope" role="group" aria-label={t(l, "scopeLabel")}>
      {periods.length > 0 && (
        <div className="i01-field">
          <span>{t(l, "month")}</span>
          <PeriodPicker l={l} label={t(l, "month")} value={scope.period} periods={periods} resolved={periods[0]}
            automatic={t(l, "latestMonth", { period: periods[0] })}
            onChange={period => go(listHref(query, { period: period || null, customer: null }))} />
        </div>
      )}
      {customers.length > 1 ? (
        <label className="i01-field">
          <span>{t(l, "customer")}</span>
          <select value={customers.some((c) => c.id === scope.customer) ? scope.customer : ""} onChange={(e) => go(listHref(query, { customer: e.target.value || null }))}>
            <option value="">{t(l, "allCustomers", { n: customers.length })}</option>
            {customers.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
      ) : customers.length === 1 ? (
        <p className="i01-scope-text" dir="auto">{t(l, "oneCustomer", { name: customers[0].name })}</p>
      ) : null}
      {operations && (scope.customer || scope.period) &&
        <Button onClick={() => go(listHref(query, { customer: null, period: null }))}>{lc.clear(l)}</Button>}
      <div className="i01-scope-end">
        <RefreshButton onClick={onRefresh} busy={busy}>{t(l, "refresh")}</RefreshButton>
      </div>
    </div>
  );
}

function Stacked({ l, rows, run, query, corrections }: { l: Locale; rows: Summary[]; run: RunRead | null; query: URLSearchParams; corrections?: CorrectionRead | null }) {
  const { t } = useInvoiceCopy();
  return (
    <ul className="i01-stack">
      {rows.map((r) => (
        <li key={r.draft} className="i01-stack-item">
          <a className="i01-name" href={detailHref(r.draft, query)} dir="auto">{customerName(r)}</a>
          <details className="i01-reference"><summary>{l==="ko"?"문서 번호":l==="ar"?"رقم المستند":"Document ID"}</summary><bdi className="i01-id" dir="ltr">{r.draft}</bdi></details>
          <div className="i01-stack-line">
            <ReviewBadge l={l} row={r} />
            <Amount amount={r.total} currency={r.currency} />
          </div>
          <Marker l={l} read={corrections} draft={r.draft} />
          <div className="i01-stack-line">
            <RunCell l={l} link={runLinkOf(run, r.contract)} />
          </div>
          <ChargeLink l={l} row={r} query={query} />
        </li>
      ))}
    </ul>
  );
}

export function ListTable({ l, docs, run, query, width, onRefresh, corrections, runPeriods = [] }: { runPeriods?: string[]; l: Locale; docs: Documents; run: RunRead | null; query: URLSearchParams; width: ListWidth; onRefresh?: () => void; corrections?: CorrectionRead | null }) {
  const { t } = useInvoiceCopy();
  const { c: cc } = useCorrectionCopy();
  const scope = scopeOf(query);
  const period = scope.period || invoicePeriods(docs.rows, runPeriods, "")[0] || "";
  const customer = scope.customer;
  const rows = shownRows(docs.rows, period, customer);
  const sums = approvedTotals(rows);
  const columns: Column<Summary>[] = [
    { key: "customer", header: t(l, "colCustomer"), label: t(l, "colCustomer"), rowHeader: true, col: "i01-c-name", cellClass: () => "i01-cell-name", cell: (r) => (
      <span className="i01-lines">
        <a className="i01-name" href={detailHref(r.draft, query)} title={customerName(r)} dir="auto">{customerName(r)}</a>
        <details className="i01-reference"><summary>{l==="ko"?"문서 번호":l==="ar"?"رقم المستند":"Document ID"}</summary><bdi className="i01-id" dir="ltr">{r.draft}</bdi></details>
      </span>
    ) },
    { key: "review", header: t(l, "colReview"), label: t(l, "colReview"), col: "i01-c-review", cell: (r) => <span className="i01-lines"><ReviewBadge l={l} row={r} /><Marker l={l} read={corrections} draft={r.draft} /></span> },
    { key: "total", header: t(l, "colTotal"), label: t(l, "colTotal"), kind: "amount", col: "i01-c-money", cell: (r) => <Amount amount={r.total} currency={r.currency} /> },
    { key: "run", header: t(l, "colRun"), label: t(l, "colRun"), col: "i01-c-run", cell: (r) => <RunCell l={l} link={runLinkOf(run, r.contract)} short /> },
    { key: "charge", header: t(l, "colCharge"), label: t(l, "colCharge"), col: "i01-c-charge", cellClass: () => "i01-cell-wrap", cell: (r) => <ChargeLink l={l} row={r} query={query} /> },
  ];
  if (docs.count === 0) return (
    <section className="i01-block" aria-labelledby="i01-empty-title">
      <h2 id="i01-empty-title">{t(l, "awaitingDraft")}</h2>
      {scope.customer && <p><bdi>{period}</bdi> · <bdi>{scope.customer}</bdi></p>}
      <p className="i01-text">{t(l, "noDocuments")}</p>
      <div className="i01-empty-actions">
        <a href={draftsHref(query)}>{t(l, "openDrafts")}</a>
        {onRefresh && <RefreshButton onClick={onRefresh}>{t(l, "refresh")}</RefreshButton>}
      </div>
    </section>
  );
  return (
    <section className="i01-block i01-table-area" aria-labelledby="i01-table-title">
      <div className="i01-list-heading">
        <h2 id="i01-table-title">{t(l, "tableLabel", { period })}</h2>
        <a href={draftsHref(query)}>{t(l, "openDrafts")}</a>
      </div>
      {run?.kind === "failed" || run?.kind === "denied" ? <p className="i01-muted i01-text">{t(l, "runReadFailed")}</p> : null}
      {corrections && corrections.kind !== "loaded" ? <p className="i01-muted i01-text" data-i01-markers="unknown">{cc(l, "markersUnknown")}</p> : null}
      {corrections?.kind === "loaded" && period ? <p><a href={correctionsHref(query, period)}>{cc(l, "monthLink", { period })}</a></p> : null}
      {rows.length === 0 ? <p>{t(l, "noRows")}</p> : width === "narrow" ? (
        <Stacked l={l} rows={rows} run={run} query={query} corrections={corrections} />
      ) : (
        <DataTable id="i01-documents" l={l} label={t(l, "tableLabel", { period })} columns={columns} rows={rows} rowKey={(r) => r.draft} className="i01-table" />
      )}
      {rows.length > 0 && <p className="i01-count" role="status">{t(l, "shownEnd", { n: rows.length })}</p>}
      {rows.length > 0 && (
        <div className="i01-totals" aria-labelledby="i01-totals-title">
          <h3 id="i01-totals-title">{t(l, "totalsHead")}</h3>
          {sums.totals.length ? (
            <p className="i01-total-lines">{sums.totals.map((m) => <Amount key={m.currency} amount={m.amount} currency={m.currency} />)}</p>
          ) : <p>{t(l, "totalsNone")}</p>}
          <p className="i01-muted i01-text">{t(l, "notCombined")}{sums.left > 0 && sums.totals.length > 0 ? " " + t(l, "totalsLeft", { n: sums.left }) : ""}</p>
        </div>
      )}
      <p className="i01-muted i01-text">{t(l, "synthetic")}</p>
    </section>
  );
}

export function ListProblem({ l, problem, onRetry }: { l: Locale; problem: Problem; onRetry: () => void }) {
  const { t } = useInvoiceCopy();
  if (problem.kind === "signed-out") return <SignedOut l={l} />;
  if (problem.kind === "denied") return <Denied l={l} id="i01-denied" target={t(l, "pageLabel")} error={problem.error} onRecheck={onRetry} />;
  return (
    <section className="i01-block" role="alert" aria-labelledby="i01-failed-title">
      <h2 id="i01-failed-title">{t(l, "failedTitle")}</h2>
      <p>{t(l, "failedText")}</p>
      <Button onClick={onRetry}>{t(l, "retry")}</Button>
      <TechnicalRef l={l} code={problem.kind === "failed" ? problem.code : "unsupported_command"} />
    </section>
  );
}

export function ListView({ l, client, reader, query, width, names, onPhase }: { l: Locale; client: DraftReader; reader: Reader; query: URLSearchParams; width: ListWidth; names: ReadonlyMap<string, string>; onPhase: (p: ListPhase, period: string, run: RunRead | null) => void }) {
  const { t } = useInvoiceCopy();
  const [phase, setPhase] = useState<ListPhase>({ kind: "loading" });
  const [run, setRun] = useState<RunRead | null>(null);
  const [corrections, setCorrections] = useState<CorrectionRead | null>(null);
  const [turn, setTurn] = useState(0);
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    loadDocuments(client).then(
      (docs) => { if (mine === seq.current) setPhase({ kind: "loaded", docs }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [client, turn]);
  const [runPeriods, setRunPeriods] = useState<string[]>([]);
  const scope = scopeOf(query);
  useEffect(() => {
    setRunPeriods([]);
    if (phase.kind !== "loaded") return;
    let live = true;
    void (async () => {
      const months: string[] = [];
      let after = "";
      for (let i = 0; live && i < 5; i++) {
        const page = await loadRuns(reader, after);
        months.push(...page.runs.map(r => r.period));
        if (!page.next || page.next === after) break;
        after = page.next;
      }
      if (live) setRunPeriods(months);
    })().catch(() => {});
    return () => { live = false; };
  }, [reader, phase]);
  const period = phase.kind === "loaded" ? scope.period || invoicePeriods(phase.docs.rows, runPeriods, "")[0] || "" : "";
  useEffect(() => {
    setRun(null);
    setCorrections(null);
    if (!period) return;
    let live = true;
    loadRunRows(reader, period).then((r) => {
      if (!live) return;
      setRun(r);
      if (r.kind === "loaded" && r.run.status === "closed") loadCorrections(reader, { period }).then((c) => { if (live) setCorrections(c); });
    });
    return () => { live = false; };
  }, [reader, period, turn]);
  useEffect(() => onPhase(phase, period, run), [onPhase, phase, period, run]);
  const named = useMemo(() => (phase.kind === "loaded" ? { ...phase.docs, rows: phase.docs.rows.map((r) => withName(r, names)) } : null), [phase, names]);
  const refresh = () => setTurn((n) => n + 1);
  const hasDocuments = named?.rows.some(row => row.period === period && (!scope.customer || row.customer_id === scope.customer));
  const review = named && run?.kind === "loaded" && run.run.period === period && <BeforeDraft l={l} docs={named} run={run} query={query} names={names} />;
  const head = named?.count === 0 && !period ? null : <ScopeBar run={run} names={names} runPeriods={runPeriods} l={l} query={query} docs={named} busy={phase.kind === "loading"} onRefresh={refresh} />;
  const rights = (
      <details className="invoice-access">
        <summary>{l==="ko"?"청구서 발행 권한":l==="ar"?"صلاحيات إصدار الفواتير":"Invoice permissions"}</summary>
        <p className="i01-rights i01-text">{t(l, "rights")}</p>
      </details>
  );
  if (phase.kind === "problem" && phase.problem.kind === "denied") {
    return <>
      <ListProblem l={l} problem={phase.problem} onRetry={refresh} />
      {rights}
    </>;
  }
  return (
    <>
      {head}
      {rights}
      {!hasDocuments && review}
      {phase.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loading")} />
        : phase.kind === "problem" ? <ListProblem l={l} problem={phase.problem} onRetry={() => setTurn((n) => n + 1)} />
        : review && !phase.docs.count && run?.kind==="loaded" && run.rows.some(r=>
          (!scope.customer || scope.customer===r.customer) && r.status!=="waived" && r.status!=="invoiced" && r.charge.length)
        ? null : <ListTable runPeriods={runPeriods} l={l} docs={named ?? phase.docs} run={run?.kind === "loaded" && run.run.period !== period ? null : run} query={query} width={width} onRefresh={refresh} corrections={corrections} />}
      {hasDocuments && review}
    </>
  );
}

