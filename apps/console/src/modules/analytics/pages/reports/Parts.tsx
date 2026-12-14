import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Amount } from "../../../../shared/amount/Amount";
import { percentText } from "../../../calculation/pages/billing-runs/runs-model";
import type { Basis, Dimension, Figures, FxEntry, MarginEntry, Month, Row } from "./api";
import { amountInput, chargeKey, fxLines, fxReasonKey, marginReasonKey, monthReasonKey, notApplicable, type FxLine } from "./model";
import { useReportCopy, type ReportCopy } from "./copy";

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Money({ l, amount, currency, basis, cost, costBasis }: { l: Locale; amount: string; currency: string; basis: Basis; cost?: boolean; costBasis?: string }) {
  if (amount === "") return <span className="r01-muted">—</span>;
  return <Amount l={l} input={amountInput(amount, currency, basis, cost ? "cost" : "sale", costBasis)} />;
}

function Absent({ text, note }: { text: string; note: string }) {
  return <span className="r01-absent"><span>{text}</span> <span className="r01-note">{note}</span></span>;
}

function reasonText(c: ReportCopy, l: Locale, keys: Record<string, Parameters<ReportCopy["t"]>[1]>, reason: string) {
  const key = keys[reason];
  return key ? c.t(l, key) : c.t(l, "reasonUnknown", { reason });
}

export function MarginCells({ l, m, basis, showMargin }: { l: Locale; m: MarginEntry; basis: Basis; showMargin: boolean }) {
  const c = useReportCopy();
  const absent = m.absent ? <Absent text={notApplicable(m.absent) ? c.t(l, "notApplicable") : "—"} note={reasonText(c, l, marginReasonKey, m.absent)} /> : null;
  return (
    <>
      <td className="r01-code"><Ltr v={m.currency} /></td>
      <td className="r01-num"><Money l={l} amount={m.cost} currency={m.currency} basis={basis} cost costBasis={m.costBasis} /></td>
      <td className="r01-num">{m.kind === "chargeback" && <span className="r01-cell-label">{c.t(l, chargeKey(m.kind))}</span>}<Money l={l} amount={m.charge} currency={m.currency} basis={basis} /></td>
      {showMargin && (
        <>
          <td className="r01-num">{absent ?? <Money l={l} amount={m.margin} currency={m.currency} basis={basis} />}</td>
          <td className="r01-num">{m.absent ? "—" : m.percent ? <Ltr v={percentText(m.percent)} /> : <Absent text="—" note={c.t(l, "reasonPercent")} />}</td>
        </>
      )}
    </>
  );
}

export function FxCells({ l, line, basis }: { l: Locale; line: FxLine; basis: Basis }) {
  const c = useReportCopy();
  if (line.kind === "unconverted") {
    return (
      <>
        <td>{c.t(l, "notConverted", { currency: line.currency })}</td>
        <td className="r01-num"><Money l={l} amount={line.amount} currency={line.currency} basis={basis} /></td>
        <td colSpan={4} className="r01-muted">—</td>
      </>
    );
  }
  if (line.kind === "billed-absent") {
    return (
      <>
        <td><Ltr v={line.currency || "—"} /></td>
        <td colSpan={5}><Absent text="—" note={reasonText(c, l, fxReasonKey, line.absent)} /></td>
      </>
    );
  }
  const e = line.entry;
  return (
    <>
      <td>{c.t(l, "pair", { from: e.source, to: e.currency })}</td>
      {e.absent ? (
        <td colSpan={5}><Absent text="—" note={reasonText(c, l, fxReasonKey, e.absent)} /></td>
      ) : (
        <>
          <td className="r01-num"><Money l={l} amount={e.billed} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.atQuoted} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.spread} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.fee} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.roundingAmount} currency={e.currency} basis={basis} /></td>
        </>
      )}
    </>
  );
}

export type Named = { row: Row; name: ReactNode; open?: ReactNode };

export function MarginTable({ l, by, rows, showMargin, caption }: { l: Locale; by: Dimension; rows: readonly Named[]; showMargin: boolean; caption: string }) {
  const c = useReportCopy();
  const first = by === "month" ? c.t(l, "colMonth") : by === "customer" ? c.t(l, "colCustomer") : c.t(l, "colProvider");
  return (
    <div className="r01-scroll">
      <table className="r01-table">
        <caption>{caption}</caption>
        <thead>
          <tr>
            <th scope="col">{first}</th><th scope="col">{c.t(l, "colBasis")}</th><th scope="col">{c.t(l, "colCurrency")}</th>
            <th scope="col" className="r01-num">{c.t(l, "colCostShort")}</th><th scope="col" className="r01-num">{c.t(l, "colCharge")}</th>
            {showMargin && <><th scope="col" className="r01-num">{c.t(l, "colMargin")}</th><th scope="col" className="r01-num">{c.t(l, "colPercent")}</th></>}
          </tr>
        </thead>
        <tbody>
          {rows.map(({ row, name, open }) => {
            const span = Math.max(row.figures.margin.length, 1);
            const head = (
              <>
                <th scope="rowgroup" rowSpan={span} className="r01-name">{name}{open}</th>
                <td rowSpan={span}>{c.t(l, row.basis)}</td>
              </>
            );
            if (row.figures.margin.length === 0) return <tr key={row.cursor || row.key}>{head}<td colSpan={showMargin ? 5 : 3} className="r01-muted">—</td></tr>;
            return (
              <Fragment key={row.cursor || row.key}>
                {row.figures.margin.map((m, i) => (
                  <tr key={`${m.currency}:${m.costBasis}:${m.kind}:${m.path}`} data-kind={m.kind}>
                    {i === 0 && head}
                    <MarginCells l={l} m={m} basis={row.basis} showMargin={showMargin} />
                  </tr>
                ))}
              </Fragment>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function FxTable({ l, by, rows, caption }: { l: Locale; by: Dimension; rows: readonly Named[]; caption: string }) {
  const c = useReportCopy();
  const first = by === "month" ? c.t(l, "colMonth") : by === "customer" ? c.t(l, "colCustomer") : c.t(l, "colProvider");
  const shown = rows.map((r) => ({ ...r, lines: fxLines(r.row.figures) })).filter((r) => r.lines.length > 0);
  if (shown.length === 0) return <p className="r01-muted">{c.t(l, "noFx")}</p>;
  return (
    <div className="r01-scroll">
      <table className="r01-table">
        <caption>{caption}</caption>
        <thead>
          <tr>
            <th scope="col">{first}</th><th scope="col">{c.t(l, "colBasis")}</th><th scope="col">{c.t(l, "colPair")}</th>
            <th scope="col" className="r01-num">{c.t(l, "colBilled")}</th><th scope="col" className="r01-num">{c.t(l, "colQuoted")}</th>
            <th scope="col" className="r01-num">{c.t(l, "colSpread")}</th><th scope="col" className="r01-num">{c.t(l, "colFee")}</th>
            <th scope="col" className="r01-num">{c.t(l, "colRounding")}</th>
          </tr>
        </thead>
        <tbody>
          {shown.map(({ row, name, lines }) => (
            <Fragment key={row.cursor || row.key}>
              {lines.map((line, i) => (
                <tr key={line.kind === "pair" ? `p:${line.entry.source}:${line.entry.currency}` : `${line.kind}:${line.currency}`}>
                  {i === 0 && <><th scope="rowgroup" rowSpan={lines.length} className="r01-name">{name}</th><td rowSpan={lines.length}>{c.t(l, row.basis)}</td></>}
                  <FxCells l={l} line={line} basis={row.basis} />
                </tr>
              ))}
            </Fragment>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function TotalsBlock({ l, basis, figures, showMargin }: { l: Locale; basis: Basis; figures: Figures; showMargin: boolean }) {
  const c = useReportCopy();
  if (figures.candidates === 0) return null;
  const row: Row = { cursor: "", basis, key: basis, name: "", recorded: true, figures };
  const title = c.t(l, basis === "final" ? "totalsFinal" : "totalsProvisional");
  return (
    <section className="r01-totals" data-basis={basis} aria-labelledby={`r01-totals-${basis}`}>
      <h3 id={`r01-totals-${basis}`}>{title} <span className="r01-meta">{c.t(l, "candidates", { n: figures.candidates })}</span></h3>
      <MarginTable l={l} by="month" rows={[{ row, name: c.t(l, basis) }]} showMargin={showMargin} caption={`${title}: ${c.t(l, "marginHead")}`} />
      <FxTable l={l} by="month" rows={[{ row, name: c.t(l, basis) }]} caption={`${title}: ${c.t(l, "fxHead")}`} />
    </section>
  );
}

export function MonthNotes({ l, months }: { l: Locale; months: readonly Month[] }) {
  const c = useReportCopy();
  const notes = months.filter((m) => monthReasonKey(m) !== "");
  if (notes.length === 0) return null;
  return (
    <ul className="r01-month-notes">
      {notes.map((m) => <li key={m.period} data-state={m.state}>{c.t(l, monthReasonKey(m) as Parameters<ReportCopy["t"]>[1], { month: m.period })}</li>)}
    </ul>
  );
}

export function MonthFacts({ l, month }: { l: Locale; month: Month }) {
  const c = useReportCopy();
  return (
    <span className="r01-facts">
      {month.customers > 0 && <span>{c.t(l, "customersCount", { n: month.customers })}</span>}
      {month.waivedCustomers !== null && month.waivedCustomers > 0 && <span>{c.t(l, "waivedCount", { n: month.waivedCustomers })}</span>}
      {month.waivedLive && month.waivedLive.length > 0 && (
        <span className="r01-waived">
          {c.t(l, "waivedLive")}{" "}
          {month.waivedLive.map((w) => <Money key={w.currency} l={l} amount={w.amount} currency={w.currency} basis="provisional" />)}
        </span>
      )}
    </span>
  );
}

export function FxEquation({ l, e }: { l: Locale; e: FxEntry }) {
  const c = useReportCopy();
  if (e.absent) return <p><Absent text={c.t(l, "pair", { from: e.source, to: e.currency })} note={reasonText(c, l, fxReasonKey, e.absent)} /></p>;
  return (
    <div className="r01-equation">
      <h4>{c.t(l, "pair", { from: e.source, to: e.currency })}</h4>
      <p className="r01-meta">{c.t(l, "equation")}</p>
      <p className="r01-equation-line">
        <Money l={l} amount={e.atQuoted} currency={e.currency} basis="final" /> + <Money l={l} amount={e.spread} currency={e.currency} basis="final" /> +{" "}
        <Money l={l} amount={e.fee} currency={e.currency} basis="final" /> = <Money l={l} amount={e.billed} currency={e.currency} basis="final" />
      </p>
      <p>{c.t(l, "colRounding")}: <Money l={l} amount={e.roundingAmount} currency={e.currency} basis="final" /> <span className="r01-note">{c.t(l, "roundingNote")}</span></p>
      <p className="r01-meta"><Fill text={c.t(l, "sourceTotal")} values={{ amount: <Money l={l} amount={e.sourceTotal} currency={e.source} basis="final" /> }} /></p>
      <details>
        <summary>{c.t(l, "evidence")}</summary>
        <p>{c.t(l, "snapshots")}</p>
        <ul>{e.snapshots.map((s) => <li key={s}><Ltr v={s} /></li>)}</ul>
        {e.truncated && <p className="r01-meta">{c.t(l, "snapshotsMore", { n: e.snapshots.length })}</p>}
      </details>
    </div>
  );
}

export function Fill({ text, values }: { text: string; values: Record<string, ReactNode> }) {
  return <>{text.split(/(\{\w+\})/).map((part, i) => {
    const key = /^\{(\w+)\}$/.exec(part)?.[1];
    return key && key in values ? <span key={i}>{values[key]}</span> : part;
  })}</>;
}
