import type { Locale } from "../../../../shared/types";
import type { PoolDetail, Version } from "./api";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import { bearerOrder, countedTotal, kindOrder } from "./model";
import { bearerLabel, c, fill, gradeLabel, kindLabel, reasonNext, reasonText, reasonVia } from "./copy";
import { Id, Ltr, Money, Section } from "./Parts";

function reasonValues(v: Version, reason: string): Record<string, string | number> {
  const b = v.calculation.blockers;
  switch (reason) {
    case "amount_not_known":
      return { n: b?.withoutAmount ?? 0 };
    case "asset_without_component":
      return { n: b?.assetsWithoutComponent ?? 0 };
    case "weight_not_known":
      return { n: v.basis?.withoutWeight ?? 0 };
    case "total_not_multiple_of_quantum":
      return { quantum: v.quantum, total: "\u2068" + moneyText(countedTotal(v), v.currency, true) + "\u2069" };
    case "overlaps_current_version":
      return { n: b?.overlappingTotal ?? 0, list: (b?.overlapping ?? []).map((n) => "v" + n).join(", ") };
  }
  return {};
}

export function Status({ l, v }: { l: Locale; v: Version }) {
  if (v.calculation.state === "ready") {
    return (
      <Section id="b01-status" title={c.statusCalculated(l)}>
        <p className="b01-text" data-b01-calc="ready">{c.statusReady(l)}</p>
      </Section>
    );
  }
  return (
    <Section id="b01-status" title={v.calculation.state === "withdrawn" ? c.statusWithdrawn(l) : c.statusTitle(l)}>
      <ul className="b01-reasons" data-b01-calc={v.calculation.state}>
        {v.calculation.reasons.map((r) => (
          <li key={r} data-reason={r}>
            <p><strong>{fill(reasonText(l, r), reasonValues(v, r))}</strong></p>
            <p><span className="b01-muted">{c.nextStep(l)}</span> {fill(reasonNext(l, r), reasonValues(v, r))}{reasonVia(l, r)}</p>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function Headline({ l, v }: { l: Locale; v: Version }) {
  const f = v.figures!;
  return (
    <div className="b01-headline" data-b01-figures="explicit">
      <div className="b01-tile">
        <span className="b01-tile-label">{c.total(l)}</span>
        <span className="b01-tile-value"><Money amount={f.total} currency={v.currency} /></span>
        <span className="b01-muted">{c.totalNote(l)}</span>
      </div>
      <div className="b01-tile" data-b01-figure="idle">
        <span className="b01-tile-label">{c.idle(l)}</span>
        <span className="b01-tile-value"><Money amount={f.idle} currency={v.currency} /></span>
        <span className="b01-muted">{c.idleNote(l)}</span>
      </div>
      <div className="b01-tile" data-b01-figure="unattributed">
        <span className="b01-tile-label">{c.unattributed(l)}</span>
        <span className="b01-tile-value"><Money amount={f.unattributed} currency={v.currency} /></span>
        <span className="b01-muted">{c.unattributedNote(l)}</span>
      </div>
    </div>
  );
}

function AmountTable({ l, id, caption, head, rows, currency }: { l: Locale; id: string; caption: string; head: string; rows: [string, string][]; currency: string }) {
  return (
    <div className="b01-table-wrap">
      <table className="b01-table" id={id}>
        <caption>{caption}</caption>
        <thead><tr><th scope="col">{head}</th><th scope="col" className="b01-num">{c.colAmount(l)}</th></tr></thead>
        <tbody>
          {rows.map(([label, value]) => <tr key={label}><th scope="row">{label}</th><td className="b01-num"><Money amount={value} currency={currency} /></td></tr>)}
        </tbody>
      </table>
    </div>
  );
}

export function FigureSection({ l, v }: { l: Locale; v: Version }) {
  const f = v.figures;
  if (!f) {
    return (
      <Section id="b01-figures" title={c.figuresTitle(l)}>
        <p className="b01-text" data-b01-figures="not-calculated"><strong>{c.notCalculated(l)}.</strong> {v.state === "withdrawn" ? c.figuresNoneWithdrawn(l) : c.figuresPending(l)}</p>
      </Section>
    );
  }
  const bearers = bearerOrder(Object.keys(f.byBearer)).map((k): [string, string] => [bearerLabel(l, k), f.byBearer[k]]);
  const kinds = kindOrder(Object.keys(f.byKind)).map((k): [string, string] => [kindLabel(l, k), f.byKind[k]]);
  const grades = Object.keys(f.byGrade).sort().map((k): [string, string] => [gradeLabel(l, k), f.byGrade[k]]);
  return (
    <Section id="b01-figures" title={c.figuresTitle(l)} note={v.state === "withdrawn" ? c.figuresWithdrawn(l) : undefined}>
      <Headline l={l} v={v} />
      <div className="b01-grid">
        <div>
          <AmountTable l={l} id="b01-by-bearer" caption={c.byBearer(l)} head={c.colBearer(l)} rows={bearers} currency={v.currency} />
          <p className="b01-muted b01-text b01-table-note">{c.byBearerNote(l)}</p>
        </div>
        <AmountTable l={l} id="b01-by-kind" caption={c.byKind(l)} head={c.colType(l)} rows={kinds} currency={v.currency} />
        {grades.length > 0 && <AmountTable l={l} id="b01-by-grade" caption={c.byGrade(l)} head={c.colGrade(l)} rows={grades} currency={v.currency} />}
      </div>
      <dl className="b01-facts">
        <div data-b01-remainder="true"><dt>{c.remainder(l)}</dt><dd>{f.residualTarget ? c.remainderTo(l, <Money amount={f.rounding} currency={v.currency} />, <Id v={f.residualTarget} />) : <Money amount={f.rounding} currency={v.currency} />}</dd></div>
        {f.poolLevel !== null && <div><dt>{c.poolLevel(l)}</dt><dd><Money amount={f.poolLevel} currency={v.currency} /></dd></div>}
      </dl>
    </Section>
  );
}

export function Shares({ l, v }: { l: Locale; v: Version }) {
  return (
    <Section id="b01-shares" title={c.sharesTitle(l)} note={c.sharesNote(l)}>
      {v.shares.length === 0 ? <p className="b01-text">{c.noShares(l)}</p> : (
        <div className="b01-table-wrap">
          <table className="b01-table">
            <thead>
              <tr>
                <th scope="col">{c.colTarget(l)}</th><th scope="col">{c.colBearer(l)}</th><th scope="col" className="b01-num">{c.colWeight(l)}</th>
                <th scope="col">{c.colIdleFlag(l)}</th><th scope="col" className="b01-num">{c.colAmount(l)}</th><th scope="col" className="b01-num">{c.colDirect(l)}</th>
              </tr>
            </thead>
            <tbody>
              {v.shares.map((s) => (
                <tr key={s.target} data-bearer={s.bearer}>
                  <th scope="row"><Id v={s.target} /></th>
                  <td>{bearerLabel(l, s.bearer)}{s.bearer !== "organization" && <> · <strong data-b01-not-billed="true">{c.notBilled(l)}</strong></>}</td>
                  <td className="b01-num"><Ltr v={s.weight} /></td>
                  <td>{s.idle ? <strong>{c.yes(l)}</strong> : c.no(l)}</td>
                  <td className="b01-num"><Money amount={s.amount} currency={v.currency} /></td>
                  <td className="b01-num">{s.direct ? <Money amount={s.direct} currency={v.currency} /> : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export function SummaryTab({ l, detail }: { l: Locale; detail: PoolDetail }) {
  const v = detail.version;
  return (
    <>
      <FigureSection l={l} v={v} />
      <Shares l={l} v={v} />
    </>
  );
}
