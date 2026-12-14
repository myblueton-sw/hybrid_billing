import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Amount as SharedAmount } from "../../../../shared/amount/Amount";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import type { Chain, Correction, CorrectionState, Totals } from "./corrections-api";
import { amountInput } from "./corrections-model";
import { useCorrectionCopy } from "./corrections-copy";
import { detailHref } from "./model";
import { Ltr } from "./Parts";

export function Money({ l, amount, currency, recorded = true }: { l: Locale; amount: string; currency: string; recorded?: boolean }) {
  const { c } = useCorrectionCopy();
  return <SharedAmount l={l} input={amountInput(amount, currency, recorded ? c(l, "recordedBasis") : "")} />;
}

export function Filled({ text, values }: { text: string; values: Record<string, string | number> }) {
  return <>{text.split(/(\{\w+\})/).map((part, i) => {
    const key = /^\{(\w+)\}$/.exec(part)?.[1];
    return <Fragment key={i}>{key && key in values ? <Ltr v={values[key]} /> : part}</Fragment>;
  })}</>;
}

const stamp = (v: string) => v.replace("T", " ").replace(/(\.\d+)?Z$/, " UTC");

const stateTones: Record<CorrectionState, "info" | "success" | "neutral"> = { requested: "info", applied: "success", withdrawn: "neutral" };

export function CorrectionState({ l, state }: { l: Locale; state: CorrectionState }) {
  const { state: label } = useCorrectionCopy();
  return <StatusBadge tone={stateTones[state]}>{label(l, state)}</StatusBadge>;
}

export function ChainTable({ l, chain, draft, query, title }: { l: Locale; chain: Chain; draft: string; query: URLSearchParams; title?: ReactNode }) {
  const { c } = useCorrectionCopy();
  const titleId = `i01-chain-${chain.root.replace(/[^A-Za-z0-9-]/g, "-")}`;
  return (
    <div className="i01-corr-chain">
      <h4 id={titleId}>{title ?? c(l, "chainHead")}</h4>
      <div className="table-wrap i01-lines-wrap" tabIndex={0} role="region" aria-labelledby={titleId}>
        <table className="data-table row-list i01-corr-table">
          <colgroup><col /><col className="i01-w-17" /><col className="i01-w-17" /><col className="i01-w-17" /><col className="i01-w-16" /></colgroup>
          <thead>
            <tr>
              <th scope="col">{c(l, "colDocument")}</th>
              <th scope="col" className="cell-num">{c(l, "colInvoiced")}</th>
              <th scope="col" className="cell-num">{c(l, "colCredited")}</th>
              <th scope="col" className="cell-num">{c(l, "colNet")}</th>
              <th scope="col">{c(l, "colState")}</th>
            </tr>
          </thead>
          <tbody>
            {chain.documents.map((d, index) => (
              <tr key={d.draft} aria-current={d.draft === draft ? "true" : undefined}>
                <th scope="row" data-label={c(l, "colDocument")}>
                  <span className="i01-lines">
                    <span className="i01-corr-role">{index === 0 ? c(l, "chainOriginal") : c(l, "chainReissue", { n: index })}</span>
                    {d.draft === draft ? <span className="i01-id"><Ltr v={d.draft} /> · {c(l, "chainThis")}</span> : <a className="i01-id" href={detailHref(d.draft, query)}><Ltr v={d.draft} /></a>}
                  </span>
                </th>
                <td className="cell-num" data-label={c(l, "colInvoiced")}><Money l={l} amount={d.total} currency={chain.currency} /></td>
                <td className="cell-num" data-label={c(l, "colCredited")}><Money l={l} amount={d.credited} currency={chain.currency} /></td>
                <td className="cell-num" data-label={c(l, "colNet")}><Money l={l} amount={d.effective} currency={chain.currency} /></td>
                <td data-label={c(l, "colState")}>{d.replaced_by ? <span><Filled text={c(l, "chainReplacedBy")} values={{ id: d.replaced_by }} /></span> : <strong>{c(l, "chainCurrent")}</strong>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function ChainTotals({ l, totals }: { l: Locale; totals: readonly Totals[] }) {
  const { c } = useCorrectionCopy();
  if (totals.length === 0) return null;
  return (
    <div className="i01-sums" aria-labelledby="i01-corr-totals-title">
      <h4 id="i01-corr-totals-title">{c(l, "totalsHead")}</h4>
      {totals.map((t) => (
        <dl key={t.currency} className="i01-sum-list" data-currency={t.currency}>
          <div><dt>{c(l, "totInvoiced")}</dt><dd><Money l={l} amount={t.invoiced} currency={t.currency} /></dd></div>
          <div><dt>{c(l, "totReissued")}</dt><dd><Money l={l} amount={t.reissued} currency={t.currency} /></dd></div>
          <div><dt>{c(l, "totCredited")}</dt><dd><Money l={l} amount={t.credited} currency={t.currency} /></dd></div>
          <div className="i01-sum-total"><dt>{c(l, "totNet")}</dt><dd><Money l={l} amount={t.net} currency={t.currency} /></dd></div>
        </dl>
      ))}
      <p className="i01-muted i01-text">{c(l, "totalsNote")} {totals.length > 1 ? c(l, "notCombined") : ""}</p>
    </div>
  );
}

function LineTable({ l, caption, lines, currency }: { l: Locale; caption: string; lines: Correction["lines"]; currency: string }) {
  const { c } = useCorrectionCopy();
  return (
    <table className="data-table row-list i01-corr-lines">
      <caption className="i01-corr-caption">{caption}</caption>
      <thead><tr><th scope="col">{c(l, "colLine")}</th><th scope="col" className="cell-num">{c(l, "colAmount")}</th><th scope="col">{c(l, "colTax")}</th></tr></thead>
      <tbody>
        {lines.map((x) => (
          <tr key={x.line}>
            <th scope="row" data-label={c(l, "colLine")}><Ltr v={x.line + 1} /></th>
            <td className="cell-num" data-label={c(l, "colAmount")}><Money l={l} amount={x.amount} currency={currency} /></td>
            <td data-label={c(l, "colTax")}>{x.tax ? c(l, "yes") : c(l, "no")}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function CorrectionCard({ l, item, actions }: { l: Locale; item: Correction; actions: ReactNode }) {
  const { c, kind, reason } = useCorrectionCopy();
  const facts: [string, ReactNode][] = [
    [c(l, "factReason"), reason(l, item.reason)],
    [c(l, "factEvidence"), <Ltr v={item.evidence} />],
    [c(l, "factChange"), <Money l={l} amount={item.difference} currency={item.currency} />],
    [c(l, "factAfter"), <Money l={l} amount={item.target} currency={item.currency} />],
    [c(l, "factRequested"), <Ltr v={item.requester} />],
    [c(l, "factRequestedAt"), <Ltr v={stamp(item.requested_at)} />],
  ];
  if (item.replacement) facts.push([c(l, "factReplacement"), <Ltr v={item.replacement.draft} />], [c(l, "factReplacementTotal"), <Money l={l} amount={item.replacement.total} currency={item.currency} />]);
  if (item.approver) facts.push([c(l, "factApproved"), <Ltr v={item.approver} />], [c(l, "factApprovedAt"), <Ltr v={stamp(item.approved_at)} />]);
  if (item.withdrawn_at) facts.push([c(l, "factWithdrawnAt"), <Ltr v={stamp(item.withdrawn_at)} />]);
  if (item.state === "requested") facts.push([c(l, "factDigest"), <span className="i01-id"><Ltr v={item.digest} /></span>]);
  const titleId = `i01-corr-${item.id.replace(/[^A-Za-z0-9-]/g, "-")}`;
  return (
    <li className="i01-corr-item" aria-labelledby={titleId}>
      <div className="i01-corr-item-head">
        <h5 id={titleId} className="i01-corr-item-title">{kind(l, item.kind)} <Ltr v={item.id} /></h5>
        <CorrectionState l={l} state={item.state} />
      </div>
      <dl className="i01-facts">{facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
      {item.kind === "credit" && item.lines.length > 0 && !item.credit_note && <LineTable l={l} caption={c(l, "requestLines")} lines={item.lines} currency={item.currency} />}
      {item.credit_note && (
        <div className="i01-corr-note">
          <p><strong><Filled text={c(l, "creditNote")} values={{ id: item.credit_note.id }} /></strong> · <Money l={l} amount={item.credit_note.total} currency={item.currency} /></p>
          <p className="i01-muted">{c(l, "creditDated", { date: item.credit_note.dated, period: item.period })} · {c(l, "notApplied")}</p>
          <LineTable l={l} caption={c(l, "creditNote", { id: item.credit_note.id })} lines={item.credit_note.lines} currency={item.currency} />
        </div>
      )}
      {actions}
    </li>
  );
}
