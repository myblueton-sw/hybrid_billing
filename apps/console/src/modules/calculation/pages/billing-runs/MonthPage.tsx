import { operationsSuffix } from "../../../../shared/scope-query";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { loadRun, type Reader, type Row, type RunDetail } from "./runs-api";
import { lc } from "../../../../shared/list/list-copy";
import { detailSections, dueOf, mergeRows, monthHref, rowReady, standingOf, statusCounts, type DetailSection } from "./runs-model";
import { problemOf, type Problem } from "./runs-read";
import { blockerText, c, rowStatusLabel, sectionLabel, stageLabel } from "./runs-copy";
import { Fill, Ltr, MarginInline, MarginShort, when, MarginTable, MoneyLines, RowBadge, RunBadge, Sentence, Stepper } from "./RunParts";
import { CloseActions } from "./CloseActions";
import { BillingWorkspace } from "./BillingWorkspace";
import SourceEvidence from "./SourceEvidence";

type Phase = { kind: "loading" } | { kind: "loaded"; detail: RunDetail; at: string } | { kind: "problem"; problem: Problem };

export type MonthProps = {
  onDirty: (dirty: boolean) => void;
  tools?: ReactNode;
  l: Locale; api: AdminClient; reader: Reader; period: string; params: URLSearchParams; query: URLSearchParams; section: DetailSection | null; viewer: string; exact: boolean;
  names: ReadonlyMap<string, string>; onReview: (review: string) => void;
};

export const rowTitle = (row: Row, names: ReadonlyMap<string, string>) => (row.customer && names.get(row.customer)) || row.name || row.contract;

export function Summary({ l, detail, exact, lang, context = "" }: { l: Locale; detail: RunDetail; exact: boolean; lang: string; context?: string }) {
  const run = detail.run;
  const approvalDue = run.approvalsPending > 0 ? dueOf(run, "approve") : "";
  return (
    <section className="b08r-summary" aria-labelledby="b08r-summary-title">
      <h2 id="b08r-summary-title">{l === "ko" ? "전체 고객 합계" : l === "ar" ? "إجماليات جميع العملاء" : "Totals for all customers"}</h2>
      <div className="b08r-summary-grid">
        <div className="b08r-tile">
          <h3>{c.chargeHead(l)}</h3>
          <p className="b08r-kpi"><MoneyLines l={l} money={run.adjustmentBlocked?[]:run.adjusted??run.charge} exact={exact} /></p>
        </div>
        <div className="b08r-tile">
          <h3 className="sr-only">{c.costMarginHead(l)}</h3>
          <MarginTable l={l} margins={run.margin} exact={exact} />
        </div>
        {(run.waived.length > 0 || run.counts.waived > 0) && <div className="b08r-tile">
          <h3>{c.waivedHead(l)}</h3>
          {run.waived.length === 0 ? <p className="b08r-muted">{run.counts.waived > 0 ? <Fill text={c.waivedNoAmount(l)} values={{ n: <Ltr v={run.counts.waived} /> }} /> : c.waivedNone(l)}</p> : <><p className="b08r-kpi"><MoneyLines l={l} money={run.waived} exact={exact} /></p><p className="b08r-muted">{c.waivedNote(l)}</p></>}
        </div>}
        <div className="b08r-tile">
          <h3>{c.pendingHead(l)}</h3>
          <p>{run.approvalsPending ? c.pendingSome(l, run.approvalsPending) : c.pendingNone(l)}</p>
          {approvalDue && <p className="b08r-due">{c.colDue(l)} <bdi dir="ltr">{when(approvalDue)}</bdi></p>}
          {run.approvalsPending > 0 && <p><a href={`#/approvals?view=pending${lang ? "&lang=" + lang : ""}${context}`}>{c.decideLink(l)}</a></p>}
        </div>
      </div>
      <div className="b08r-readiness">
        <h3 className="sr-only">{c.customersHead(l)}</h3>
        <p className="b08r-ready"><strong>{c.readyToClose(l, detail.rows.filter(rowReady).length, run.customers)}</strong></p>
        <details className="run-counts">
        <summary>{c.customersHead(l)}</summary>
        {run.waived.length === 0 && run.counts.waived === 0 && <p className="b08r-muted">{c.waivedNone(l)}</p>}
        <ul className="b08r-counts">
          {statusCounts(run).map((g) => <li key={g.status}><span>{rowStatusLabel(l, g.status)}</span> <bdi dir="ltr">{g.count}</bdi></li>)}
        </ul>
        </details>
      </div>
      {run.blockers.length > 0 && (
        <>
          <h3>{c.monthBlockers(l)}</h3>
          <ul className="b08r-blockers">{run.blockers.map((b) => <li key={b.code + b.period}><Fill text={blockerText(l, b.code)} values={{ period: <Ltr v={b.period} /> }} /></li>)}</ul>
        </>
      )}
    </section>
  );
}

function firstBlocker(l: Locale, row: Row): ReactNode {
  const s = standingOf(row);
  switch (s.kind) {
    case "held":
      return row.held ? <Fill text={c.heldBecause(l)} values={{ stage: stageLabel(l, row.held.stage), reason: <Ltr v={row.held.reason || "—"} /> }} /> : rowStatusLabel(l, "held");
    case "blocker":
      return <>{blockerText(l, s.code)}{s.more > 0 && <> <Ltr v={`(+${s.more})`} /></>}</>;
    case "waiting":
      return c.standWaiting(l);
    case "request":
      return c.standRequest(l);
    case "not_calculated":
      return c.standNotCalculated(l);
    case "ready":
      return <span className="b08r-muted">{c.none(l)}</span>;
  }
}

export function MonthPage({ onDirty, tools, l, api, reader, period, params, query, section, viewer, exact, names, onReview }: MonthProps) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const [message, setMessage] = useState("");
  const [detailsOpen, setDetailsOpen] = useState(!!section);
  const [evidence, setEvidence] = useState("");
  const seq = useRef(0);
  const focusRow = useRef("");
  const lang = query.get("lang") ?? "";
  const [search,setSearch] = useState("");
  const [status,setStatus] = useState("");
  const t = (ko:string,en:string,ar:string) => l==="ko" ? ko : l==="ar" ? ar : en;
  const selected = params.get("row") ?? "";
  const customer = params.get("customer") ?? "";
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    loadRun(reader, period).then(
      (detail) => { if (mine === seq.current) setPhase({ kind: "loaded", detail, at: new Date().toISOString() }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, period, turn]);
  useEffect(() => { if (section) setDetailsOpen(true); }, [section]);
  useEffect(() => {
    if (!selected && focusRow.current) {
      const id = focusRow.current;
      focusRow.current = "";
      requestAnimationFrame(() => document.getElementById(`b08r-row-${id}`)?.focus());
    }
  }, [selected]);
  const report = useCallback((r: string) => setEvidence(r), []);
  const loaded = phase.kind === "loaded" ? phase.detail : null;
  const row = loaded?.rows.find((r) => r.contract === selected && (!customer || customer === r.customer));
  useEffect(() => {
    onReview(JSON.stringify({ phase: "bill-run-month", period, status: phase.kind === "problem" ? phase.problem.kind : phase.kind, run: loaded?.run.status ?? null,
      rows: loaded?.rows.map((r) => [r.contract, r.status, r.blockers]) ?? [], selected: row?.contract ?? null, section: detailsOpen ? (section ?? "inputs") : null, evidence: detailsOpen ? evidence : null }));
  }, [onReview, period, phase, loaded, row, section, detailsOpen, evidence]);
  const changed = (text: string) => { setMessage(text); setTurn((n) => n + 1); };
  const loadMore = () => {
    if (!loaded || !loaded.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadRun(reader, period, loaded.next).then(
      (page) => { if (mine === seq.current) { setPhase({ kind: "loaded", at: phase.kind === "loaded" ? phase.at : "", detail: { run: page.run, rows: mergeRows(loaded.rows, page.rows), next: page.next } }); setMore("idle"); } },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  const back = monthHref("", query, {months:"all"});
  const closingHref = `#/closing?${query}`;
  const notes = (
    <div className="b08r-notes">
      <p id="b08r-exact-note">{c.exactNote(l)}</p>
      {loaded && <p>{c.basisNote(l)}</p>}
    </div>
  );
  const head = (
    <div className="b08r-month-head">
      <div className="mw-bar">
        <div className="b08r-title-row">
          <h2 id="b08r-month-title"><bdi dir="ltr">{period}</bdi></h2>
          {loaded && <RunBadge l={l} status={loaded.run.status} />}
          <a href={back}>{c.back(l)}</a>
        </div>
        {tools}
      </div>
      <details><summary>{t("마감 단계와 권한","Closing stages and permissions","مراحل الإقفال والصلاحيات")}</summary>
      {loaded && phase.kind === "loaded" && <p className="b08r-muted">{c.readAt(l)} <bdi dir="ltr">{phase.at.replace("T", " ").slice(0, 19)} UTC</bdi></p>}
      {loaded && <Stepper l={l} status={loaded.run.status} />}
      <p className="b08r-rights">{c.rights(l)}</p>
      </details>
    </div>
  );
  const details = (
    <details className="b08r-month-details" open={detailsOpen} onToggle={(e) => setDetailsOpen((e.currentTarget as HTMLDetailsElement).open)}>
      <summary><span className="b08r-summary-title">{c.detailsHead(l)}</span></summary>
      <p className="b08r-muted">{c.detailsHint(l)}</p>
      <nav className="b08r-sections" aria-label={c.sectionLabel(l)}>
        {detailSections.map((s) => (
          <a key={s} href={monthHref(period, params, { view: s })} aria-current={(section ?? "inputs") === s ? "true" : undefined}>{sectionLabel(l, s)}</a>
        ))}
      </nav>
      {detailsOpen && <SourceEvidence locale={l} params={params} view={section ?? "inputs"} base={`#/billing-runs/${encodeURIComponent(period)}`} onReview={report} />}
    </details>
  );
  if (phase.kind === "loading") return <div className="b08r-month">{head}<StateView l={l} evidence={{ kind: "loading" }} note={c.loadingMonth(l)} />{notes}</div>;
  if (phase.kind === "problem") {
    const p = phase.problem;
    return (
      <div className="b08r-month">
        {head}
        {p.kind === "signed-out" ? <SignedOut l={l} /> : p.kind === "denied" ? <Denied l={l} id="b08r-denied" target={c.fill(c.monthTitle(l), { period })} error={p.error} onRecheck={() => setTurn((n) => n + 1)} /> : p.kind === "missing" ? (
          <section className="b08r-empty" aria-labelledby="b08r-norun-title">
            <h2 id="b08r-norun-title"><Fill text={c.noRunTitle(l)} values={{ period: <Ltr v={period} /> }} /></h2>
            <p><Sentence text={c.noRunText(l)} link={<a href={closingHref}>{c.closingLink(l)}</a>} /></p>
          </section>
        ) : (
          <section className="b08r-failed" role="alert" aria-labelledby="b08r-failed-title">
            <h2 id="b08r-failed-title">{c.failedTitle(l)}</h2>
            <p>{c.failedText(l)}</p>
            <Button onClick={() => setTurn((n) => n + 1)}>{c.retry(l)}</Button>
            <TechnicalRef l={l} code={p.code} />
          </section>
        )}
        {notes}
        {details}
      </div>
    );
  }
  const detail = phase.detail;
  const run = detail.run;
  const filtered = !!(customer || status || search.trim());
  const visible = detail.rows.filter(r => (!customer || customer === r.customer) && (!status || status === r.status) &&
    [rowTitle(r,names),r.name,r.contract,r.customer].some(v => v?.toLowerCase().includes(search.trim().toLowerCase())));
  const select = (target: Row) => monthHref(period, params, {
    row: target.contract,
    customer: customer && target.customer ? target.customer : null,
  });
  const columns: Column<Row>[] = [
    { key: "customer", header: c.colCustomer(l), label: c.colCustomer(l), rowHeader: true, col: "b08r-c-customer", cell: (r) => (
      <a id={`b08r-row-${r.contract}`} className="b08r-row-link" href={select(r)} aria-current={r.contract === selected ? "true" : undefined} title={rowTitle(r, names)}>
        <span className="b08r-name" dir="auto">{rowTitle(r, names)}</span>
        {r.name && rowTitle(r, names) !== r.name && <span className="b08r-sub" dir="auto">{r.name}</span>}
      </a>
    ) },
    { key: "status", header: c.colStatus(l), label: c.colStatus(l), col: "b08r-c-status", cell: (r) => <RowBadge l={l} status={r.status} /> },
    { key: "amount", show: "wide", header: c.colCharge(l), label: c.colCharge(l), kind: "amount", col: "b08r-c-money", cell: (r) => <MoneyLines l={l} money={r.adjustmentBlocked?[]:r.adjusted??r.charge} exact={exact} /> },
    { key: "margin", show: "wide", header: c.colMargin(l), label: c.colMargin(l), kind: "amount", col: "b08r-c-margin", cell: (r) => r.charge.length ? <MarginShort l={l} margins={r.margin} exact={exact} /> : <span className="b08r-muted">—</span> },
    { key: "charge", show: "narrow", header: c.colChargeMargin(l), label: c.colChargeMargin(l), kind: "amount", col: "b08r-c-money", cell: (r) => (
      <span className="b08r-lines">
        <MoneyLines l={l} money={r.adjustmentBlocked?[]:r.adjusted??r.charge} exact={exact} />
        {r.charge.length > 0 && <span className="b08r-muted b08r-cell-margin"><MarginInline l={l} margins={r.margin} exact={exact} /></span>}
      </span>
    ) },
    { key: "blockers", header: c.colBlockers(l), label: c.colBlockers(l), col: "b08r-c-blockers", cellClass: () => "b08r-col-blockers", cell: (r) => firstBlocker(l, r) },
  ];
  const monthOnly = monthHref(period, params, { row: null });
  const blocking = detail.rows.filter((r) => !rowReady(r)).map((r) => ({ contract: r.contract, title: rowTitle(r, names), href: select(r), held: standingOf(r).kind === "held" }));
  return (
    <div className="b08r-month" data-detail={row ? "open" : "closed"}>
      {!row && head}
      {message && <p className="b08r-notice" role="status">{message}</p>}
      {row ? <>
        <div className="mw-bar bill-switch">
          <a href={monthOnly} onClick={() => {
            if (!visible.includes(row)) {
              setSearch("");
              setStatus("");
            }
            focusRow.current = selected;
          }}><span aria-hidden="true">{l==="ar"?"→":"←"}</span> {t("고객 목록","Customer list","قائمة العملاء")}</a>
          <select aria-label={c.colCustomer(l)} value={selected} onChange={e => {
            const target = detail.rows.find(r => r.contract === e.target.value);
            if (target) location.hash = select(target);
          }}>
            {detail.rows.map(r=><option key={r.contract} value={r.contract}>{rowTitle(r,names)} · {r.contract}</option>)}
          </select>
          <details className="month-controls">
            <summary>{t("청구월 변경 및 마감 정보","Change month and view closing details","تغيير الشهر وتفاصيل الإقفال")}</summary>
            {head}
            {notes}
          </details>
        </div>
        <BillingWorkspace key={row.contract} {...{l,api,reader,names,viewer,query,exact,onDirty,row,run}} title={rowTitle(row,names)} onChanged={changed}/>
      </> : <>
        <Summary context={operationsSuffix(query)} l={l} detail={detail} exact={exact} lang={lang} />
        <section className="b08r-table-area" aria-labelledby="b08r-table-title">
          <div className="mw-bar">
            <h2 id="b08r-table-title">{c.tableLabel(l)}</h2>
            {customer && <bdi>{names.get(customer) || customer}</bdi>}
            <input id="run-customer-search" type="search" aria-label={c.colCustomer(l)} placeholder={t("조회된 고객·계약 검색","Search loaded customers or contracts","بحث في العملاء والعقود المحمّلة")} value={search} onChange={e=>setSearch(e.target.value)}/>
            <select value={status} aria-label={c.colStatus(l)} onChange={e=>setStatus(e.target.value)}>
              <option value="">{t("모든 상태","All statuses","كل الحالات")}</option>
              {statusCounts(run).map(g=><option key={g.status} value={g.status}>{rowStatusLabel(l,g.status)}</option>)}
            </select>
            {filtered && <Button variant="ghost" onClick={() => {
              setSearch("");
              setStatus("");
              if (customer) location.hash = monthHref(period, params, { customer: null });
              document.getElementById("run-customer-search")?.focus();
            }}>{lc.clear(l)}</Button>}
          </div>
          {detail.rows.length === 0 ? (
            <p><Sentence text={c.noRows(l)} link={<a href={closingHref}>{c.closingLink(l)}</a>} /></p>
          ) : (
            <>
              <p className="b08r-count" role="status">
                {visible.length ? lc.shown(l, visible.length, !!detail.next) : detail.next
                  ? t("불러온 목록에 일치하는 항목이 없습니다. 더 불러올 수 있습니다.", "No matches in the loaded rows. More rows are available.", "لا توجد نتائج مطابقة في الصفوف المحمّلة. تتوفر صفوف إضافية.")
                  : lc.noMatch(l)}
              </p>
              {visible.length > 0 && <DataTable id="b08r-customers" l={l} label={c.tableLabel(l)} columns={columns} rows={visible} rowKey={(r) => r.contract} isSelected={(r) => r.contract === selected} className="b08r-wide-table" />}
              {more === "failed" && <p className="b08r-error-line" role="alert">{c.moreFailed(l)}</p>}
              {detail.next && <Button busy={more === "busy"} onClick={loadMore}>{c.moreRows(l)}</Button>}
            </>
          )}
        </section>
        </>}
      {!row && notes}
      {!row && <CloseActions l={l} api={api} run={run} viewer={viewer} lang={lang} onChanged={changed} blocking={blocking} partial={!!detail.next} />}
      {details}
    </div>
  );
}
