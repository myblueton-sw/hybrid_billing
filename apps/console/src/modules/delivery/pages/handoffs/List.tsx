import { lc } from "../../../../shared/list/list-copy";
import { PeriodPicker } from "../../../../shared/controls/PeriodPicker";
import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { loadExports, loadPeriods, problemOf, type ExportList, type ExportRow, type Problem, type Reader, type ReadyRow } from "./api";
import { chosenPeriod, customerOptions, fileHref, invoicesHref, listHref, orphanCount, scopeOf, shortTime, shownExports } from "./model";
import { useHandoffCopy } from "./copy";
import { FileActions, GenerateButton, GeneratePanel, generateId } from "./Actions";
import { DocumentBadge, Ltr, Money, StateBadge } from "./Parts";

export type ListPhase = { kind: "loading" } | { kind: "no_run" } | { kind: "loaded"; period: string; list: ExportList } | { kind: "problem"; problem: Problem };
export type ListWidth = "wide" | "narrow";

const go = (href: string) => { location.hash = href; };

export type Context = { l: Locale; api: AdminClient; csrf: string; user: string; names: ReadonlyMap<string, string>; revision: () => Promise<string>; query: URLSearchParams };

const nameOf = (names: ReadonlyMap<string, string>, id: string) => names.get(id) ?? id;

export function ScopeBar({ l, query, periods, names, busy, onRefresh }: { l: Locale; query: URLSearchParams; periods: string[]; names: ReadonlyMap<string, string>; busy: boolean; onRefresh: () => void }) {
  const { t } = useHandoffCopy();
  const scope = scopeOf(query);
  const customers = customerOptions(names, scope.customer);
  return (
    <div className="i03-scope" role="group" aria-label={t(l, "scopeLabel")}>
      {periods.length > 0 && (
        <div className="i03-field">
          <span>{t(l, "month")}</span>
          <PeriodPicker l={l} label={t(l, "month")} value={scope.period} periods={periods} resolved={periods[0]}
            automatic={t(l, "latestMonth", { period: periods[0] })}
            onChange={period => go(listHref(query, { period: period || null, customer: null }))} />
        </div>
      )}
      {customers.length > 0 && (
        <label className="i03-field">
          <span>{t(l, "customerFilter")}</span>
          <select value={scope.customer} onChange={(e) => go(listHref(query, { customer: e.target.value || null }))}>
            <option value="">{t(l, "allCustomers")}</option>
            {customers.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
      )}
      {query.get("practice") === "1" && (scope.customer || scope.period) &&
        <Button onClick={() => go(listHref(query, { customer: null, period: null }))}>{lc.clear(l)}</Button>}
      <div className="i03-scope-end">
        <RefreshButton onClick={onRefresh} busy={busy}>{t(l, "refresh")}</RefreshButton>
      </div>
    </div>
  );
}

export function ReadyTable({ ctx, list, period, onDone }: { ctx: Context; list: ExportList; period: string; onDone: (message: string, id: string) => void }) {
  const { l, names, query } = ctx;
  const { t, raw, readyNote } = useHandoffCopy();
  const [chosen, setChosen] = useState<string | null>(null);
  const picked = list.ready.find((r) => r.document === chosen) ?? null;
  const close = () => {
    const back = chosen;
    setChosen(null);
    if (back) setTimeout(() => document.getElementById(generateId(back))?.focus(), 0);
  };
  const columns: Column<ReadyRow>[] = [
    { key: "customer", header: t(l, "colCustomer"), label: t(l, "colCustomer"), rowHeader: true, col: "i03-r-name", cell: (r) => <span dir="auto">{nameOf(names, r.customer)}</span> },
    { key: "document", header: t(l, "colDocument"), label: t(l, "colDocument"), col: "i03-r-id", cell: (r) => <span className="i03-id"><Ltr v={r.document} /></span> },
    { key: "total", header: t(l, "colTotal"), label: t(l, "colTotal"), kind: "amount", col: "i03-r-money", cell: (r) => <Money l={l} amount={r.total} currency={r.currency} /> },
    { key: "action", header: t(l, "colGenerate"), label: t(l, "colGenerate"), col: "i03-r-action", cell: (r) => (
      <GenerateButton l={l} row={r} open={chosen === r.document} onOpen={() => setChosen(r.document)} />
    ) },
  ];
  return (
    <section className="i03-block" aria-labelledby="i03-ready-title">
      <h2 id="i03-ready-title">{t(l, "readyTitle", { period })}</h2>
      {list.ready_state !== "available" ? <p className="i03-text">{readyNote(l, list.ready_state)}</p>
        : list.ready.length === 0 ? <p className="i03-text"><Fill text={raw(l, "noReady")} values={{ link: <a href={invoicesHref(query)}>{t(l, "invoicesLink")}</a> }} /></p>
        : <DataTable id="i03-ready" l={l} label={t(l, "readyTitle", { period })} columns={columns} rows={list.ready} rowKey={(r) => r.document} className="i03-table" />}
      {picked && (
        <GeneratePanel key={picked.document} l={l} api={ctx.api} row={picked} revision={ctx.revision} customer={nameOf(names, picked.customer)} onClose={close}
          onDone={(message, id) => { setChosen(null); onDone(message, id); }} />
      )}
    </section>
  );
}

export function FilesTable({ ctx, list, period, width, onDone }: { ctx: Context; list: ExportList; period: string; width: ListWidth; onDone: (message: string) => void }) {
  const { l, names, query } = ctx;
  const { t } = useHandoffCopy();
  const [showOrphaned, setShowOrphaned] = useState(false);
  const rows = shownExports(list.exports, showOrphaned);
  const hidden = orphanCount(list.exports);
  const actions = (r: ExportRow) => <FileActions l={l} api={ctx.api} row={r} user={ctx.user} csrf={ctx.csrf} query={query} place="list" revision={ctx.revision} onDone={onDone} />;
  const who = (by: string | null, at: string | null) => by
    ? <span className="i03-lines"><Ltr v={by} /><span className="i03-muted"><Ltr v={shortTime(at ?? "")} /></span></span>
    : <span className="i03-muted">{t(l, "notConfirmed")}</span>;
  const columns: Column<ExportRow>[] = [
    { key: "customer", header: t(l, "colCustomer"), label: t(l, "colCustomer"), rowHeader: true, col: "i03-f-name", cell: (r) => (
      <span className="i03-lines">
        <a href={fileHref(r.export, query)} dir="auto">{nameOf(names, r.customer)}</a>
        <span className="i03-id"><Ltr v={r.document} /></span>
      </span>
    ) },
    { key: "total", header: t(l, "colTotal"), label: t(l, "colTotal"), kind: "amount", col: "i03-f-money", cell: (r) => <Money l={l} amount={r.total} currency={r.currency} /> },
    { key: "rows", header: t(l, "colRows"), label: t(l, "colRows"), kind: "num", col: "i03-f-rows", cell: (r) => <Ltr v={r.rows} /> },
    { key: "state", header: t(l, "colState"), label: t(l, "colState"), col: "i03-f-state", cell: (r) => <span className="i03-lines"><StateBadge l={l} state={r.state} /><DocumentBadge l={l} state={r.document_state} /></span> },
    { key: "who", header: t(l, "colWho"), label: t(l, "colWho"), col: "i03-f-who", cell: (r) => <span className="i03-lines">{who(r.generated_by, r.generated_at)}{who(r.confirmed_by, r.confirmed_at)}</span> },
    { key: "actions", header: t(l, "colActions"), label: t(l, "colActions"), col: "i03-f-action", cell: actions },
  ];

  return (
    <section className="i03-block i03-table-area" aria-labelledby="i03-files-title">
      <h2 id="i03-files-title">{t(l, "filesTitle", { period })}</h2>
      {hidden > 0 && (
        <label className="i03-toggle">
          <input type="checkbox" checked={showOrphaned} onChange={(e) => setShowOrphaned(e.target.checked)} />
          <span>{t(l, "showOrphaned", { n: hidden })}</span>
        </label>
      )}
      {rows.length === 0 ? <p className="i03-text">{t(l, "noFiles")}</p> : width === "narrow" ? (
        <ul className="i03-stack">
          {rows.map((r) => (
            <li key={r.export} className="i03-stack-item">
              <a href={fileHref(r.export, query)} dir="auto">{nameOf(names, r.customer)}</a>
              <span className="i03-id"><Ltr v={r.document} /></span>
              <div className="i03-stack-line"><StateBadge l={l} state={r.state} /><Money l={l} amount={r.total} currency={r.currency} /></div>
              <DocumentBadge l={l} state={r.document_state} />
              {actions(r)}
            </li>
          ))}
        </ul>
      ) : (
        <DataTable id="i03-files" l={l} label={t(l, "filesTitle", { period })} columns={columns} rows={rows} rowKey={(r) => r.export} className="i03-table" />
      )}
      {list.next && <p className="i03-muted i03-text">{t(l, "more")}</p>}
    </section>
  );
}

export function ListProblem({ l, problem, onRetry }: { l: Locale; problem: Problem; onRetry: () => void }) {
  const { t } = useHandoffCopy();
  if (problem.kind === "signed-out") return <SignedOut l={l} />;
  if (problem.kind === "denied") return <Denied l={l} id="i03-denied" target={t(l, "pageLabel")} error={problem.error} onRecheck={onRetry} />;
  return (
    <section className="i03-block" role="alert" aria-labelledby="i03-failed-title">
      <h2 id="i03-failed-title">{t(l, "failedTitle")}</h2>
      <p>{t(l, "failedText")}</p>
      <Button onClick={onRetry}>{t(l, "retry")}</Button>
      <TechnicalRef l={l} code={problem.kind === "failed" ? problem.code : "unsupported_command"} />
    </section>
  );
}

export function ListView({ ctx, reader, width, onPhase }: { ctx: Context; reader: Reader; width: ListWidth; onPhase: (p: ListPhase) => void }) {
  const { l, query } = ctx;
  const { t } = useHandoffCopy();
  const [periods, setPeriods] = useState<string[] | null>(null);
  const [phase, setPhase] = useState<ListPhase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [notice, setNotice] = useState("");
  const seq = useRef(0);
  const scope = scopeOf(query);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    loadPeriods(reader).then(
      async (found) => {
        if (mine !== seq.current) return;
        setPeriods(found);
        const period = chosenPeriod(scope, found);
        if (!period) { setPhase({ kind: "no_run" }); return; }
        const list = await loadExports(reader, period, scope.customer);
        if (mine === seq.current) setPhase({ kind: "loaded", period, list });
      },
    ).catch((error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); });
    return () => { seq.current++; };
  }, [reader, turn, scope.period, scope.customer]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => onPhase(phase), [onPhase, phase]);
  const refresh = () => setTurn((n) => n + 1);
  const done = (message: string, id?: string) => {
    setNotice(message);
    if (id) go(fileHref(id, query));
    else refresh();
  };
  return (
    <>
      <details className="task-guide">
        <summary>{l==="ko"?"다른 담당자가 확인한 뒤 다운로드할 수 있습니다":l==="ar"?"يمكن التنزيل بعد تأكيد شخص آخر":"Download after a second person confirms the file"}</summary>
        <p className="i03-rights i03-text">{t(l, "rights")}</p>
      </details>
      <ScopeBar l={l} query={query} periods={periods ?? []} names={ctx.names} busy={phase.kind === "loading"} onRefresh={refresh} />
      {notice && <p className="i03-notice" role="status">{notice}</p>}
      {phase.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loading")} />
        : phase.kind === "problem" ? <ListProblem l={l} problem={phase.problem} onRetry={refresh} />
        : phase.kind === "no_run" ? <section className="i03-block"><p className="i03-text">{t(l, scope.period ? "missingMonth" : "noRun")}</p></section>
        : (
          <>
            <ReadyTable ctx={ctx} list={phase.list} period={phase.period} onDone={done} />
            <FilesTable ctx={ctx} list={phase.list} period={phase.period} width={width} onDone={(m) => done(m)} />
            <p className="i03-muted i03-text">{t(l, "synthetic")}</p>
          </>
        )}
    </>
  );
}
