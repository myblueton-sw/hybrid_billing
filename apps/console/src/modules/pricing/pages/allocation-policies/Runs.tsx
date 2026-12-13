import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { PoolDetail, Run } from "./api";
import { decimalEqual, poolHref } from "./model";
import { bearerLabel, c, holdLabel, purposeLabel, residualReasonLabel, stepLabel, withdrawReasonLabel } from "./copy";
import { CalcBadge, Facts, Id, Ltr, Money, Person, Section, StateBadge, When } from "./Parts";
import { Equation } from "./Conservation";

export function RunsTable({ l, detail, query }: { l: Locale; detail: PoolDetail; query: URLSearchParams }) {
  const v = detail.version;
  const shown = detail.run?.id ?? "";
  return (
    <Section id="b03-runs" title={c.runsTitle(l)}>
      {v.runs.length === 0 ? <p className="b03-text">{c.noRun(l)}</p> : (
        <div className="b03-table-wrap">
          <table className="b03-table b03-table-stack" id="b03-run-table">
            <thead>
              <tr><th scope="col">{c.colRun(l)}</th><th scope="col">{c.colState(l)}</th><th scope="col">{c.colCalc(l)}</th><th scope="col">{c.colPurpose(l)}</th><th scope="col">{c.colConservation(l)}</th></tr>
            </thead>
            <tbody>
              {v.runs.map((r) => (
                <tr key={r.id} aria-current={r.id === shown ? "true" : undefined} data-b03-run={r.id}>
                  <th scope="row" className="b03-wrap" data-label={c.colRun(l)}>{r.id === shown ? <strong><Id v={r.id} /> <span className="b03-muted">({c.shown(l)})</span></strong> : <a href={poolHref(query, detail.id, v.version, r.id)}><Id v={r.id} /></a>}</th>
                  <td data-label={c.colState(l)}><StateBadge l={l} state={r.state} /></td>
                  <td data-label={c.colCalc(l)}>{r.state === "withdrawn" ? <span className="b03-muted">—</span> : <CalcBadge l={l} state={r.calculation.state} />}</td>
                  <td data-label={c.colPurpose(l)}>{purposeLabel(l, r.purpose)}</td>
                  <td data-label={c.colConservation(l)}>{r.conservation ? <Equation l={l} value={r.conservation} /> : <strong>{c.notCalculatedShort(l)}</strong>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export function RunFacts({ l, detail, run, viewer, query }: { l: Locale; detail: PoolDetail; run: Run; viewer: string; query: URLSearchParams }) {
  const cur = detail.version.currency;
  const items: [string, ReactNode][] = [
    [c.facts.purpose(l), purposeLabel(l, run.purpose)],
    [c.facts.starter(l), <Person l={l} id={run.starter} viewer={viewer} />],
    [c.facts.started(l), <When v={run.started} />],
    [c.facts.changed(l), <When v={run.changed} />],
    [c.facts.chunks(l), c.chunksOf(l, run.staged, run.declared)],
    [c.facts.targets(l), <Ltr v={run.targets} />],
    [c.facts.notKnown(l), run.notKnown > 0 ? <strong><Ltr v={run.notKnown} /></strong> : <Ltr v={0} />],
  ];
  if (run.weightSum) items.push([c.facts.weightSum(l), <Ltr v={run.weightSum} />]);
  if (run.denominator) items.push([c.facts.denominator(l), <Ltr v={run.denominator} />]);
  if (run.hold) items.push([c.facts.hold(l), <strong>{holdLabel(l, run.hold)}</strong>]);
  if (run.holdStep) items.push([c.facts.holdStep(l), stepLabel(l, run.holdStep)]);
  if (run.residual) {
    const differs = !!run.conservation && !decimalEqual(run.residual, run.conservation.unallocated);
    items.push([c.facts.residualRecorded(l), <><Money amount={run.residual} currency={cur} />{run.residualReason && <> · {residualReasonLabel(l, run.residualReason)}</>}{differs && run.conservation && <strong className="b03-error-text" data-b03-residual="differs"> {c.residualDiffers(l, <Money amount={run.conservation.unallocated} currency={cur} />)}</strong>}</>]);
  }
  if (run.publisher) items.push([c.facts.publisher(l), <Person l={l} id={run.publisher} viewer={viewer} />]);
  if (run.supersedes) items.push([c.facts.supersedes(l), <a href={poolHref(query, detail.id, run.supersedes.version, run.supersedes.run)}>{c.refLine(l, run.supersedes.version, run.supersedes.run)}</a>]);
  if (run.supersededBy) items.push([c.facts.supersededBy(l), <a href={poolHref(query, detail.id, run.supersededBy.version, run.supersededBy.run)}>{c.refLine(l, run.supersededBy.version, run.supersededBy.run)}</a>]);
  if (run.state === "withdrawn") {
    items.push([c.facts.withdrawer(l), <Person l={l} id={run.withdrawer} viewer={viewer} />]);
    items.push([c.facts.withdrawReason(l), withdrawReasonLabel(l, run.withdrawReason)]);
  }
  items.push([c.facts.algorithm(l), <Ltr v={run.algorithm} />]);
  return (
    <Section id="b03-run-facts" title={c.runFactsTitle(l)}>
      <Facts items={items} />
      {run.steps.length > 0 && (
        <div className="b03-table-wrap">
          <table className="b03-table" id="b03-run-steps">
            <caption>{c.stepsViewTitle(l)}</caption>
            <thead>
              <tr><th scope="col">{c.colStep(l)}</th><th scope="col" className="b03-num">{c.colAmount(l)}</th><th scope="col">{c.colStaged(l)}</th><th scope="col" className="b03-num">{c.facts.weightSum(l)}</th><th scope="col">{c.colRemainder(l)}</th></tr>
            </thead>
            <tbody>
              {run.steps.map((s, i) => (
                <tr key={s.kind + i}>
                  <th scope="row">{stepLabel(l, s.kind)}</th>
                  <td className="b03-num"><Money amount={s.amount} currency={cur} /></td>
                  <td>{c.chunksOf(l, s.staged, s.declared)}</td>
                  <td className="b03-num">{s.weightSum ? <Ltr v={s.weightSum} /> : "—"}</td>
                  <td>{s.residual ? <><Money amount={s.residual} currency={cur} />{s.residualReason && <> · {residualReasonLabel(l, s.residualReason)}</>}</> : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export function Settlements({ l, run, viewer }: { l: Locale; run: Run; viewer: string }) {
  const rows = [...run.settled.map((s) => ({ s, pending: false })), ...(run.pending ? [{ s: run.pending, pending: true }] : [])];
  return (
    <Section id="b03-settlements" title={c.settlementsTitle(l)} note={c.settlementsNote(l)}>
      {rows.length === 0 ? <p className="b03-text">{c.settlementsNone(l)}</p> : (
        <div className="b03-table-wrap">
          <table className="b03-table b03-table-stack" id="b03-settlement-table">
            <thead>
              <tr><th scope="col">{c.colReference(l)}</th><th scope="col">{c.colApprover(l)}</th><th scope="col">{c.colBearer(l)}</th><th scope="col">{c.colProposer(l)}</th><th scope="col">{c.colDeviation(l)}</th><th scope="col">{c.colStep(l)}</th></tr>
            </thead>
            <tbody>
              {rows.map(({ s, pending }) => (
                <tr key={s.reference + (pending ? "|p" : "|" + s.step)} data-b03-pending={pending ? "true" : undefined}>
                  <th scope="row" className="b03-wrap" data-label={c.colReference(l)}><Id v={s.reference} /></th>
                  <td data-label={c.colApprover(l)}>{pending ? <strong>{c.waiting(l)}</strong> : <Person l={l} id={s.approver} viewer={viewer} />}</td>
                  <td data-label={c.colBearer(l)}>{bearerLabel(l, s.bearer)}</td>
                  <td data-label={c.colProposer(l)}><Person l={l} id={s.proposer} viewer={viewer} /></td>
                  <td data-label={c.colDeviation(l)}>{s.deviation ? <strong>{c.yes(l)}</strong> : c.no(l)}</td>
                  <td data-label={c.colStep(l)}>{s.step ? stepLabel(l, s.step) : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}
