import { useEffect, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { chargeHref } from "../../../calculation/pages/billing-runs/explain-model";
import { Button } from "../../../../shared/controls/Button";
import type { Entry, FxReads, Snapshot } from "./api";
import { periodOf, type ChargeList, type ConversionReads, type ConvertedCharge, type Explained } from "./conversion-api";
import { cv } from "./conversion-copy";
import { componentsOf, fxReasons, shownCode, shownOf, totalsOf, type Figure } from "./conversion-model";
import { f } from "./copy";
import { appliedEntry, problemOf, rateText, type Applied, type View } from "./model";
import { Detail, Facts, Ltr, ProblemText, useDetail, type Loaded } from "./parts";

type Amounts = Explained | { state: "no_run" } | { state: "unknown" } | { state: "failed"; error: unknown };
export type ConversionDetail = { snapshot: Snapshot | null; snapshotError: unknown; applied: Applied | null; period: string; contract: string; amounts: Amounts };

export const detailId = "fx-charge-detail";

export async function loadConversion(reads: Pick<FxReads, "snapshot">, conversions: Pick<ConversionReads, "explained">, c: ConvertedCharge): Promise<ConversionDetail> {
  let snapshot: Snapshot;
  try {
    snapshot = await reads.snapshot(c.snapshot);
  } catch (error) {
    return { snapshot: null, snapshotError: error, applied: null, period: "", contract: "", amounts: { state: "unknown" } };
  }
  const applied = appliedEntry(snapshot, c.ratedCurrency, c.billedCurrency, c.customer);
  if (applied.state !== "one") return { snapshot, snapshotError: null, applied, period: "", contract: "", amounts: { state: "unknown" } };
  const period = periodOf(applied.entry.need.date), contract = applied.entry.need.contract;
  if (!period || !contract) return { snapshot, snapshotError: null, applied, period, contract, amounts: { state: "unknown" } };
  try {
    return { snapshot, snapshotError: null, applied, period, contract, amounts: await conversions.explained(period, contract, c.id) };
  } catch (error) {
    return { snapshot, snapshotError: null, applied, period, contract, amounts: problemOf(error) === "not_found" ? { state: "no_run" } : { state: "failed", error } };
  }
}

const Missing = ({ l }: { l: Locale }) => <span className="cell-secondary" data-missing="true">{f.notRecorded(l)}</span>;

export function Money({ l, amount, currency }: { l: Locale; amount: string; currency: string }) {
  return amount && currency ? <Amount amount={amount} currency={currency} exact /> : <Missing l={l} />;
}

const FigureOf = ({ l, v }: { l: Locale; v: Figure | null }) => (v ? <Money l={l} amount={v.amount} currency={v.currency} /> : <Missing l={l} />);

export function Totals({ l, mode, c }: { l: Locale; mode: OperatingProfile; c: ConvertedCharge }) {
  const [rated, billed] = totalsOf(c);
  const cell = (label: string, t: typeof rated, note: string) => (
    <div className="fx-total" data-part={t.part}>
      <dt>{label} <bdi dir="ltr">{t.currency}</bdi></dt>
      <dd><strong><Money l={l} amount={t.amount} currency={t.currency} /></strong><span className="cell-secondary">{note}</span></dd>
    </div>
  );
  return (
    <>
      <h4>{cv.totalsTitle(l)}</h4>
      <dl className="fx-totals">
        {cell(cv.rated(l), rated, cv.ratedNote(l, mode))}
        {cell(cv.billed(l, mode), billed, cv.billedNote(l, mode))}
      </dl>
    </>
  );
}

function RunLink({ l, mode, d }: { l: Locale; mode: OperatingProfile; d: ConversionDetail }) {
  return <a href={chargeHref(d.period, d.contract, new URLSearchParams({ lang: l }))}>{cv.runLink(l, mode, d.period, d.contract)}</a>;
}

function AmountsNote({ l, mode, d }: { l: Locale; mode: OperatingProfile; d: ConversionDetail }) {
  const a = d.amounts;
  if (a.state === "recorded") return <p className="live-meta">{cv.amountsFrom(l, mode)} <RunLink l={l} mode={mode} d={d} /></p>;
  if (a.state === "no_run") return <p className="live-meta" role="status">{cv.noRun(l, mode)}</p>;
  if (a.state === "not_listed") return <p className="live-meta" role="status">{cv.notListed(l, mode)} <RunLink l={l} mode={mode} d={d} /></p>;
  if (a.state === "not_converted") return <p role="alert">{cv.notConverted(l, mode)} <RunLink l={l} mode={mode} d={d} /></p>;
  if (a.state === "failed") return <><p className="live-meta">{cv.amountsFailed(l, mode)}</p><ProblemText l={l} error={a.error} /></>;
  return <p className="live-meta">{cv.amountsUnknown(l)}</p>;
}

export function Components({ l, mode, c, d }: { l: Locale; mode: OperatingProfile; c: ConvertedCharge; d: ConversionDetail }) {
  const entry: Entry | null = d.applied?.state === "one" ? d.applied.entry : null;
  const fx = d.amounts.state === "recorded" ? d.amounts.fx : null;
  const k = componentsOf(c, entry, fx);
  const shown = (node: ReactNode, present: boolean) => (present ? node : <Missing l={l} />);
  return (
    <section className="fx-components" aria-labelledby="fx-components-title">
      <h4 id="fx-components-title">{cv.componentsTitle(l)}</h4>
      <p className="live-meta">{cv.componentsLead(l)}</p>
      <div className="fx-component" data-part="spread">
        <h5>{cv.spread(l)}</h5>
        <Facts rows={[
          [f.colQuoted(l), shown(<Ltr>{k.spread ? rateText(k.spread.unit, k.spread.from, k.spread.quoted, k.spread.to) : ""}</Ltr>, !!k.spread)],
          [cv.spreadValue(l), shown(<Ltr>{k.spread?.spread ?? ""}</Ltr>, !!k.spread?.spread)],
          [f.colSales(l), shown(<Ltr>{k.spread ? rateText(k.spread.unit, k.spread.from, k.spread.sales, k.spread.to) : ""}</Ltr>, !!k.spread)],
        ]} />
        <p className="live-meta">{cv.spreadNote(l)}</p>
      </div>
      <div className="fx-component" data-part="fee">
        <h5>{cv.fee(l)}</h5>
        <Facts rows={[[f.colFee(l), shown(<Ltr>{k.fee.rate}</Ltr>, !!k.fee.rate)], [cv.feeTotal(l), <FigureOf l={l} v={k.fee.total} />]]} />
      </div>
      <div className="fx-component" data-part="rounding">
        <h5>{cv.rounding(l)}</h5>
        <Facts rows={[
          [f.colAmountMode(l), shown(<Ltr>{k.rounding.quantum ? `${k.rounding.mode} / ${k.rounding.quantum}` : k.rounding.mode}</Ltr>, !!k.rounding.mode)],
          [cv.amountDiff(l), <FigureOf l={l} v={k.rounding.amounts} />],
          [cv.feeDiff(l), <FigureOf l={l} v={k.rounding.fees} />],
        ]} />
        <p className="live-meta">{cv.roundingNote(l)}</p>
      </div>
      <AmountsNote l={l} mode={mode} d={d} />
    </section>
  );
}

export function RateEntry({ l, mode, c, d }: { l: Locale; mode: OperatingProfile; c: ConvertedCharge; d: ConversionDetail }) {
  const rows: [string, ReactNode][] = [[f.colSnapshot(l), <Ltr>{c.snapshot}</Ltr>]];
  if (d.snapshot) rows.push([cv.snapshotState(l), f.state(l, d.snapshot.state)]);
  if (d.applied?.state === "one") {
    const e = d.applied.entry;
    rows.push([f.colPolicy(l), <Ltr>{`${e.policy} v${e.version}`}</Ltr>], [f.colDateUsed(l), <Ltr>{e.dateUsed}</Ltr>], [f.colNeed(l), <Ltr>{[e.need.customer, e.need.contract, e.need.date].filter(Boolean).join(" · ")}</Ltr>]);
  }
  return (
    <>
      <Facts rows={rows} />
      {d.snapshotError !== null && d.snapshotError !== undefined && <ProblemText l={l} error={d.snapshotError} />}
      {d.applied?.state === "several" && <p role="status">{cv.entrySeveral(l, mode, d.applied.count)}</p>}
      {d.applied?.state === "none" && <p role="alert">{cv.entryNone(l, mode)}</p>}
    </>
  );
}

export function Guidance({ l, mode, onView, stepsOpen = false }: { l: Locale; mode: OperatingProfile; onView: (v: View) => void; stepsOpen?: boolean }) {
  const go = (v: View) => <Button type="button" variant="ghost" className="fx-link" onClick={() => onView(v)}>{f.view(l, v)}</Button>;
  return (
    <>
      <details className="fx-guide" open={stepsOpen || undefined}>
        <summary>{cv.stepsTitle(l)}</summary>
        <ol className="fx-steps">
          <li>{cv.step1(l)} <a href={`#/rates?lang=${l}&view=setup`}>{cv.step1Link(l)}</a></li>
          <li>{cv.step2(l)} {go("policies")}</li>
          <li>{cv.step3(l)} {go("snapshots")}</li>
          <li>{cv.step4(l)} <a href={`#/billing-runs?lang=${l}&view=charges`}>{cv.run(l, mode)}</a></li>
        </ol>
      </details>
      <details className="fx-guide">
        <summary>{cv.refusalsTitle(l)}</summary>
        <p className="live-meta">{cv.refusalsLead(l)}</p>
        <dl className="fx-reasons">
          {fxReasons.map((r) => (
            <div key={r} data-reason={r}>
              <dt>{cv.reasonTitle(l, r)} <Ltr>{shownCode(r)}</Ltr></dt>
              <dd>{cv.reasonNext(l, r)}</dd>
            </div>
          ))}
        </dl>
      </details>
    </>
  );
}

export function ChargeRows({ l, mode, list, pages, open, onOpen, onMore }: { l: Locale; mode: OperatingProfile; list: ChargeList; pages: number; open: string | null; onOpen: (id: string) => void; onMore: () => void }) {
  const shown = shownOf(list.converted.length, pages), end = shown >= list.converted.length;
  if (list.converted.length === 0) return <p className="live-empty">{f.emptyView(l, "charges")}{list.unconverted > 0 && <> {cv.unconverted(l, list.unconverted)}</>}</p>;
  return (
    <>
      <p className="live-meta">{cv.shown(l, shown, end)}{list.unconverted > 0 && <> · {cv.unconverted(l, list.unconverted)}</>}</p>
      <div className="table-wrap">
        <table className="data-table row-list fx-table fx-charge-table">
          <colgroup><col /><col /><col className="col-period" /><col className="col-money" /><col className="col-money" /><col className="col-snapshot fx-wide" /></colgroup>
          <thead>
            <tr>
              <th scope="col">{cv.colCharge(l)}</th>
              <th scope="col">{cv.customer(l, mode)}</th>
              <th scope="col">{cv.colPeriod(l)}</th>
              <th scope="col" className="cell-num">{cv.colRated(l)}</th>
              <th scope="col" className="cell-num">{cv.colBilled(l, mode)}</th>
              <th scope="col" className="fx-wide">{f.colSnapshot(l)}</th>
            </tr>
          </thead>
          <tbody>
            {list.converted.slice(0, shown).map((c) => (
              <tr key={c.id} aria-current={open === c.id ? "true" : undefined}>
                <th scope="row">
                  <Button type="button" variant="ghost" className="fx-link fx-open" aria-controls={open === c.id ? detailId : undefined} onClick={() => onOpen(c.id)}>
                    <bdi dir="ltr">{c.id}</bdi><span className="sr-only"> {cv.openDetails(l)}</span>
                  </Button>
                </th>
                <td data-label={cv.customer(l, mode)}><Ltr>{c.customer}</Ltr></td>
                <td data-label={cv.colPeriod(l)} className="fx-period">{c.to ? <><span><bdi dir="ltr">{c.from}</bdi> –</span> <span><bdi dir="ltr">{c.to}</bdi></span></> : <bdi dir="ltr">{c.from}</bdi>}</td>
                <td className="cell-num" data-label={cv.colRated(l)} data-part="rated"><Money l={l} amount={c.rated} currency={c.ratedCurrency} /></td>
                <td className="cell-num" data-label={cv.colBilled(l, mode)} data-part="billed"><Money l={l} amount={c.billed} currency={c.billedCurrency} /></td>
                <td className="fx-wide" data-label={f.colSnapshot(l)}><Ltr>{c.snapshot}</Ltr></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!end && <Button type="button" onClick={onMore}>{cv.more(l)}</Button>}
    </>
  );
}

export function ChargeDetail({ l, mode, c, state, onRetry, onClose }: { l: Locale; mode: OperatingProfile; c: ConvertedCharge; state: Loaded<ConversionDetail>; onRetry: () => void; onClose: () => void }) {
  return (
    <Detail key={c.id} l={l} id={detailId} title={<Ltr>{c.id}</Ltr>} state={state} onRetry={onRetry} onClose={onClose}>
      {(d) => (
        <>
          <Totals l={l} mode={mode} c={c} />
          <h4>{cv.rateFacts(l)}</h4>
          <RateEntry l={l} mode={mode} c={c} d={d} />
          <Components l={l} mode={mode} c={c} d={d} />
        </>
      )}
    </Detail>
  );
}

export function ChargesView({ l, reads, conversions, turn, onError, onView }: { l: Locale; reads: FxReads; conversions: ConversionReads; turn: number; onError: (e: unknown) => boolean; onView: (v: View) => void }) {
  const mode = useOperatingMode().profile;
  const [list, retry] = useDetail<ChargeList>(`charges|${turn}`, conversions.charges);
  const [pages, setPages] = useState(1);
  const [open, setOpen] = useState<string | null>(null);
  const chosen = list.status === "ready" ? list.value.converted.find((c) => c.id === open) ?? null : null;
  const [detail, retryDetail] = useDetail<ConversionDetail>(chosen ? `${turn}|${chosen.id}` : null, () => loadConversion(reads, conversions, chosen!));
  useEffect(() => { if (list.status === "error") onError(list.error); }, [list]);
  useEffect(() => {
    if (open && typeof document !== "undefined") requestAnimationFrame(() => document.getElementById(detailId)?.closest("section")?.scrollIntoView({ block: "start" }));
  }, [open]);
  const empty = list.status === "ready" && list.value.converted.length === 0;
  return (
    <div className="fx-charges">
      <p className="fx-note">{cv.lead(l)}</p>
      <h3>{cv.listTitle(l)}</h3>
      {list.status === "ready" ? <ChargeRows l={l} mode={mode} list={list.value} pages={pages} open={open} onOpen={setOpen} onMore={() => setPages((n) => n + 1)} />
        : list.status === "error" ? <ProblemText l={l} error={list.error} onRetry={retry} />
        : <p className="live-meta" role="status">{f.loading(l)}</p>}
      {chosen && <ChargeDetail l={l} mode={mode} c={chosen} state={detail} onRetry={retryDetail} onClose={() => setOpen(null)} />}
      <Guidance l={l} mode={mode} onView={onView} stepsOpen={empty} />
    </div>
  );
}
