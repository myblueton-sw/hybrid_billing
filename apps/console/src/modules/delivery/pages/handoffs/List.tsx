import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { Denied, SignedOut } from "../../../../shared/state-view/SignedOut";
import { StateView } from "../../../../shared/state-view/StateView";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { loadExports, loadPeriods, problemOf, type ExportList, type ExportRow, type Problem, type Reader, type ReadyRow } from "./api";
import { chosenPeriod, fileHref, invoicesHref, listHref, orphanCount, scopeOf, shownExports } from "./model";
import { useHandoffCopy } from "./copy";
import { ConfirmAction, DownloadMenu, GenerateAction } from "./Actions";
import { DocumentBadge, Ltr, Money, StateBadge } from "./Parts";

export type ListPhase = { kind: "loading" } | { kind: "no_run" } | { kind: "loaded"; period: string; list: ExportList } | { kind: "problem"; problem: Problem };
export type ListWidth = "wide" | "narrow";

const go = (href: string) => { location.hash = href; };

export type Context = { l: Locale; api: AdminClient; csrf: string; user: string; names: ReadonlyMap<string, string>; revision: () => Promise<string>; query: URLSearchParams };

const nameOf = (names: ReadonlyMap<string, string>, id: string) => names.get(id) ?? id;

export function ScopeBar({ l, query, periods, busy, onRefresh }: { l: Locale; query: URLSearchParams; periods: string[]; busy: boolean; onRefresh: () => void }) {
  const { t } = useHandoffCopy();
  const scope = scopeOf(query);
  return (
    <div className="i03-scope" role="group" aria-label={t(l, "scopeLabel")}>
      {periods.length > 0 && (
        <label className="i03-field">
          <span>{t(l, "month")}</span>
          <select value={scope.period && periods.includes(scope.period) ? scope.period : ""} onChange={(e) => go(listHref(query, { period: e.target.value || null, customer: null }))}>
            <option value="">{t(l, "latestMonth", { period: periods[0] })}</option>
            {periods.map((p) => <option key={p} value={p}>{p}</option>)}
          </select>
        </label>
      )}
      <div className="i03-scope-end">
        <Button onClick={onRefresh} busy={busy}>{t(l, "refresh")}</Button>
      </div>
    </div>
  );
}

export function ReadyTable({ ctx, list, period, onDone }: { ctx: Context; list: ExportList; period: string; onDone: (message: string, id: string) => void }) {
  const { l, names, query } = ctx;
  const { t, raw, readyNote } = useHandoffCopy();
  const columns: Column<ReadyRow>[] = [
    { key: "customer", header: t(l, "colCustomer"), label: t(l, "colCustomer"), rowHeader: true, col: "i03-c-name", cell: (r) => <span dir="auto">{nameOf(names, r.customer)}</span> },
    { key: "document", header: t(l, "colDocument"), label: t(l, "colDocument"), col: "i03-c-id", cell: (r) => <span className="i03-id"><Ltr v={r.document} /></span> },
    { key: "total", header: t(l, "colTotal"), label: t(l, "colTotal"), kind: "amount", col: "i03-c-money", cell: (r) => <Money l={l} amount={r.total} currency={r.currency} /> },
    { key: "action", header: t(l, "colActions"), label: t(l, "colActions"), col: "i03-c-action", cell: (r) => (
      <GenerateAction l={l} api={ctx.api} row={r} revision={ctx.revision} customer={nameOf(names, r.customer)} onDone={onDone} />
    ) },
  ];
  return (
    <section className="i03-block" aria-labelledby="i03-ready-title">
      <h2 id="i03-ready-title">{t(l, "readyTitle", { period })}</h2>
      {list.ready_state !== "available" ? <p className="i03-text">{readyNote(l, list.ready_state)}</p>
        : list.ready.length === 0 ? <p className="i03-text"><Fill text={raw(l, "noReady")} values={{ link: <a href={invoicesHref(query)}>{t(l, "invoicesLink")}</a> }} /></p>
        : <DataTable id="i03-ready" l={l} label={t(l, "readyTitle", { period })} columns={columns} rows={list.ready} rowKey={(r) => r.document} className="i03-table" />}
    </section>
  );
}

export function FilesTable({ ctx, list, period, width, onDone }: { ctx: Context; list: ExportList; period: string; width: ListWidth; onDone: (message: string) => void }) {
  const { l, names, query } = ctx;
  const { t } = useHandoffCopy();
  const [showOrphaned, setShowOrphaned] = useState(false);
  const rows = shownExports(list.exports, showOrphaned);
  const hidden = orphanCount(list.exports);
  const actions = (r: ExportRow) => (
    <span className="i03-actions">
      {!r.orphaned && <ConfirmAction l={l} api={ctx.api} row={r} user={ctx.user} revision={ctx.revision} onDone={onDone} />}
      <DownloadMenu l={l} row={r} csrf={ctx.csrf} />
    </span>
  );
  const columns: Column<ExportRow>[] = [
    { key: "customer", header: t(l, "colCustomer"), label: t(l, "colCustomer"), rowHeader: true, col: "i03-c-name", cell: (r) => (
      <span className="i03-lines">
        <a href={fileHref(r.export, query)} dir="auto">{nameOf(names, r.customer)}</a>
        <span className="i03-id"><Ltr v={r.document} /></span>
      </span>
    ) },
    { key: "total", header: t(l, "colTotal"), label: t(l, "colTotal"), kind: "amount", col: "i03-c-money", cell: (r) => <Money l={l} amount={r.total} currency={r.currency} /> },
    { key: "rows", header: t(l, "colRows"), label: t(l, "colRows"), kind: "num", col: "i03-c-rows", cell: (r) => <Ltr v={r.rows} /> },
    { key: "state", header: t(l, "colState"), label: t(l, "colState"), col: "i03-c-state", cell: (r) => <StateBadge l={l} state={r.state} /> },
    { key: "generated", header: t(l, "colGenerated"), label: t(l, "colGenerated"), col: "i03-c-who", cell: (r) => <span className="i03-lines"><Ltr v={r.generated_by} /><span className="i03-muted"><Ltr v={r.generated_at} /></span></span> },
    { key: "confirmed", header: t(l, "colConfirmed"), label: t(l, "colConfirmed"), col: "i03-c-who", cell: (r) => r.confirmed_by ? <span className="i03-lines"><Ltr v={r.confirmed_by} /><span className="i03-muted"><Ltr v={r.confirmed_at ?? ""} /></span></span> : <span className="i03-muted">{t(l, "notConfirmed")}</span> },
    { key: "document", header: t(l, "colDocState"), label: t(l, "colDocState"), col: "i03-c-doc", cell: (r) => <DocumentBadge l={l} state={r.document_state} /> },
    { key: "actions", header: t(l, "colActions"), label: t(l, "colActions"), col: "i03-c-action", cell: actions },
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
      <p className="i03-rights i03-text">{t(l, "rights")}</p>
      <ScopeBar l={l} query={query} periods={periods ?? []} busy={phase.kind === "loading"} onRefresh={refresh} />
      {notice && <p className="i03-notice" role="status">{notice}</p>}
      {phase.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loading")} />
        : phase.kind === "problem" ? <ListProblem l={l} problem={phase.problem} onRetry={refresh} />
        : phase.kind === "no_run" ? <section className="i03-block"><p className="i03-text">{t(l, "noRun")}</p></section>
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
