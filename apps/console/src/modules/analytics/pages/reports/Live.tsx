import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient } from "../../../../service/context";
import { lc } from "../../../../shared/list/list-copy";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { loadRuns } from "../../../calculation/pages/billing-runs/runs-api";
import { problemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";
import { loadList } from "../../../organizations/pages/customer-hub/hub-api";
import { loadReport, providerNone, reportOf, reportPath, type Dimension, type Report, type Reader, type Row } from "./api";
import { billRunHref, billRunsHref, homeHref, currentMonth, drillHref, drillTabs, fxRecordsHref, legacyOf, marginShown, reportHref, scopeOf, tabKeys, tabs } from "./model";
import { useReportCopy } from "./copy";
import { FxEquation, FxTable, Ltr, MarginTable, MonthList, RowLink, TotalsBlock, Fill, type Named } from "./Parts";
import { AdjustmentSummary } from "./AdjustmentSummary";
import "./reports.css";

export const items = [
  "R01:page:heading", "R01:scope:from", "R01:scope:to", "R01:scope:customer", "R01:scope:provider", "R01:notice", "R01:tabs", "R01:totals:final", "R01:totals:provisional",
  "R01:table:margin", "R01:table:fx", "R01:months", "R01:detail:drill", "R01:detail:fx", "R01:detail:run", "R01:state:loading", "R01:state:empty", "R01:state:failed", "R01:state:denied",
];

type Phase = { kind: "loading" } | { kind: "loaded"; scopeKey: string; source: Reader; report: Report & { partial: boolean } } | { kind: "problem"; problem: Problem };
type Options = { customers: { id: string; name: string }[]; more: boolean; providers: { id: string; recorded: boolean }[] };

const go = (href: string) => { location.hash = href; };

export default function ReportsLive({ locale: l, params, onState, onDirty }: { locale: Locale; params: URLSearchParams; onState: (s: string, i: string[]) => void; onDirty: (d: boolean) => void }) {
  const c = useReportCopy();
  const api = useAdminClient();
  const reader = useMemo<Reader>(() => ({ read: (path) => api.read(path) }), [api]);
  const [newest, setNewest] = useState<string | null>(null);
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [options, setOptions] = useState<Options>({ customers: [], more: false, providers: [] });
  const [turn, setTurn] = useState(0);
  const [typed, setTyped] = useState("");
  const view = params.get("view") ?? "";
  const legacy = legacyOf(view);
  useEffect(() => onDirty(false), [onDirty]);
  useEffect(() => {
    let live = true;
    loadRuns(reader).then(
      (page) => { if (live) setNewest(page.runs.map((r) => r.period).sort().at(-1) ?? currentMonth(new Date())); },
      () => { if (live) setNewest(currentMonth(new Date())); },
    );
    loadList(reader, { period: "", q: "", type: "", after: "" }).then(
      (page) => { if (live) setOptions((o) => ({ ...o, customers: page.rows.map((r) => ({ id: r.id, name: r.name })), more: !!page.next })); },
      () => undefined,
    );
    return () => { live = false; };
  }, [reader]);
  const scope = newest ? scopeOf(params, newest) : null;
  const key = scope ? reportPath(scope.query) : "";
  const seq = useRef(0);
  useEffect(() => {
    if (!scope) return;
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    loadReport(reader, scope.query).then(
      (report) => { if (mine === seq.current) setPhase({ kind: "loaded", scopeKey:key, source:reader, report }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    const providerQuery = { ...scope.query, by: "provider" as Dimension, provider: "", after: "" };
    reader.read(reportPath(providerQuery)).then(
      (body) => { if (mine === seq.current) setOptions((o) => ({ ...o, providers: [...new Map(reportOf(body).rows.map((r) => [r.key, { id: r.key, recorded: r.recorded }])).values()] })); },
      () => undefined,
    );
  }, [key, reader, turn]);
  const selected = params.get("row") ?? "";
  const report = phase.kind === "loaded" && phase.scopeKey===key && phase.source===reader ? phase.report : null;
  const by = scope?.query.by ?? "month";
  const selectedRow = report?.rows.find((r) => `${r.basis}:${r.key}` === selected) ?? null;
  useEffect(() => {
    onState(JSON.stringify({ screen: "R01", read: "reports_margin", status: phase.kind === "problem" ? phase.problem.kind : phase.kind, by, legacy, query: scope?.query ?? null,
      rows: report ? report.rows.map((r) => [r.basis, r.key, r.figures.candidates]) : [], months: report ? report.months.map((m) => [m.period, m.state]) : [], selected }), items);
  }, [onState, phase, by, legacy, key, selected]);
  const lastFocus = useRef("");
  const closeDetail = useCallback(() => {
    lastFocus.current = selected;
    go(reportHref(params, { row: null }));
  }, [params, selected]);
  useEffect(() => {
    if (selected || !lastFocus.current) return;
    document.getElementById(`r01-open-${lastFocus.current}`)?.focus();
    lastFocus.current = "";
  }, [selected]);
  return (
    <section className="r01-screen" data-layout="containers" data-detail={selectedRow ? "open" : undefined} aria-label={c.t(l, "pageLabel")}>
      <h2 className="visually-hidden">{c.t(l, "heading")}</h2>
      <form className="r01-scope" aria-label={c.t(l, "scopeLabel")} onSubmit={(e) => e.preventDefault()}>
        <label>{c.t(l, "from")}
          <input type="month" value={scope?.query.from ?? ""} max={scope?.query.to} onChange={(e) => e.target.value && go(reportHref(params, { from: e.target.value }))} />
        </label>
        <label>{c.t(l, "to")}
          <input type="month" value={scope?.query.to ?? ""} onChange={(e) => e.target.value && go(reportHref(params, { to: e.target.value }))} />
        </label>
        <label>{c.t(l, "customer")}
          <select value={scope?.query.customer ?? ""} onChange={(e) => go(reportHref(params, { customer: e.target.value }))}>
            <option value="">{c.t(l, "allCustomers")}</option>
            {scope?.query.customer && !options.customers.some((o) => o.id === scope.query.customer) && <option value={scope.query.customer}>{scope.query.customer}</option>}
            {options.customers.map((o) => <option key={o.id} value={o.id}>{o.name || o.id}</option>)}
          </select>
        </label>
        {options.more && (
          <label className="r01-typed">{c.t(l, "customerId")}
            <input value={typed} dir="ltr" onChange={(e) => setTyped(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter" && typed) go(reportHref(params, { customer: typed.trim() })); }} />
            <span className="r01-meta">{c.t(l, "customersMore", { n: options.customers.length })}</span>
          </label>
        )}
        <label>{c.t(l, "provider")}
          <select value={scope?.query.provider ?? ""} onChange={(e) => go(reportHref(params, { provider: e.target.value }))}>
            <option value="">{c.t(l, "allProviders")}</option>
            {options.providers.filter((p) => p.recorded).map((p) => <option key={p.id} value={p.id}>{p.id}</option>)}
            {options.providers.some((p) => !p.recorded) && <option value={providerNone}>{c.t(l, "providerNone")}</option>}
          </select>
        </label>
        {(scope?.query.customer || scope?.query.provider || params.has("from") || params.has("to") || typed) &&
          <Button variant="ghost" onClick={() => {
            setTyped("");
            go(reportHref(params, { from: null, to: null, provider: null, customer: null }));
          }}>{lc.clear(l)}</Button>}
      </form>
      {scope?.shortened && <p className="r01-meta" role="status">{c.t(l, "rangeTooLong", { to: scope.query.to })}</p>}
      <details className="r01-about">
        <summary>{c.t(l, "about")}</summary>
        <p className="r01-notice">{c.t(l, "notice")}</p>
        <p>{c.t(l, "aboutCost")}</p>
        <p>{c.t(l, "aboutCharge")}</p>
        {report && <p className="r01-meta"><Ltr v={report.amountBasis} /> · <Ltr v={report.costRule} /> · {c.t(l, "asOf", { time: report.asOf })}</p>}
      </details>
      {scope && report && !report.partial && by==="month" && report.by==="month" && !scope.query.provider &&
        <AdjustmentSummary key={key+":"+turn} reader={reader} report={report} customer={scope.query.customer} l={l}/>}
      {scope && <p className="r01-basis">
        {l==="ko"?"아래 마진 분석은 조정 전 기준입니다.":l==="ar"?"تحليل الهامش أدناه قبل التسويات.":"The margin analysis below excludes adjustments."}{" "}
        <a href={billRunHref(scope.query.to, params)}>
          {l==="ko"?"조정 후 월별 청구 보기":l==="ar"?"الفوترة بعد التسويات":"Monthly billing after adjustments"} · <bdi>{scope.query.to}</bdi> · <bdi>{scope.query.customer ? options.customers.find(o => o.id === scope.query.customer)?.name || scope.query.customer : c.t(l, "allCustomers")}</bdi>
        </a>
      </p>}
      <nav className="tab-list r01-tabs" aria-label={c.t(l, "tabsLabel")}>
        {tabs.map((t) => <a key={t} href={reportHref(params, { view: t })} aria-current={t === by ? "page" : undefined}>{c.t(l, tabKeys[t])}</a>)}
      </nav>
      {legacy === "later" && <p className="r01-meta" role="status">{c.t(l, "legacyLater")}</p>}
      {legacy === "terms" && <p className="r01-meta" role="status"><Fill text={c.t(l, "legacyTerms")} values={{ link: <a href={homeHref(params)}>{c.t(l, "legacyTermsLink")}</a> }} /></p>}
      {legacy === "recognition" && <p className="r01-meta" role="status"><Fill text={c.t(l, "legacyRecognition")} values={{ link: <a href={billRunsHref(params)}>{c.t(l, "legacyRecognitionLink")}</a> }} /></p>}
      {phase.kind === "loading" ? (
        <p className="r01-meta" role="status" aria-busy="true">{c.t(l, "loading")}</p>
      ) : phase.kind === "problem" ? (
        phase.problem.kind === "signed-out" ? <SignedOut l={l} /> : phase.problem.kind === "denied" ? (
          <Denied l={l} id="r01-denied" target={c.t(l, "pageLabel")} error={phase.problem.error} onRecheck={() => setTurn((n) => n + 1)} />
        ) : (
          <section className="r01-block" role="alert" aria-labelledby="r01-failed-title">
            <h3 id="r01-failed-title">{c.t(l, "failedTitle")}</h3>
            <p>{c.t(l, "failedText")}</p>
            <Button onClick={() => setTurn((n) => n + 1)}>{c.t(l, "retry")}</Button>
            <TechnicalRef l={l} code={phase.problem.kind === "failed" ? phase.problem.code : "unsupported_command"} />
          </section>
        )
      ) : report && <ReportView l={l} report={report} by={by} params={params} selected={selected} onClose={closeDetail} />}
    </section>
  );
}

export function ReportView({ l, report, by, params, selected, onClose }: { l: Locale; report: Report & { partial: boolean }; by: Dimension; params: URLSearchParams; selected: string; onClose: () => void }) {
  const c = useReportCopy();
  const selectedRow = report.rows.find((r) => `${r.basis}:${r.key}` === selected) ?? null;
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { if (selectedRow) heading.current?.focus(); }, [selected]);
  const label = (row: Row) => (by === "customer" ? row.name || row.key : by === "provider" ? (row.recorded ? row.key : c.t(l, "providerNone")) : row.key);
  const named = (rows: readonly Row[]): Named[] => rows.map((row) => {
    const id = `${row.basis}:${row.key}`;
    return {
      row,
      name: (
        <>
          <RowLink l={l} href={reportHref(params, { row: id })} id={id} current={id === selected} basis={row.basis}>
            {by === "provider" && !row.recorded ? label(row) : <Ltr v={label(row)} />}
          </RowLink>
          {by === "customer" && row.name && <span className="r01-meta r01-id"><Ltr v={row.key} /></span>}
        </>
      ),
    };
  });
  const showMargin = marginShown([report.totals.final, report.totals.provisional]);
  const waived = report.months.flatMap((m) => m.waivedLive ?? []);
  return (
    <div className="r01-layout">
      <div className="r01-main">
        {report.partial && <p className="r01-meta" role="status">{c.t(l, "partial", { n: report.rows.length })} {c.t(l, "totalsAsOf", { time: report.asOf })}</p>}
        <div className="r01-strip">
          <TotalsBlock l={l} basis="final" figures={report.totals.final} showMargin={showMargin} />
          <TotalsBlock l={l} basis="provisional" figures={report.totals.provisional} showMargin={showMargin} waived={waived} />
        </div>
        <MonthList l={l} months={report.months} />
        {report.rows.length === 0 ? (
          <p className="r01-empty">{c.t(l, "noMatch")}</p>
        ) : (
          <>
            <section className="r01-block" aria-labelledby="r01-margin-title">
              <h3 id="r01-margin-title">{c.t(l, "marginHead")}</h3>
              {!showMargin && <p className="r01-meta">{c.t(l, "marginHidden")}</p>}
              <MarginTable l={l} by={by} rows={named(report.rows)} showMargin={showMargin} caption={`${c.t(l, tabKeys[by])}: ${c.t(l, "marginHead")}`} />
            </section>
            <details className="r01-block report-fx" open={report.rows.some(row => row.figures.fx.length > 0) || undefined}>
              <summary>{c.t(l, "fxHead")}</summary>
              <FxTable l={l} by={by} rows={named(report.rows)} caption={`${c.t(l, tabKeys[by])}: ${c.t(l, "fxHead")}`} />
            </details>
          </>
        )}
      </div>
      {selectedRow && (
        <aside className="r01-detail" aria-labelledby="r01-detail-title">
          <p className="r01-close"><button type="button" className="r01-link" onClick={onClose}>{c.t(l, "close")}</button></p>
          <h3 id="r01-detail-title" ref={heading} tabIndex={-1}>{c.t(l, "detailLabel", { name: label(selectedRow) })} · {c.t(l, selectedRow.basis === "final" ? "final" : "provisionalHead")}</h3>
          <ul className="r01-drill">
            {drillTabs(by).map((t) => <li key={t}><a href={drillHref(params, selectedRow, by, t)}>{c.t(l, tabKeys[t])}</a></li>)}
          </ul>
          {selectedRow.figures.fx.map((e) => <FxEquation key={`${e.source}:${e.currency}`} l={l} e={e} basis={selectedRow.basis} />)}
          {selectedRow.figures.fx.length === 0 && <p className="r01-meta">{c.t(l, "costFx")}</p>}
          {by === "month" && (
            <p><a href={billRunHref(selectedRow.key, params)}>{c.t(l, "runLink", { month: selectedRow.key })}</a> <span className="r01-meta">{c.t(l, "runNote")}</span></p>
          )}
          {selectedRow.figures.fx.length > 0 && <p><a href={fxRecordsHref(params)}>{c.t(l, "fxLink")}</a> <span className="r01-meta">{c.t(l, "fxRights")}</span></p>}
        </aside>
      )}
    </div>
  );
}
