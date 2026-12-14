import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StateView } from "../../../../shared/state-view/StateView";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import { loadExport, problemOf, type ExportDetail, type ExportLine, type Problem, type Reader } from "./api";
import { fileRole, listHref, roleOrder } from "./model";
import { useHandoffCopy } from "./copy";
import { ConfirmAction, DownloadMenu } from "./Actions";
import { ListProblem, type Context } from "./List";
import { Digest, DocumentBadge, Ltr, Money, StateBadge } from "./Parts";

export type FilePhase = { kind: "loading" } | { kind: "loaded"; detail: ExportDetail } | { kind: "missing" } | { kind: "problem"; problem: Problem };

export function FileFacts({ ctx, d, onDone }: { ctx: Context; d: ExportDetail; onDone: (message: string) => void }) {
  const { l, names } = ctx;
  const { t, raw, roleLabel } = useHandoffCopy();
  const facts: [string, ReactNode][] = [
    [t(l, "colCustomer"), <span dir="auto">{names.get(d.customer) ?? d.customer}</span>],
    [t(l, "colDocument"), <Ltr v={d.document} />],
    [t(l, "factPeriod"), <Ltr v={d.period} />],
    [t(l, "factCurrency"), <Ltr v={d.currency} />],
    [t(l, "factNet"), <Money l={l} amount={d.net} currency={d.currency} />],
    [t(l, "factTax"), <Money l={l} amount={d.tax} currency={d.currency} />],
    [t(l, "colTotal"), <Money l={l} amount={d.total} currency={d.currency} />],
    [t(l, "colState"), <StateBadge l={l} state={d.state} />],
    [t(l, "colDocState"), <DocumentBadge l={l} state={d.document_state} />],
    [t(l, "factGenerated"), <><Ltr v={d.generated_by} /> · <Ltr v={d.generated_at} /></>],
    [t(l, "factConfirmed"), d.confirmed_by ? <><Ltr v={d.confirmed_by} /> · <Ltr v={d.confirmed_at ?? ""} /></> : t(l, "notConfirmed")],
  ];
  const files = roleOrder.map((role) => ({ role, file: d.files.find((f) => fileRole(d.export, f.name) === role) })).filter((x) => x.file);
  return (
    <div className="i03-file-grid">
      <section className="i03-block" aria-labelledby="i03-facts-title">
        <h2 id="i03-facts-title"><Fill text={raw(l, "factsTitle")} values={{ id: <Ltr v={d.export} /> }} /></h2>
        <dl className="i03-facts">{facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
        <div className="i03-actions">
          <ConfirmAction l={l} api={ctx.api} row={d} user={ctx.user} revision={ctx.revision} onDone={onDone} />
          <DownloadMenu l={l} row={d} csrf={ctx.csrf} />
        </div>
      </section>
      <section className="i03-block" aria-labelledby="i03-filelist-title">
        <h2 id="i03-filelist-title">{t(l, "filesHead")}</h2>
        <table className="i03-plain">
          <thead><tr><th scope="col">{t(l, "colFile")}</th><th scope="col" className="i03-num">{t(l, "colSize")}</th><th scope="col">SHA-256</th></tr></thead>
          <tbody>
            {files.map(({ role, file }) => (
              <tr key={role}>
                <th scope="row"><span className="i03-lines"><span>{roleLabel(l, role)}</span><span className="i03-id"><Ltr v={file!.name} /></span></span></th>
                <td className="i03-num"><Ltr v={file!.bytes} /></td>
                <td><Digest v={file!.sha256} /></td>
              </tr>
            ))}
          </tbody>
        </table>
        <details className="i03-evidence">
          <summary>{t(l, "evidence")}</summary>
          <dl className="i03-facts">
            {([["evGenerator", d.generator], ["evSchema", d.schema], ["evProfile", `${d.profile} r${d.profile_revision}`], ["evData", d.data_digest], ["evInputs", d.inputs_digest],
              ["evDocument", d.document_digest], ["evContract", d.contract]] as const).map(([k, v]) => <div key={k}><dt>{t(l, k)}</dt><dd><code className="i03-digest-full"><Ltr v={v} /></code></dd></div>)}
            {files.map(({ role, file }) => <div key={role}><dt>{roleLabel(l, role)}</dt><dd><code className="i03-digest-full"><Ltr v={file!.sha256} /></code></dd></div>)}
          </dl>
        </details>
      </section>
    </div>
  );
}

export function Reconciliation({ ctx, d }: { ctx: Context; d: ExportDetail }) {
  const { l } = ctx;
  const { t, raw } = useHandoffCopy();
  const columns: Column<ExportLine>[] = [
    { key: "row", header: t(l, "colRow"), label: t(l, "colRow"), rowHeader: true, kind: "id", cell: (r) => <Ltr v={r.row} /> },
    { key: "product", header: t(l, "colProduct"), label: t(l, "colProduct"), cell: (r) => <span dir="auto">{r.product}</span> },
    { key: "tax_code", header: t(l, "colTaxCode"), label: t(l, "colTaxCode"), kind: "id", cell: (r) => <Ltr v={r.tax_code} /> },
    { key: "quantity", header: t(l, "colQuantity"), label: t(l, "colQuantity"), kind: "num", cell: (r) => <Ltr v={r.quantity} /> },
    { key: "net", header: t(l, "colNet"), label: t(l, "colNet"), kind: "amount", cell: (r) => <Money l={l} amount={r.net} currency={d.currency} /> },
    { key: "tax", header: t(l, "colTax"), label: t(l, "colTax"), kind: "amount", cell: (r) => <Money l={l} amount={r.tax} currency={d.currency} /> },
    { key: "external", header: t(l, "colExternal"), label: t(l, "colExternal"), cell: () => <span className="i03-muted">{t(l, "noExternal")}</span> },
  ];
  return (
    <section className="i03-block i03-table-area" aria-labelledby="i03-rows-title">
      <h2 id="i03-rows-title"><Fill text={raw(l, "rowsTitle")} values={{ id: <Ltr v={d.export} /> }} /></h2>
      <DataTable id="i03-rows" l={l} label={t(l, "rowsTitle", { id: d.export })} columns={columns} rows={d.lines} rowKey={(r) => r.row} className="i03-table" />
      <h3>{t(l, "taxTotalsTitle")}</h3>
      <table className="i03-plain">
        <thead><tr><th scope="col">{t(l, "colTaxCode")}</th><th scope="col" className="i03-num">{t(l, "colNet")}</th><th scope="col" className="i03-num">{t(l, "colTax")}</th></tr></thead>
        <tbody>
          {d.tax_totals.map((x) => (
            <tr key={x.tax_code}><th scope="row"><Ltr v={x.tax_code} /></th><td className="i03-num"><Money l={l} amount={x.net} currency={d.currency} /></td><td className="i03-num"><Money l={l} amount={x.tax} currency={d.currency} /></td></tr>
          ))}
          <tr className="i03-total-row"><th scope="row">{t(l, "overall")}</th><td className="i03-num"><Money l={l} amount={d.net} currency={d.currency} /></td><td className="i03-num"><Money l={l} amount={d.tax} currency={d.currency} /></td></tr>
        </tbody>
      </table>
      <p className="i03-total-line">{t(l, "colTotal")}: <Money l={l} amount={d.total} currency={d.currency} /></p>
    </section>
  );
}

export function FilePage({ ctx, reader, id, tab, onPhase }: { ctx: Context; reader: Reader; id: string; tab: "files" | "reconciliation"; onPhase: (p: FilePhase) => void }) {
  const { l, query } = ctx;
  const { t } = useHandoffCopy();
  const [phase, setPhase] = useState<FilePhase>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [notice, setNotice] = useState("");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    loadExport(reader, id).then(
      (detail) => { if (mine === seq.current) setPhase({ kind: "loaded", detail }); },
      (error) => {
        if (mine !== seq.current) return;
        const problem = problemOf(error);
        setPhase(problem.kind === "missing" ? { kind: "missing" } : { kind: "problem", problem });
      },
    );
    return () => { seq.current++; };
  }, [reader, id, turn]);
  useEffect(() => onPhase(phase), [onPhase, phase]);
  const done = (message: string) => { setNotice(message); setTurn((n) => n + 1); };
  return (
    <>
      <p className="i03-back"><a href={listHref(query)}>{t(l, "back")}</a></p>
      {notice && <p className="i03-notice" role="status">{notice}</p>}
      {phase.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loading")} />
        : phase.kind === "missing" ? <MissingFile l={l} query={query} />
        : phase.kind === "problem" ? <ListProblem l={l} problem={phase.problem} onRetry={() => setTurn((n) => n + 1)} />
        : tab === "reconciliation" ? <Reconciliation ctx={ctx} d={phase.detail} />
        : <FileFacts ctx={ctx} d={phase.detail} onDone={done} />}
    </>
  );
}

export function MissingFile({ l, query }: { l: Locale; query: URLSearchParams }) {
  const { t } = useHandoffCopy();
  return (
    <section className="i03-block" role="alert" aria-labelledby="i03-missing-title">
      <h2 id="i03-missing-title">{t(l, "missingTitle")}</h2>
      <p>{t(l, "missingText")}</p>
      <p><a href={listHref(query)}>{t(l, "back")}</a></p>
    </section>
  );
}
