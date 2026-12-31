import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import type { Margin, Money, RowStatus, RunStatus } from "./runs-api";
import { flow, moneyText, percentText, stepOf } from "./runs-model";
import { basisLabel, c, rowStatusLabel, runStatusLabel } from "./runs-copy";

type Tone = "success" | "warning" | "danger" | "info" | "neutral";

const rowTone: Record<RowStatus, Tone> = { not_calculated: "warning", held: "danger", calculated: "info", in_review: "info", approved: "success", waived: "neutral", invoiced: "success" };
const runTone: Record<RunStatus, Tone> = { no_bill_run: "neutral", open: "warning", calculated: "info", in_review: "info", approved: "success", closed: "neutral" };

export function RowBadge({ l, status }: { l: Locale; status: RowStatus }) {
  return <StatusBadge tone={rowTone[status]}>{rowStatusLabel(l, status)}</StatusBadge>;
}

export function RunBadge({ l, status, label = runStatusLabel }: { l: Locale; status: RunStatus; label?: (l: Locale, status: string) => string }) {
  return <StatusBadge tone={runTone[status]}>{label(l, status)}</StatusBadge>;
}

export function Amount({ amount, currency, exact }: { amount: string; currency: string; exact: boolean }) {
  return <bdi dir="ltr" className="b08r-amount" title={`${amount} ${currency}`}>{moneyText(amount, currency, exact).slice(0,-currency.length)}<span className="money-unit">{currency}</span></bdi>;
}

export function MoneyLines({ l, money, exact }: { l: Locale; money: readonly Money[]; exact: boolean }) {
  if (money.length === 0) return <span className="b08r-muted">{c.noAmount(l)}</span>;
  return <span className="b08r-lines">{money.map((m) => <Amount key={m.currency} amount={m.amount} currency={m.currency} exact={exact} />)}</span>;
}

export function MarginShort({ l, margins, exact }: { l: Locale; margins: readonly Margin[]; exact: boolean }) {
  if (margins.length === 0) return <span className="b08r-muted">{c.noMargin(l)}</span>;
  return (
    <span className="b08r-lines">
      {margins.map((m) => (
        <span key={m.currency + m.basis} className="b08r-margin">
          {m.absent ? (
            <><span>{c.noMargin(l)}</span> <span className="b08r-muted">{c.marginAbsent(l)}</span></>
          ) : (
            <>{m.margin.startsWith("-") && /[1-9]/.test(m.margin) && <StatusBadge tone="warning">{l==="ko"?"원가 초과":l==="ar"?"التكلفة أعلى من الرسوم":"Cost exceeds charge"}</StatusBadge>} <Amount amount={m.margin} currency={m.currency} exact={exact} />{" "}<bdi dir="ltr" className="b08r-muted">{m.percent ? percentText(m.percent) : "—"}</bdi></>
          )}
        </span>
      ))}
    </span>
  );
}

export function MarginInline({ l, margins, exact }: { l: Locale; margins: readonly Margin[]; exact: boolean }) {
  if (margins.length === 0) return null;
  return (
    <>
      {margins.map((m) => (
        <span key={m.currency + m.basis} className="b08r-margin-line">
          {c.marginLine(l)}{" "}
          {m.absent ? c.noMargin(l) : <>{m.margin.startsWith("-") && /[1-9]/.test(m.margin) && <StatusBadge tone="warning">{l==="ko"?"원가 초과":l==="ar"?"التكلفة أعلى من الرسوم":"Cost exceeds charge"}</StatusBadge>} <Amount amount={m.margin} currency={m.currency} exact={exact} /> · <bdi dir="ltr">{m.percent ? percentText(m.percent) : "—"}</bdi></>}
        </span>
      ))}
    </>
  );
}

export function MarginTable({ l, margins, exact }: { l: Locale; margins: readonly Margin[]; exact: boolean }) {
  if (margins.length === 0) return <p className="b08r-muted">{c.noMargin(l)}</p>;
  return (
    <dl className="b08r-figures">
      {margins.map((m) => (
        <div key={m.currency + m.basis} className="b08r-figure-group">
          <div>
            <dt>{c.costOf(l, basisLabel(l, m.basis))}</dt>
            <dd>{m.absent ? <span>{c.noMargin(l)}</span> : <Amount amount={m.cost} currency={m.currency} exact={exact} />}</dd>
          </div>
          <div>
            <dt>{c.marginOf(l)}</dt>
            <dd>
              {m.absent ? (
                <><span>{c.noMargin(l)}</span><span className="b08r-reason">{c.marginAbsent(l)}</span></>
              ) : (
                <>
                  <Amount amount={m.margin} currency={m.currency} exact={exact} />
                  <span className="b08r-reason">{m.percent ? <bdi dir="ltr">{percentText(m.percent)}</bdi> : c.marginNoPercent(l)}</span>
                </>
              )}
            </dd>
          </div>
        </div>
      ))}
    </dl>
  );
}

export function Stepper({ l, status, label = c.flowLabel }: { l: Locale; status: RunStatus; label?: (l: Locale) => string }) {
  const at = stepOf(status);
  return (
    <ol className="b08r-steps" aria-label={label(l)}>
      {flow.map((s, i) => (
        <li key={s} aria-current={i === at ? "step" : undefined} data-done={i < at ? "true" : undefined}>
          {i === at ? <strong>{runStatusLabel(l, s)}<span className="sr-only"> ({c.current(l)})</span></strong> : <span>{runStatusLabel(l, s)}</span>}
        </li>
      ))}
    </ol>
  );
}

export function Sentence({ text, link }: { text: string; link: ReactNode }) {
  const [before, after] = text.split("{link}");
  return <>{before}{link}{after ?? ""}</>;
}

export function Fill({ text, values }: { text: string; values: Record<string, ReactNode> }) {
  const parts = text.split(/(\{\w+\})/);
  return <>{parts.map((part, i) => {
    const key = /^\{(\w+)\}$/.exec(part)?.[1];
    return key && key in values ? <span key={i}>{values[key]}</span> : part;
  })}</>;
}

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Id({ v }: { v: string }) {
  return <bdi dir="ltr" className="b08r-id">{v || "—"}</bdi>;
}

export function when(iso: string): string {
  return iso ? iso.replace("T", " ").replace(/:\d{2}(\.\d+)?Z$/, " UTC") : "—";
}
