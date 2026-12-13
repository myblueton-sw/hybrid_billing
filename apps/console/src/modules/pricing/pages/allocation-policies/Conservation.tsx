import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { moneyIsRounded } from "../../../calculation/pages/billing-runs/runs-model";
import type { Conservation as Read, Run, Version } from "./api";
import { balanceOf, bearerOrder } from "./model";
import { bearerLabel, c, fill, reasonNext, reasonText, reasonVia } from "./copy";
import { Money, Section } from "./Parts";

export function Equation({ l, value }: { l: Locale; value: Read }) {
  const balance = balanceOf(value);
  return (
    <span className="b03-eq" data-b03-balanced={balance.kind === "balanced" ? "true" : "false"}>
      <span className="b03-eq-op" aria-hidden="true" />
      <span className="b03-muted">{c.allocated(l)}</span>
      <Money amount={value.allocated} currency={value.currency} />
      <span className="b03-eq-op">{c.plus}</span>
      <span className="b03-muted">{c.unallocated(l)}</span>
      <Money amount={value.unallocated} currency={value.currency} />
      <span className="b03-eq-op">{c.equals}</span>
      <span className="b03-muted">{c.total(l)}</span>
      <Money amount={value.total} currency={value.currency} />
      <span className="b03-eq-op" aria-hidden="true" />
      <strong className={balance.kind === "balanced" ? "b03-eq-state" : "b03-eq-state b03-error-text"}>{balance.kind === "balanced" ? c.balancedShort(l) : c.unbalancedShort(l)}</strong>
    </span>
  );
}

function Unbalanced({ l, value }: { l: Locale; value: Read }) {
  const balance = balanceOf(value);
  if (balance.kind === "balanced") return <p className="b03-text" data-b03-conservation="balanced"><strong>{c.balanced(l)}</strong></p>;
  const money = (amount: string) => <Money amount={amount} currency={value.currency} exact />;
  return (
    <div className="b03-alert" role="alert" data-b03-conservation="unbalanced">
      <p><strong>{c.unbalancedTitle(l)}</strong></p>
      {balance.causes.map((cause) => (
        <p key={cause.kind} data-b03-cause={cause.kind}>
          {cause.kind === "parts" ? c.unbalancedParts(l, money(cause.gap)) : cause.kind === "bearers" ? c.unbalancedBearers(l, <Money amount={cause.sum} currency={value.currency} />, <Money amount={value.total} currency={value.currency} />) : cause.agree ? c.unbalancedFlag(l) : c.unbalancedFlagAlso(l)}
        </p>
      ))}
      {balance.serverSaid && <p>{c.serverDisagrees(l)}</p>}
    </div>
  );
}

function Pending({ l, run }: { l: Locale; run: Run | null }) {
  if (!run) return <p className="b03-text" data-b03-conservation="not-calculated"><strong>{c.notCalculated(l)}</strong> {c.noRun(l)}</p>;
  return <p className="b03-text" data-b03-conservation="not-calculated"><strong>{c.notCalculated(l)}</strong> {run.state === "withdrawn" ? c.conservationWithdrawn(l) : c.conservationWhy(l)}</p>;
}

export function ConservationPanel({ l, version, run }: { l: Locale; version: Version; run: Run | null }) {
  const value = run?.conservation ?? null;
  const bearer = bearerLabel(l, version.residualBearer || "msp");
  return (
    <section className="b03-panel" aria-labelledby="b03-conservation" data-b03-section="conservation">
      <h3 id="b03-conservation">{c.conservationTitle(l)}</h3>
      <p className="b03-muted b03-text">{c.conservationNote(l)}</p>
      {!value ? (
        <>
          <div className="b03-headline" data-b03-figures="not-calculated">
            <Tile label={c.allocated(l)} note={c.allocatedNote(l)}><strong>{c.notCalculatedShort(l)}</strong></Tile>
            <Tile label={c.unallocated(l)} note={c.unallocatedNote(l, bearer)} figure="unallocated"><strong>{c.notCalculatedShort(l)}</strong></Tile>
            <Tile label={c.total(l)} note={c.totalNote(l)}><Money amount={version.total} currency={version.currency} /></Tile>
          </div>
          <Pending l={l} run={run} />
        </>
      ) : (
        <>
          <div className="b03-headline" data-b03-figures="explicit">
            <Tile label={c.allocated(l)} note={c.allocatedNote(l)}><Money amount={value.allocated} currency={value.currency} /></Tile>
            <Tile label={c.unallocated(l)} note={c.unallocatedNote(l, bearer)} figure="unallocated" op={c.plus}><Money amount={value.unallocated} currency={value.currency} /></Tile>
            <Tile label={c.total(l)} note={c.totalNote(l)} op={c.equals}><Money amount={value.total} currency={value.currency} /></Tile>
          </div>
          <Unbalanced l={l} value={value} />
          {[value.allocated, value.unallocated, value.total].some((a) => moneyIsRounded(a, value.currency)) && (
            <p className="b03-muted b03-text" data-b03-exact="true">{c.exactLine(l, value.allocated, value.unallocated, value.total)}</p>
          )}
          <ByBearer l={l} value={value} />
        </>
      )}
    </section>
  );
}

function Tile({ label, note, figure, op, children }: { label: string; note: string; figure?: string; op?: string; children: ReactNode }) {
  return (
    <div className="b03-tile" data-b03-figure={figure}>
      <span className="b03-tile-label">{op && <span className="b03-tile-op" aria-hidden="true">{op} </span>}{label}</span>
      <span className="b03-tile-value">{children}</span>
      <span className="b03-muted">{note}</span>
    </div>
  );
}

function ByBearer({ l, value }: { l: Locale; value: Read }) {
  const rows = bearerOrder(Object.keys(value.byBearer));
  return (
    <div className="b03-table-wrap">
      <table className="b03-table" id="b03-by-bearer">
        <caption>{c.byBearer(l)}</caption>
        <thead><tr><th scope="col">{c.colBearer(l)}</th><th scope="col" className="b03-num">{c.colAmount(l)}</th></tr></thead>
        <tbody>
          {rows.map((k) => (
            <tr key={k} data-bearer={k}>
              <th scope="row">{bearerLabel(l, k)}{k !== "organization" && <> · <strong>{c.notBilled(l)}</strong></>}</th>
              <td className="b03-num"><Money amount={value.byBearer[k]} currency={value.currency} /></td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="b03-muted b03-text b03-table-note">{c.byBearerNote(l)}</p>
    </div>
  );
}

function values(run: Run, reason: string): Record<string, string | number> {
  switch (reason) {
    case "chunks_missing":
      return { staged: run.staged, declared: run.declared };
    case "weight_not_known":
      return { n: run.notKnown };
    case "over_capacity":
      return { sum: run.weightSum || "—", capacity: run.denominator || "—" };
  }
  return {};
}

export function Status({ l, run }: { l: Locale; run: Run }) {
  if (run.calculation.state === "ready") {
    return (
      <Section id="b03-status" title={c.statusReadyTitle(l)}>
        <p className="b03-text" data-b03-calc="ready">{c.statusReady(l)}</p>
      </Section>
    );
  }
  return (
    <Section id="b03-status" title={run.calculation.state === "withdrawn" ? c.statusWithdrawn(l) : run.calculation.state === "review" ? c.statusReviewTitle(l) : c.statusTitle(l)}>
      <ul className="b03-reasons" data-b03-calc={run.calculation.state}>
        {run.calculation.reasons.map((r) => (
          <li key={r} data-reason={r}>
            <p><strong>{fill(reasonText(l, r), values(run, r))}</strong></p>
            <p><span className="b03-muted">{c.nextStep(l)}</span> {reasonNext(l, r)}{reasonVia(l, r, !!run.pending)}</p>
          </li>
        ))}
      </ul>
    </Section>
  );
}

