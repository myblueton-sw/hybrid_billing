import { LiveFilterForm } from "../../../../shared/controls/LiveFilterForm";
import { lc } from "../../../../shared/list/list-copy";
import { PeriodPicker } from "../../../../shared/controls/PeriodPicker";
import { useEffect, useRef, useState, type CSSProperties, type FormEvent } from "react";
import type { Locale } from "../../../../shared/types";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { loadRuns } from "../../../calculation/pages/billing-runs/runs-api";
import { problemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";
import { sourceLabel } from "../../../operations/pages/overview/home-copy";
import type { PeriodSource } from "../../../operations/pages/overview/summary-api";
import { loadList, type ListPage, type ListRow, type Reader } from "./hub-api";
import { addCustomerHref, detailHref, listColumns, listMinRem, listHref, listScope, mergeRows, needsActionOrder, periodOptions, showType, typeFilters, type ListWidth } from "./hub-model";
import { typeLabel, useHubCopy } from "./hub-copy";
import { AccountsCell, ChangeCell, ChargeCell, Ltr, NextLink, Status } from "./Parts";
import { returnFocus, SummaryPane } from "./Detail";

export type ListPhase = { kind: "loading" } | { kind: "loaded"; page: ListPage; rows: ListRow[]; next: string } | { kind: "problem"; problem: Problem };

const go = (href: string) => { location.hash = href; };

export function ScopeBar({ l, query, page, periods, busy, onRefresh }: { l: Locale; query: URLSearchParams; page: ListPage | null; periods: string[]; busy: boolean; onRefresh: () => void }) {
  const { t, raw } = useHubCopy();
  const scope = listScope(query);
  const [q, setQ] = useState(scope.q);
  const search = useRef<HTMLInputElement>(null);
  useEffect(() => setQ(scope.q), [scope.q]);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    go(listHref(query, { q: q.trim(), row: null }));
  };
  const defaultTypes = page && !scope.type ? page.types.map((x) => typeLabel(l, x)).join(", ") : "";
  return (
    <div className="o04-scope" role="group" aria-label={t(l, "scopeLabel")}>
      <div className="o04-field">
        <span>{t(l, "month")}</span>
        <PeriodPicker l={l} label={t(l, "month")} value={scope.period} periods={periodOptions(page?.period ?? "", periods)} resolved={page?.period}
          automatic={scope.period ? (l === "ko" ? "기본 월로 돌아가기" : l === "ar" ? "العودة إلى الشهر الافتراضي" : "Use default month") : t(l, "defaultMonth", { period: page?.period ?? "—" })}
          onChange={period => go(listHref(query, { period, row: null }))} />
      </div>
      <LiveFilterForm className="o04-search" role="search" onSubmit={submit}>
        <label className="o04-field">
          <span>{t(l, "search")}</span>
          <input ref={search} type="search" value={q} maxLength={128} placeholder={t(l, "searchHint")} onChange={(e) => setQ(e.target.value)} />
        </label>
      </LiveFilterForm>
      <details className="customer-types" open={!!scope.type || undefined}>
        <summary>{t(l, "show")} · {scope.type ? scope.type === "all" ? t(l, "typeAll") : typeLabel(l, scope.type) : t(l, "typeDefault")}</summary>
      <label className="o04-field">
        <span>{t(l, "show")}</span>
        <select value={scope.type} onChange={(e) => go(listHref(query, { type: e.target.value, row: null }))}>
          {typeFilters.map((f) => (
            <option key={f} value={f}>{f === "" ? (defaultTypes ? `${t(l, "typeDefault")} (${defaultTypes})` : t(l, "typeDefault")) : f === "all" ? t(l, "typeAll") : typeLabel(l, f)}</option>
          ))}
        </select>
      </label>
      </details>
      {(scope.q || scope.type || scope.period || q) && (
        <Button variant="ghost" onClick={() => {
          setQ("");
          search.current?.focus();
          go(listHref(query, { q: null, type: null, period: null, row: null }));
        }}>{lc.clear(l)}</Button>
      )}
      <div className="o04-scope-end">
        <RefreshButton onClick={onRefresh} busy={busy}>{t(l, "refresh")}</RefreshButton>
        <a className="button o04-add" data-variant="primary" href={addCustomerHref(query)}>{t(l, "addCustomer")}</a>
      </div>
      {page && (
        <p className="o04-source">
          <Fill text={raw(l, "shownBecause")} values={{ period: <Ltr v={page.period} />, source: <strong>{sourceLabel(l, page.source as PeriodSource)}</strong> }} />
        </p>
      )}
    </div>
  );
}

function CustomerAction({l,row:r,query,period}:{l:Locale;row:ListRow;query:URLSearchParams;period:string}) {
  if (!r.next && r.status==="approved") {
    const scoped=new URLSearchParams(query);
    scoped.set("period",period);
    return <a href={detailHref(r.id,scoped)}>{l==="ko"?"청구 내역 검토":l==="ar"?"مراجعة الفوترة":"Review billing"}</a>;
  }
  return <NextLink l={l} next={r.next} customer={r.id} query={query} period={period}/>;
}

function Stacked({ l, rows, page, query, withheld }: { l: Locale; rows: ListRow[]; page: ListPage; query: URLSearchParams; withheld: boolean }) {
  const { t } = useHubCopy();
  return (
    <ul className="o04-stack" aria-label={t(l, "tableLabel")}>
      {rows.map((r) => (
        <li key={r.id} className="o04-stack-item">
          <a id={`o04-row-${r.id}`} className="o04-name" href={detailHref(r.id, query)} dir="auto">{r.name || r.id}</a>
          {showType(page) && <span className="o04-muted">{typeLabel(l, r.type)}</span>}
          <div className="o04-stack-line">
            <Status l={l} status={r.status} />
            <ChargeCell l={l} row={r} withheld={withheld} quiet />
          </div>
          <CustomerAction l={l} row={r} query={query} period={page.period}/>
        </li>
      ))}
    </ul>
  );
}

export function ListTable({ l, page, rows, next, query, width, selected, more, onMore }: {
  l: Locale; page: ListPage; rows: ListRow[]; next: string; query: URLSearchParams; width: ListWidth; selected: string; more: "idle" | "busy" | "failed"; onMore: () => void;
}) {
  const { t } = useHubCopy();
  const scope = listScope(query);
  const withheld = page.omitted.includes("money");
  const ordered = needsActionOrder(rows);
  const rowHref = (id: string) => (width === "wide" ? listHref(query, { row: id }) : detailHref(id, query));
  const all: Record<string, Column<ListRow>> = {
    name: { key: "name", header: t(l, "colName"), label: t(l, "colName"), rowHeader: true, col: "o04-c-name", cellClass: () => "o04-cell-name", cell: (r) => (
      <a id={`o04-row-${r.id}`} className="o04-name" href={rowHref(r.id)} aria-current={r.id === selected ? "true" : undefined} title={r.name || r.id} dir="auto">{r.name || r.id}</a>
    ) },
    type: { key: "type", header: t(l, "colType"), label: t(l, "colType"), col: "o04-c-type", cell: (r) => typeLabel(l, r.type) },
    status: { key: "status", header: t(l, "colStatus"), label: t(l, "colStatus"), col: "o04-c-status", cell: (r) => <Status l={l} status={r.status} /> },
    next: { key: "next", header: t(l, "colNext"), label: t(l, "colNext"), col: "o04-c-next", cellClass: () => "o04-cell-next", cell: (r) => <CustomerAction l={l} row={r} query={query} period={page.period}/> },
    charge: { key: "charge", header: t(l, "colCharge", { period: page.period }), label: t(l, "colCharge", { period: page.period }), kind: "amount", col: "o04-c-money", cellClass: () => "o04-cell-charge", cell: (r) => <ChargeCell l={l} row={r} withheld={withheld} quiet /> },
    accounts: { key: "accounts", header: t(l, "colAccounts"), label: t(l, "colAccounts"), col: "o04-c-accounts", cell: (r) => <AccountsCell l={l} row={r} /> },
    change: { key: "change", header: t(l, "colChange"), label: t(l, "colChange"), kind: "amount", col: "o04-c-change", cellClass: () => "o04-cell-wrap", cell: (r) => <ChangeCell l={l} row={r} /> },
  };
  const keys = listColumns(width, !!selected, showType(page));
  const columns = keys.map((k) => all[k]);
  return (
    <section className="o04-block o04-table-area" aria-labelledby="o04-table-title" style={{ "--o04-table-min": `${listMinRem(keys)}rem` } as CSSProperties}>
      <h2 className="visually-hidden" id="o04-table-title">{t(l, "tableLabel")}</h2>
      {rows.length > 0 && <p className="o04-count" role="status">{next ? t(l, "shownOf", { n: rows.length, matched: page.matched }) : t(l, "shownEnd", { n: rows.length })}</p>}
      {rows.length === 0 ? <p role="status">{scope.q ? t(l, "noMatch", { q: scope.q }) : t(l, "noRows")}</p> : width === "narrow" ? (
        <Stacked l={l} rows={ordered} page={page} query={query} withheld={withheld} />
      ) : (
        <DataTable id="o04-customers" l={l} label={t(l, "tableLabel")} columns={columns} rows={ordered} rowKey={(r) => r.id} isSelected={(r) => r.id === selected} className="o04-table" />
      )}
      <p className="o04-muted o04-text">{t(l, "sortedNote")} {rows.some(r => r.chargeAbsent === "not_calculated") && t(l, "unknownCharge")} {t(l, "inquiriesNote")}</p>
      {next && rows.length > 0 && <p className="o04-muted">{t(l, "sortedPartial", { n: rows.length })}</p>}
      {withheld && rows.length > 0 && <p className="o04-muted">{t(l, "withheldNote")}</p>}
      {page.scan.stopped && <p className="o04-muted">{t(l, "scanStopped", { n: page.scan.scanned })}</p>}
      {more === "failed" && <p className="o04-error" role="alert">{t(l, "moreFailed")}</p>}
      {next && <Button busy={more === "busy"} onClick={onMore}>{t(l, "moreRows")}</Button>}
    </section>
  );
}

export function ListView({ l, reader, query, width, onPhase }: {
  l: Locale; reader: Reader; query: URLSearchParams; width: ListWidth; onPhase: (p: ListPhase) => void;
}) {
  const { t } = useHubCopy();
  const wide = width === "wide";
  const scope = listScope(query);
  const [phase, setPhase] = useState<ListPhase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const [periods, setPeriods] = useState<string[]>([]);
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setMore("idle");
    loadList(reader, { ...scope, after: "" }).then(
      (page) => { if (mine === seq.current) setPhase({ kind: "loaded", page, rows: page.rows, next: page.next }); },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [reader, scope.period, scope.q, scope.type, turn]);
  useEffect(() => {
    let live = true;
    loadRuns(reader).then((page) => { if (live) setPeriods(page.runs.map((r) => r.period)); }, () => undefined);
    return () => { live = false; };
  }, [reader]);
  useEffect(() => onPhase(phase), [onPhase, phase]);
  const loaded = phase.kind === "loaded" ? phase : null;
  useEffect(() => {
    if (!loaded || !returnFocus.id) return;
    const el = document.getElementById(`o04-row-${returnFocus.id}`);
    returnFocus.id = "";
    el?.focus();
  }, [loaded]);
  const selected = wide ? query.get("row") ?? "" : "";
  const loadMore = () => {
    if (!loaded || !loaded.next || more === "busy") return;
    setMore("busy");
    const mine = seq.current;
    loadList(reader, { ...scope, after: loaded.next }).then(
      (page) => {
        if (mine !== seq.current) return;
        setPhase({ kind: "loaded", page: loaded.page, rows: mergeRows(loaded.rows, page.rows), next: page.next });
        setMore("idle");
      },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  const closePane = () => {
    returnFocus.id = selected;
    go(listHref(query, { row: null }));
  };
  const head = <ScopeBar l={l} query={query} page={loaded?.page ?? null} periods={periods} busy={phase.kind === "loading"} onRefresh={() => setTurn((n) => n + 1)} />;
  if (phase.kind === "loading") return <>{head}<StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loading")} /></>;
  if (phase.kind === "problem") {
    const p = phase.problem;
    return (
      <>
        {head}
        {p.kind === "signed-out" ? <SignedOut l={l} /> : p.kind === "denied" ? <Denied l={l} id="o04-denied" target={t(l, "pageLabel")} error={p.error} onRecheck={() => setTurn((n) => n + 1)} /> : (
          <section className="o04-block" role="alert" aria-labelledby="o04-failed-title">
            <h2 id="o04-failed-title">{t(l, "failedTitle")}</h2>
            <p>{t(l, "failedText")}</p>
            <Button onClick={() => setTurn((n) => n + 1)}>{t(l, "retry")}</Button>
            <TechnicalRef l={l} code={p.kind === "failed" ? p.code : "unsupported_command"} />
          </section>
        )}
      </>
    );
  }
  return (
    <>
      {head}
      <div className="o04-split" data-detail={selected ? "open" : "closed"}>
        <ListTable l={l} page={phase.page} rows={phase.rows} next={phase.next} query={query} width={width} selected={selected} more={more} onMore={loadMore} />
        {selected && <SummaryPane key={selected} l={l} reader={reader} id={selected} query={query} onClose={closePane} />}
      </div>
    </>
  );
}

