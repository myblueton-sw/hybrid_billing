import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { RunList as Runs, RunRow } from "./api";
import { rc, stateText, verdictText } from "./copy";
import { Code, CodeLine, Stamp } from "./parts";
import { StatusBadge, type BadgeTone } from "../../../../shared/controls/StatusBadge";

const stateTone: Record<string, BadgeTone> = { open: "info", closed: "neutral", voided: "warning" };
const verdictTone: Record<string, BadgeTone> = { explained: "success", unexplained: "warning" };

export function RunTable({ l, list, selected, onSelect, hint }: { l: Locale; list: Runs; selected: string; onSelect: (run: string) => void; hint?: ReactNode }) {
  if (list.rows.length === 0) return <p className="rs-empty" data-review-item="S06:recon:state:list-empty">{list.after === 0 ? rc(l, "empty") : rc(l, "noRows")}</p>;
  return (
    <>
      <p className="rs-count" role="status">{rc(l, "shown", { n: list.rows.length, total: list.total })}</p>
      {hint}
      <div className="live-table rs-table-wrap">
        <table className="rs-table rs-runs" data-review-item="S06:recon:list:runs">
          <caption className="visually-hidden">{rc(l, "runs")}</caption>
          <thead><tr>
            <th scope="col">{rc(l, "colRun")}</th><th scope="col">{rc(l, "colDocument")}</th>
            <th scope="col" className="rs-full-only">{rc(l, "colState")}</th><th scope="col" className="rs-full-only">{rc(l, "colVerdict")}</th>
            <th scope="col" className="rs-full-only">{rc(l, "colSuperseded")}</th><th scope="col" className="rs-full-only">{rc(l, "colChanged")}</th>
          </tr></thead>
          <tbody>{list.rows.map((r) => <Row key={r.run} l={l} r={r} current={r.run === selected} onSelect={onSelect} />)}</tbody>
        </table>
      </div>
    </>
  );
}

function Row({ l, r, current, onSelect }: { l: Locale; r: RunRow; current: boolean; onSelect: (run: string) => void }) {
  const state = r.evicted ? rc(l, "removed") : stateText(l, r.state);
  const verdict = <>{verdictText(l, r.verdict)}{r.verdict && <> <Code v={r.verdict} /></>}</>;
  return (
    <tr aria-current={current ? "true" : undefined} data-open={current ? "" : undefined}>
      <td data-label={rc(l, "colRun")}>
        <button type="button" className="rs-run-id" aria-label={rc(l, "open", { id: r.run })} onClick={() => onSelect(r.run)}><bdi dir="ltr">{r.run}</bdi></button>
        <span className="rs-compact-only rs-row-sub">{state}{r.superseded ? " · " + rc(l, "colSuperseded") : ""}</span>
        <span className="rs-compact-only rs-row-sub">{rc(l, "verdictLine")} {verdict}</span>
      </td>
      <td data-label={rc(l, "colDocument")}>
        <span className="rs-doc"><CodeLine v={r.issuer} /><CodeLine v={r.account} /><CodeLine v={r.document} /><span className="rs-code-line"><Code v={"r" + r.revision} /> · <Code v={r.currency} /></span></span>
      </td>
      <td data-label={rc(l, "colState")} className="rs-full-only"><StatusBadge tone={r.evicted ? "warning" : stateTone[r.state] ?? "neutral"}>{state}</StatusBadge></td>
      <td data-label={rc(l, "colVerdict")} className="rs-full-only">{r.verdict ? <><StatusBadge tone={verdictTone[r.verdict] ?? "neutral"}>{verdictText(l, r.verdict)}</StatusBadge> <Code v={r.verdict} /></> : verdict}</td>
      <td data-label={rc(l, "colSuperseded")} className="rs-full-only">{r.superseded ? rc(l, "yes") : rc(l, "no")}</td>
      <td data-label={rc(l, "colChanged")} className="rs-full-only rs-nowrap"><Stamp l={l} at={r.changed} /></td>
    </tr>
  );
}

export function RunPager({ l, list, onPage }: { l: Locale; list: Runs; onPage: (after: number) => void }) {
  const hasPrevious = list.after > 0, hasNext = list.after + list.rows.length < list.total;
  if (!hasPrevious && !hasNext) return null;
  return (
    <div className="rs-pager">
      {hasPrevious && <button type="button" className="live-secondary rs-button" onClick={() => onPage(Math.max(0, list.after - list.limit))}>{rc(l, "previous")}</button>}
      {hasNext && <button type="button" className="live-secondary rs-button" onClick={() => onPage(list.after + list.rows.length)}>{rc(l, "next")}</button>}
    </div>
  );
}
