import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Amount } from "../../../../shared/amount/Amount";
import { percentText } from "../../../calculation/pages/billing-runs/runs-model";
import type { Basis, Dimension, Figures, FxEntry, MarginEntry, Month, Money as MoneyLine, Row } from "./api";
import { amountInput, chargeKey, fxLines, fxReasonKey, knownBasis, marginReasonKey, monthReasonKey, monthWord, notApplicable, totalsLines, type FxLine } from "./model";
import { useReportCopy, type Key, type ReportCopy } from "./copy";

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;
const Sr = ({ children }: { children: ReactNode }) => <span className="r01-sr">{children}</span>;

export function Money({ l, amount, currency, basis, cost, costBasis }: { l: Locale; amount: string; currency: string; basis: Basis; cost?: boolean; costBasis?: string }) {
  if (amount === "") return <span className="r01-muted">—</span>;
  return <Amount l={l} input={amountInput(amount, currency, basis, cost ? "cost" : "sale", costBasis)} />;
}

function Cost({ l, m, basis }: { l: Locale; m: MarginEntry; basis: Basis }) {
  const c = useReportCopy();
  return (
    <>
      <Money l={l} amount={m.cost} currency={m.currency} basis={basis} cost costBasis={m.costBasis} />
      {!knownBasis(m.costBasis) && <span className="r01-note r01-block-note">{c.t(l, "basisMissing")}</span>}
    </>
  );
}

function Absent({ text, note }: { text: string; note: string }) {
  return <span className="r01-absent"><span>{text}</span> <span className="r01-note">{note}</span></span>;
}

function reasonText(c: ReportCopy, l: Locale, keys: Record<string, Key>, reason: string) {
  const key = keys[reason];
  return key ? c.t(l, key) : c.t(l, "reasonUnknown", { reason });
}

function MarginFigure({ l, m, basis }: { l: Locale; m: MarginEntry; basis: Basis }) {
  const c = useReportCopy();
  if (m.absent) return <Absent text={notApplicable(m.absent) ? c.t(l, "notApplicable") : "—"} note={reasonText(c, l, marginReasonKey, m.absent)} />;
  return <Money l={l} amount={m.margin} currency={m.currency} basis={basis} />;
}

function PercentFigure({ l, m }: { l: Locale; m: MarginEntry }) {
  const c = useReportCopy();
  if (m.absent) return <>—</>;
  return m.percent ? <Ltr v={percentText(m.percent)} /> : <Absent text="—" note={c.t(l, "reasonPercent")} />;
}

export function MarginCells({ l, m, basis, showMargin }: { l: Locale; m: MarginEntry; basis: Basis; showMargin: boolean }) {
  const c = useReportCopy();
  return (
    <>
      <td className="r01-code"><Ltr v={m.currency} /></td>
      <td className="r01-num"><Cost l={l} m={m} basis={basis} /></td>
      <td className="r01-num">{m.kind === "chargeback" && <span className="r01-cell-label">{c.t(l, chargeKey(m.kind))}</span>}<Money l={l} amount={m.charge} currency={m.currency} basis={basis} /></td>
      {showMargin && (
        <>
          <td className="r01-num"><MarginFigure l={l} m={m} basis={basis} /></td>
          <td className="r01-num"><PercentFigure l={l} m={m} /></td>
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
        <td colSpan={3} className="r01-muted">—</td>
        <td className="r01-num"><Money l={l} amount={line.amount} currency={line.currency} basis={basis} /></td>
      </>
    );
  }
  if (line.kind === "billed-absent") {
    return (
      <>
        <td><Ltr v={line.currency || "—"} /></td>
        <td colSpan={4}><Absent text="—" note={reasonText(c, l, fxReasonKey, line.absent)} /></td>
      </>
    );
  }
  const e = line.entry;
  return (
    <>
      <td>{c.t(l, "pair", { from: e.source, to: e.currency })}</td>
      {e.absent ? (
        <td colSpan={4}><Absent text="—" note={reasonText(c, l, fxReasonKey, e.absent)} /></td>
      ) : (
        <>
          <td className="r01-num"><Money l={l} amount={e.atQuoted} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.spread} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.fee} currency={e.currency} basis={basis} /></td>
          <td className="r01-num"><Money l={l} amount={e.billed} currency={e.currency} basis={basis} /></td>
        </>
      )}
    </>
  );
}

export type Named = { row: Row; name: ReactNode };

const groupHead = (c: ReportCopy, l: Locale, basis: Basis) => c.t(l, basis === "final" ? "final" : "provisionalHead");
const groups = (rows: readonly Named[]) => (["final", "provisional"] as const).map((basis) => ({ basis, rows: rows.filter((r) => r.row.basis === basis) })).filter((g) => g.rows.length > 0);

function firstHeader(c: ReportCopy, l: Locale, by: Dimension) {
  return by === "month" ? c.t(l, "colMonth") : by === "customer" ? c.t(l, "colCustomer") : c.t(l, "colProvider");
}

export function MarginTable({ l, by, rows, showMargin, caption }: { l: Locale; by: Dimension; rows: readonly Named[]; showMargin: boolean; caption: string }) {
  const c = useReportCopy();
  const width = showMargin ? 6 : 4;
  return (
    <div className="r01-scroll">
      <table className="r01-table">
        <caption>{caption}</caption>
        <thead>
          <tr>
            <th scope="col">{firstHeader(c, l, by)}</th><th scope="col">{c.t(l, "colCurrency")}</th>
            <th scope="col" className="r01-num">{c.t(l, "colCostShort")}</th><th scope="col" className="r01-num">{c.t(l, "colCharge")}</th>
            {showMargin && <><th scope="col" className="r01-num">{c.t(l, "colMargin")}</th><th scope="col" className="r01-num">{c.t(l, "colPercent")}</th></>}
          </tr>
        </thead>
        {groups(rows).map((g) => (
          <tbody key={g.basis} data-basis={g.basis}>
            <tr className="r01-group"><th scope="colgroup" colSpan={width}>{groupHead(c, l, g.basis)}</th></tr>
            {g.rows.map(({ row, name }) => {
              const span = Math.max(row.figures.margin.length, 1);
              const head = <th scope="rowgroup" rowSpan={span} className="r01-name">{name}</th>;
              if (row.figures.margin.length === 0) return <tr key={row.cursor || row.key}>{head}<td colSpan={width - 1} className="r01-muted">—</td></tr>;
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
        ))}
      </table>
    </div>
  );
}

export function FxTable({ l, by, rows, caption }: { l: Locale; by: Dimension; rows: readonly Named[]; caption: string }) {
  const c = useReportCopy();
  const shown = rows.filter((r) => fxLines(r.row.figures).length > 0);
  const notes = <><p className="r01-meta">{c.t(l, "costFx")}</p><p className="r01-meta">{c.t(l, "fxTableNote")}</p></>;
  if (shown.length === 0) return <><p className="r01-muted">{c.t(l, "noFx")}</p>{notes}</>;
  return (
    <>
      <div className="r01-scroll">
        <table className="r01-table">
          <caption>{caption}</caption>
          <thead>
            <tr>
              <th scope="col">{firstHeader(c, l, by)}</th><th scope="col">{c.t(l, "colPair")}</th>
              <th scope="col" className="r01-num">{c.t(l, "colQuoted")}</th><th scope="col" className="r01-num">{c.t(l, "colSpread")}</th>
              <th scope="col" className="r01-num">{c.t(l, "colFee")}</th><th scope="col" className="r01-num">{c.t(l, "colBilled")}</th>
            </tr>
          </thead>
          {groups(shown).map((g) => (
            <tbody key={g.basis} data-basis={g.basis}>
              <tr className="r01-group"><th scope="colgroup" colSpan={6}>{groupHead(c, l, g.basis)}</th></tr>
              {g.rows.map(({ row, name }) => {
                const lines = fxLines(row.figures);
                return (
                  <Fragment key={row.cursor || row.key}>
                    {lines.map((line, i) => (
                      <tr key={line.kind === "pair" ? `p:${line.entry.source}:${line.entry.currency}` : `${line.kind}:${line.currency}`}>
                        {i === 0 && <th scope="rowgroup" rowSpan={lines.length} className="r01-name">{name}</th>}
                        <FxCells l={l} line={line} basis={row.basis} />
                      </tr>
                    ))}
                  </Fragment>
                );
              })}
            </tbody>
          ))}
        </table>
      </div>
      {notes}
    </>
  );
}

function Figure({ label, children }: { label: string; children: ReactNode }) {
  return <div className="r01-figure"><dt>{label}</dt><dd>{children}</dd></div>;
}

export function TotalsBlock({ l, basis, figures, showMargin, waived }: { l: Locale; basis: Basis; figures: Figures; showMargin: boolean; waived?: readonly MoneyLine[] }) {
  const c = useReportCopy();
  if (figures.candidates === 0) return null;
  return (
    <section className="r01-totals" data-basis={basis} aria-labelledby={`r01-totals-${basis}`}>
      <h3 id={`r01-totals-${basis}`}>{groupHead(c, l, basis)} <span className="r01-meta">{c.t(l, "candidates", { n: figures.candidates })}</span></h3>
      {totalsLines(figures).map((line, i) => {
        const m = line.margin;
        return (
          <dl key={`${line.currency}:${i}`} className="r01-line">
            <Figure label={c.t(l, "colCurrency")}><Ltr v={line.currency || "—"} /></Figure>
            {m && <Figure label={knownBasis(m.costBasis) ? c.t(l, "colCostBasis", { basis: m.costBasis }) : c.t(l, "colCostShort")}><Cost l={l} m={m} basis={basis} /></Figure>}
            {m && <Figure label={c.t(l, chargeKey(m.kind))}><Money l={l} amount={m.charge} currency={m.currency} basis={basis} /></Figure>}
            {m && showMargin && <Figure label={c.t(l, "colMargin")}><MarginFigure l={l} m={m} basis={basis} /></Figure>}
            {m && showMargin && <Figure label={c.t(l, "colPercent")}><PercentFigure l={l} m={m} /></Figure>}
            {line.billed && (
              <Figure label={c.t(l, "colBilled")}>
                {line.billed.absent ? <Absent text="—" note={reasonText(c, l, fxReasonKey, line.billed.absent)} /> : <Money l={l} amount={line.billed.total} currency={line.billed.currency} basis={basis} />}
              </Figure>
            )}
          </dl>
        );
      })}
      {waived && waived.length > 0 && (
        <dl className="r01-line">
          {waived.map((w) => <Figure key={w.currency} label={c.t(l, "waivedLive")}><Money l={l} amount={w.amount} currency={w.currency} basis="provisional" /></Figure>)}
        </dl>
      )}
    </section>
  );
}

export function MonthList({ l, months }: { l: Locale; months: readonly Month[] }) {
  const c = useReportCopy();
  return (
    <section className="r01-months" aria-labelledby="r01-months-title">
      <h3 id="r01-months-title">{c.t(l, "monthsHead")}</h3>
      <ol>
        {months.map((m, index) => {
          const reason = monthReasonKey(m);
          const parts = [c.t(l, monthWord(m))];
          if (m.customers > 0) parts.push(c.t(l, "customersCount", { n: m.customers }));
          if (m.waivedCustomers !== null && m.waivedCustomers > 0) parts.push(c.t(l, "waivedCount", { n: m.waivedCustomers }));
          return (
            <li key={m.period} data-state={m.state}>
              <Ltr v={m.period} /><span>{parts.join(" · ")}</span>
              {reason && (m.state !== "no_bill_run" || months[index - 1]?.state !== "no_bill_run") && <span className="r01-note">{c.t(l, reason, { month: m.period })}</span>}
            </li>
          );
        })}
      </ol>
    </section>
  );
}

export function FxEquation({ l, e, basis }: { l: Locale; e: FxEntry; basis: Basis }) {
  const c = useReportCopy();
  const pair = c.t(l, "pair", { from: e.source, to: e.currency });
  if (e.absent) {
    return (
      <div className="r01-equation">
        <p><Absent text={pair} note={reasonText(c, l, fxReasonKey, e.absent)} /></p>
        <p className="r01-meta">{c.t(l, "costFx")}</p>
      </div>
    );
  }
  return (
    <div className="r01-equation">
      <h4>{pair}</h4>
      <p className="r01-meta">{c.t(l, "equation")}</p>
      <p className="r01-equation-line">
        <Money l={l} amount={e.atQuoted} currency={e.currency} basis={basis} /> + <Money l={l} amount={e.spread} currency={e.currency} basis={basis} /> +{" "}
        <Money l={l} amount={e.fee} currency={e.currency} basis={basis} /> = <Money l={l} amount={e.billed} currency={e.currency} basis={basis} />
      </p>
      <p>{c.t(l, "colRounding")}: <Money l={l} amount={e.roundingAmount} currency={e.currency} basis={basis} /> <span className="r01-note">{c.t(l, "roundingNote")}</span></p>
      <p className="r01-meta"><Fill text={c.t(l, "sourceTotal")} values={{ amount: <Money l={l} amount={e.sourceTotal} currency={e.source} basis={basis} /> }} /></p>
      <p className="r01-meta">{c.t(l, "costFx")}</p>
      <details>
        <summary>{c.t(l, "evidence")}</summary>
        <p>{c.t(l, "snapshots")}</p>
        <ul>{e.snapshots.map((s) => <li key={s}><Ltr v={s} /></li>)}</ul>
        {e.truncated && <p className="r01-meta">{c.t(l, "snapshotsMore", { n: e.snapshots.length })}</p>}
      </details>
    </div>
  );
}

export function RowLink({ l, href, id, current, basis, children }: { l: Locale; href: string; id: string; current: boolean; basis: Basis; children: ReactNode }) {
  const c = useReportCopy();
  return (
    <a id={`r01-open-${id}`} className="r01-open" href={href} aria-current={current ? "true" : undefined}>
      {children}<Sr>, {c.t(l, "detailsFor", { basis: c.t(l, basis) })}</Sr>
    </a>
  );
}

export function Fill({ text, values }: { text: string; values: Record<string, ReactNode> }) {
  return <>{text.split(/(\{\w+\})/).map((part, i) => {
    const key = /^\{(\w+)\}$/.exec(part)?.[1];
    return key && key in values ? <span key={i}>{values[key]}</span> : part;
  })}</>;
}
