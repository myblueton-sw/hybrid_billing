import { useEffect, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { Button } from "../../../../shared/controls/Button";
import type { Entry, FxReads, Snapshot } from "./api";
import { periodOf, type ChargeList, type ConversionReads, type ConvertedCharge, type Explained } from "./conversion-api";
import { cv } from "./conversion-copy";
import { componentsOf, fxReasons, shownCode, shownOf, totalsOf, type Figure } from "./conversion-model";
import { f } from "./copy";
import { appliedEntry, problemOf, rateText, type Applied, type View } from "./model";
import { Detail, Facts, Ltr, ProblemText, Table, useDetail, type Col } from "./parts";

type Amounts = Explained | { state: "no_run" } | { state: "unknown" } | { state: "failed"; error: unknown };
export type ConversionDetail = { snapshot: Snapshot | null; snapshotError: unknown; applied: Applied | null; period: string; contract: string; amounts: Amounts };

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

const Money = ({ v }: { v: Figure | null }) => (v ? <Amount amount={v.amount} currency={v.currency} exact /> : null);

export function Totals({ l, mode, c }: { l: Locale; mode: OperatingProfile; c: ConvertedCharge }) {
  const [rated, billed] = totalsOf(c);
  const block = (key: string, label: string, t: typeof rated, note: string) => (
    <div key={key} className="fx-total" data-part={t.part}>
      <dt>{label} <bdi dir="ltr">{t.currency}</bdi></dt>
      <dd><strong><Amount amount={t.amount} currency={t.currency} exact /></strong><span className="cell-secondary">{note}</span></dd>
    </div>
  );
  return (
    <>
      <h4>{cv.totalsTitle(l)}</h4>
      <dl className="fx-totals">
        {block("rated", cv.rated(l), rated, cv.ratedNote(l))}
        {block("billed", cv.billed(l, mode), billed, cv.billedNote(l, mode))}
      </dl>
    </>
  );
}

function AmountsNote({ l, d }: { l: Locale; d: ConversionDetail }) {
  const a = d.amounts;
  if (a.state === "recorded") return <p className="live-meta">{cv.amountsFrom(l, d.period, d.contract)}</p>;
  if (a.state === "no_run") return <p className="live-meta" role="status">{cv.noRun(l)}</p>;
  if (a.state === "not_listed") return <p className="live-meta" role="status">{cv.notListed(l)}</p>;
  if (a.state === "not_converted") return <p role="alert">{cv.notConverted(l)}</p>;
  if (a.state === "failed") return <><p className="live-meta">{cv.amountsFailed(l)}</p><ProblemText l={l} error={a.error} /></>;
  return <p className="live-meta">{cv.amountsUnknown(l)}</p>;
}

export function Components({ l, c, d }: { l: Locale; c: ConvertedCharge; d: ConversionDetail }) {
  const entry: Entry | null = d.applied?.state === "one" ? d.applied.entry : null;
  const fx = d.amounts.state === "recorded" ? d.amounts.fx : null;
  const k = componentsOf(c, entry, fx);
  const shown = (node: ReactNode, present: boolean) => (present ? node : <span className="cell-secondary">{cv.notStated(l)}</span>);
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
        <Facts rows={[[f.colFee(l), shown(<Ltr>{k.fee.rate}</Ltr>, !!k.fee.rate)], [cv.feeTotal(l), shown(<Money v={k.fee.total} />, !!k.fee.total)]]} />
      </div>
      <div className="fx-component" data-part="rounding">
        <h5>{cv.rounding(l)}</h5>
        <Facts rows={[
          [f.colAmountMode(l), shown(<Ltr>{k.rounding.quantum ? `${k.rounding.mode} / ${k.rounding.quantum}` : k.rounding.mode}</Ltr>, !!k.rounding.mode)],
          [cv.amountDiff(l), shown(<Money v={k.rounding.amounts} />, !!k.rounding.amounts)],
          [cv.feeDiff(l), shown(<Money v={k.rounding.fees} />, !!k.rounding.fees)],
        ]} />
        <p className="live-meta">{cv.roundingNote(l)}</p>
      </div>
      <AmountsNote l={l} d={d} />
    </section>
  );
}

function RateEntry({ l, d }: { l: Locale; d: ConversionDetail }) {
  if (d.snapshotError !== null && d.snapshotError !== undefined) return <ProblemText l={l} error={d.snapshotError} />;
  if (!d.snapshot || !d.applied) return null;
  const rows: [string, ReactNode][] = [[cv.snapshotState(l), f.state(l, d.snapshot.state)]];
  if (d.applied.state === "one") {
    const e = d.applied.entry;
    rows.push([f.colPolicy(l), <Ltr>{`${e.policy} v${e.version}`}</Ltr>], [f.colDateUsed(l), <Ltr>{e.dateUsed}</Ltr>], [f.colNeed(l), <Ltr>{[e.need.customer, e.need.contract, e.need.date].filter(Boolean).join(" · ")}</Ltr>]);
  }
  return (
    <>
      <Facts rows={rows} />
      {d.applied.state === "several" && <p role="status">{cv.entrySeveral(l, d.applied.count)}</p>}
      {d.applied.state === "none" && <p role="alert">{cv.entryNone(l)}</p>}
    </>
  );
}

export function Guidance({ l, mode, onView }: { l: Locale; mode: OperatingProfile; onView: (v: View) => void }) {
  const go = (v: View) => <Button type="button" variant="ghost" className="fx-link" onClick={() => onView(v)}>{f.view(l, v)}</Button>;
  return (
    <>
      <p className="fx-note">{cv.lead(l)}</p>
      <h3>{cv.stepsTitle(l)}</h3>
      <ol className="fx-steps">
        <li>{cv.step1(l)} <a href={`#/rates?lang=${l}&view=setup`}>{cv.step1Link(l)}</a></li>
        <li>{cv.step2(l)} {go("policies")}</li>
        <li>{cv.step3(l)} {go("snapshots")}</li>
        <li>{cv.step4(l)} <a href={`#/billing-runs?lang=${l}&view=charges`}>{cv.run(l, mode)}</a></li>
      </ol>
      <h3>{cv.refusalsTitle(l)}</h3>
      <p className="live-meta">{cv.refusalsLead(l)}</p>
      <dl className="fx-reasons">
        {fxReasons.map((r) => (
          <div key={r} data-reason={r}>
            <dt>{cv.reasonTitle(l, r)} <Ltr>{shownCode(r)}</Ltr></dt>
            <dd>{cv.reasonNext(l, r)}</dd>
          </div>
        ))}
      </dl>
    </>
  );
}

export function ChargeRows({ l, mode, list, pages, open, onOpen, onMore }: { l: Locale; mode: OperatingProfile; list: ChargeList; pages: number; open: string | null; onOpen: (id: string) => void; onMore: () => void }) {
  const shown = shownOf(list.converted.length, pages), end = shown >= list.converted.length;
  const cols: Col[] = [{ label: cv.colCharge(l) }, { label: cv.customer(l, mode) }, { label: cv.colPeriod(l), col: "date" }, { label: cv.colRated(l), num: true, col: "amount" }, { label: cv.colBilled(l, mode), num: true, col: "amount" }, { label: f.colSnapshot(l) }, { label: f.details(l) }];
  return (
    <>
      {list.unconverted > 0 && <p className="live-meta">{cv.unconverted(l, list.unconverted)}</p>}
      {list.converted.length === 0 ? <p className="live-empty">{f.emptyView(l, "charges")}</p> : (
        <>
          <p className="live-meta">{cv.shown(l, shown, end)}</p>
          <Table cols={cols}>
            {list.converted.slice(0, shown).map((c) => (
              <tr key={c.id} aria-current={open === c.id ? "true" : undefined}>
                <th scope="row"><Ltr>{c.id}</Ltr></th>
                <td data-label={cv.customer(l, mode)}><Ltr>{c.customer}</Ltr></td>
                <td data-label={cv.colPeriod(l)}><Ltr>{c.to ? `${c.from} – ${c.to}` : c.from}</Ltr></td>
                <td className="cell-num" data-label={cv.colRated(l)} data-part="rated"><Amount amount={c.rated} currency={c.ratedCurrency} exact /></td>
                <td className="cell-num" data-label={cv.colBilled(l, mode)} data-part="billed"><Amount amount={c.billed} currency={c.billedCurrency} exact /></td>
                <td data-label={f.colSnapshot(l)}><Ltr>{c.snapshot}</Ltr></td>
                <td data-label={f.details(l)}><Button type="button" onClick={() => onOpen(c.id)}>{f.open(l)}<span className="sr-only"> {c.id}</span></Button></td>
              </tr>
            ))}
          </Table>
          {!end && <Button type="button" onClick={onMore}>{cv.more(l)}</Button>}
        </>
      )}
    </>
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
  return (
    <>
      <Guidance l={l} mode={mode} onView={onView} />
      <h3>{cv.listTitle(l)}</h3>
      {list.status === "ready" ? <ChargeRows l={l} mode={mode} list={list.value} pages={pages} open={open} onOpen={setOpen} onMore={() => setPages((n) => n + 1)} />
        : list.status === "error" ? <ProblemText l={l} error={list.error} onRetry={retry} />
        : <p className="live-meta" role="status">{f.loading(l)}</p>}
      {chosen && (
        <Detail l={l} id="fx-charge-detail" title={<Ltr>{chosen.id}</Ltr>} state={detail} onRetry={retryDetail} onClose={() => setOpen(null)}>
          {(d) => (
            <>
              <Totals l={l} mode={mode} c={chosen} />
              <h4>{cv.rateFacts(l)}</h4>
              <RateEntry l={l} d={d} />
              <Components l={l} c={chosen} d={d} />
            </>
          )}
        </Detail>
      )}
    </>
  );
}
