import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Amount, Fill, RunBadge, Stepper, when } from "../../../calculation/pages/billing-runs/RunParts";
import { moneyText, percentText } from "../../../calculation/pages/billing-runs/runs-model";
import { basisLabel, c } from "../../../calculation/pages/billing-runs/runs-copy";
import type { BillRun, ChargeRow, MarginFigure, MarginRow, Money } from "./summary-api";
import { positive } from "./home-model";
import { h, useHomeCopy, type HomeCopy } from "./home-copy";

const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Change({ amount, currency }: { amount: string; currency: string }) {
  return (
    <bdi dir="ltr" className="u01-change-amount" title={`${amount} ${currency}`}>
      {(positive(amount) ? "+" : "") + moneyText(amount, currency, false)}
    </bdi>
  );
}

function Tile({ label, value, note }: { label: string; value: ReactNode; note?: ReactNode }) {
  return (
    <div className="u01-tile">
      <dt>{label}</dt>
      <dd>
        <span className="u01-value">{value}</span>
        {note && <span className="u01-note">{note}</span>}
      </dd>
    </div>
  );
}

function Versus({ l, change, percent, currency, period }: { l: Locale; change: string; percent?: string; currency: string; period: string }) {
  const { h } = useHomeCopy();
  return (
    <Fill
      text={h.versus(l, { change: "{change}", period: "{period}" })}
      values={{
        change: <><Change amount={change} currency={currency} />{percent ? <> (<Ltr v={(positive(percent) ? "+" : "") + percentText(percent)} />)</> : null}</>,
        period: <Ltr v={period} />,
      }}
    />
  );
}

function chargeNote({ changeAbsent }: HomeCopy, l: Locale, row: ChargeRow | undefined, period: string, quiet: boolean): ReactNode {
  if (!row || quiet) return null;
  if (row.change) {
    return (
      <>
        <Versus l={l} change={row.change} percent={row.changePercent} currency={row.currency} period={period} />
        {row.percentAbsent && <span className="u01-reason">{changeAbsent(l, row.percentAbsent, { period, currency: row.currency })}</span>}
      </>
    );
  }
  return changeAbsent(l, row.changeAbsent, { period, currency: row.currency });
}

function marginTiles({ h, changeAbsent }: HomeCopy, l: Locale, row: MarginRow, period: string, quiet: boolean) {
  const now: MarginFigure | null = row.current;
  const reason = row.changeAbsent && !quiet ? changeAbsent(l, row.changeAbsent, { period, currency: row.currency }) : null;
  const notNow = <span className="u01-unknown">{h.notCharged(l)}</span>;
  const absent = <span className="u01-unknown">{h.notAvailable(l)}</span>;
  return (
    <Fragment key={row.currency + row.basis}>
      <Tile
        label={h.cost(l, { basis: basisLabel(l, row.basis) })}
        value={!now ? notNow : now.absent ? absent : <Amount amount={now.cost} currency={row.currency} exact={false} />}
        note={now && !now.absent ? (row.costChange ? <Versus l={l} change={row.costChange} currency={row.currency} period={period} /> : reason) : now ? h.marginDifferent(l) : null}
      />
      <Tile
        label={h.margin(l)}
        value={!now ? notNow : now.absent ? absent : <Amount amount={now.margin} currency={row.currency} exact={false} />}
        note={now && now.absent ? h.marginDifferent(l) : row.marginChange ? <Versus l={l} change={row.marginChange} currency={row.currency} period={period} /> : now ? reason : null}
      />
      <Tile
        label={h.marginPercent(l)}
        value={!now ? notNow : now.absent ? absent : now.percent ? <Ltr v={percentText(now.percent)} /> : <span className="u01-unknown">{h.noPercent(l)}</span>}
        note={now && !now.absent && row.previous && !row.previous.absent && row.previous.percent
          ? <Fill text={h.was(l, { value: "{value}", period: "{period}" })} values={{ value: <Ltr v={percentText(row.previous.percent)} />, period: <Ltr v={period} /> }} />
          : null}
      />
    </Fragment>
  );
}

export function MoneyBody({ l, money, period }: { l: Locale; money: Money; period: string }) {
  const copy = useHomeCopy();
  const { h, changeAbsent } = copy;
  if (money.state === "adjustment_blocked") return <p className="u01-unknown-line">{h.blockedCharge(l)}</p>;
  if (money.state === "no_bill_run") return <p className="u01-unknown-line">{h.noRun(l, { period })}</p>;
  const previous = money.previousPeriod;
  const currencies = [...new Set([...money.charge.map((r) => r.currency), ...money.margin.map((r) => r.currency)])].sort();
  return (
    <>
      {currencies.length === 0 ? (
        <p className="u01-unknown-line">{h.noCharge(l)}</p>
      ) : (
        currencies.map((currency) => {
          const charge = money.charge.find((r) => r.currency === currency);
          const margins = money.margin.filter((r) => r.currency === currency);
          const reasons = [charge?.changeAbsent ?? "", ...margins.map((m) => m.changeAbsent)];
          const shared = reasons.every((r) => r && r === reasons[0]) ? reasons[0] : "";
          return (
            <section key={currency} className="u01-currency" aria-label={h.currencyGroup(l, { currency })}>
              <h3 className={currencies.length === 1 ? "visually-hidden" : undefined}><bdi dir="ltr">{currency}</bdi></h3>
              <dl className="u01-tiles">
                <Tile
                  label={h.charge(l)}
                  value={charge?.charge ? <Amount amount={charge.charge} currency={currency} exact={false} /> : <span className="u01-unknown">{h.notCharged(l)}</span>}
                  note={chargeNote(copy, l, charge, previous, !!shared)}
                />
                {margins.length ? margins.map((m) => marginTiles(copy, l, m, previous, !!shared)) : (
                  <Tile label={h.margin(l)} value={<span className="u01-unknown">{h.notAvailable(l)}</span>} />
                )}
              </dl>
              {shared && <p className="u01-muted">{changeAbsent(l, shared, { period: previous, currency })}</p>}
            </section>
          );
        })
      )}
      <div className="u01-context">
      <ul className="u01-counts">
        <li>{h.customers(l, { n: money.customers })}</li>
        {money.notCalculated > 0 && <li><strong>{h.notCalculated(l, { n: money.notCalculated })}</strong></li>}
        {money.held > 0 && <li><strong>{h.held(l, { n: money.held })}</strong></li>}
        {money.waivedCount > 0 && <li>{h.waived(l, { n: money.waivedCount })}</li>}
        {money.notCalculated === 0 && money.customers > 0 && <li>{h.allCalculated(l)}</li>}
      </ul>
      <details className="home-basis"><summary>{l==="ko"?"금액 산정 기준":l==="ar"?"أساس الحساب":"Calculation basis"}</summary><p className="u01-muted">{h.basisNote(l)}</p></details>
      </div>
      {money.notCalculated > 0 && <p className="u01-muted">{h.notCalculatedNote(l)}</p>}
      {money.waived.length > 0 && (
        <p className="u01-muted">
          {h.waivedAmount(l)}:{" "}
          {money.waived.map((w, i) => <span key={w.currency}>{i ? " · " : ""}<Amount amount={w.amount} currency={w.currency} exact={false} /></span>)}
        </p>
      )}
    </>
  );
}

function previousLine({ h, runStatusLabel }: HomeCopy, l: Locale, run: BillRun) {
  const p = run.previous;
  const invoiced = p.counts?.invoiced ?? 0;
  return (
    <p className="u01-previous">
      <span className="u01-muted">{h.previous(l)}</span>{" "}
      <Ltr v={p.period} />{" "}
      <RunBadge l={l} status={p.status} label={runStatusLabel} />
      {p.status === "closed" && p.customers > 0 && <> {c.invoicedOf(l, invoiced, p.customers)}</>}
    </p>
  );
}

export function BillRunBody({ l, run, monthLink, closingLink }: { l: Locale; run: BillRun; monthLink: string; closingLink: string }) {
  const copy = useHomeCopy();
  const { h, refusalText, blockerText, runStatusLabel, noRunTitle, flowLabel } = copy;
  if (run.status === "no_bill_run") {
    return (
      <>
        <p className="u01-unknown-line">{noRunTitle(l).replace("{period}", "\u2066" + run.period.replace("-", "\u2011") + "\u2069")}</p>
        <p><Fill text={h.noRunOpen(l)} values={{ link: <a href={closingLink}>{h.closing(l)}</a> }} /></p>
        {previousLine(copy, l, run)}
      </>
    );
  }
  return (
    <>
      <div className="u01-run-head">
        <RunBadge l={l} status={run.status} label={runStatusLabel} />
        <strong>{h.ready(l, { n: run.ready, total: run.customers })}</strong>
        {run.approvalsPending > 0 && <span>{h.pending(l, { n: run.approvalsPending })}</span>}
      </div>
      <Stepper l={l} status={run.status} label={flowLabel} />
      {run.status !== "closed" && <p>{run.closeReady ? h.readyToClose(l) : refusalText(l, run.closeRefusal)}</p>}
      {run.blockers.length > 0 && (
        <ul className="u01-blockers">
          {run.blockers.map((b, i) => <li key={b.code + i}>{blockerText(l, b.code).replace("{period}", "\u2066" + b.period.replace("-", "\u2011") + "\u2069")}</li>)}
        </ul>
      )}
      <div className="u01-run-footer">
        {previousLine(copy, l, run)}
        <a className="button" data-variant="primary" href={monthLink}>{h.openRun(l, { period: run.period })}</a>
      </div>
    </>
  );
}

export const asOfText = (l: Locale, iso: string) => h.asOf(l, { time: when(iso) });
