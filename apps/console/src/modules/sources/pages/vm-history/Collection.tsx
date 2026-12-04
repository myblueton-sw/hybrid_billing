import type { Locale } from "../../../../shared/types";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import type { Checkpoints, StreamState } from "./api";
import { vc } from "./copy";
import { hoursMinutes, seconds, stampText } from "./format";
import { Code, Count, Facts, Stamp, Worded } from "./parts";
import { streamWords } from "./words";

const duration = (n: number) => <><bdi dir="ltr">{seconds(n)} s</bdi> <span className="vm-secondary">{hoursMinutes(n)}</span></>;

function StateCell({ l, s }: { l: Locale; s: StreamState }) {
  const lines = [];
  if (s.atRisk && s.atRisk.windows > 0) lines.push(<p key="risk"><StatusWord l={l} kind="action" />{vc(l, "stateRisk", { n: s.atRisk.windows.toLocaleString("en-US"), until: stampText(l, s.atRisk.until) })}</p>);
  if (s.expired > 0) lines.push(<p key="expired"><StatusWord l={l} kind="note" />{vc(l, "stateExpired", { n: s.expired.toLocaleString("en-US") })}</p>);
  if (lines.length === 0) lines.push(<p key="none">{s.atRisk ? vc(l, "stateNone") : vc(l, "noneExpired")}</p>);
  return <>{lines}</>;
}

function Range({ l, s }: { l: Locale; s: StreamState }) {
  if (!s.atRisk) return <>{vc(l, "notTracked")}</>;
  if (s.atRisk.windows === 0) return <>{vc(l, "stateNone")}</>;
  return <><Stamp l={l} at={s.atRisk.from} /> – <Stamp l={l} at={s.atRisk.until} /></>;
}

export function CollectionPanel({ l, data }: { l: Locale; data: Checkpoints }) {
  const expired = data.streams.flatMap((s) => s.expiredLatest);
  return (
    <section className="vm-panel" aria-labelledby="vm-collection-title" data-panel="collection" data-item="B02:vm:collection">
      <h2 id="vm-collection-title">{vc(l, "collection")}</h2>
      <p className="vm-lead">{vc(l, "leadCollection")}</p>
      <Facts rows={[
        [vc(l, "retention"), data.retentionSeconds ? duration(data.retentionSeconds) : vc(l, "notSet")],
        [vc(l, "windowLag"), duration(data.windowLagSeconds)],
        [vc(l, "serverTime"), <Stamp key="t" l={l} at={data.serverTime} />],
      ]} />
      <section className="vm-block" aria-labelledby="vm-streams-title">
        <h3 id="vm-streams-title">{vc(l, "streams")}</h3>
        <div className="table-wrap">
          <table className="data-table row-list vm-streams">
            <caption className="visually-hidden">{vc(l, "streams")}</caption>
            <colgroup>{[16, 18, 12, 24, 12, 18].map((w, n) => <col key={n} className={"vm-w" + w} />)}</colgroup>
            <thead><tr>
              <th scope="col">{vc(l, "colStream")}</th><th scope="col">{vc(l, "colApplied")}</th><th scope="col" className="cell-num">{vc(l, "colAtRisk")}</th>
              <th scope="col">{vc(l, "colRange")}</th><th scope="col" className="cell-num">{vc(l, "colExpired")}</th><th scope="col">{vc(l, "colState")}</th>
            </tr></thead>
            <tbody>{data.streams.map((s) => (
              <tr key={s.stream} data-stream={s.stream}>
                <th scope="row" data-label={vc(l, "colStream")}><Worded l={l} words={streamWords} code={s.stream} /></th>
                <td data-label={vc(l, "colApplied")}>{s.checkpoint ? <Stamp l={l} at={s.checkpoint.to} /> : vc(l, "notCollected")}</td>
                <td data-label={vc(l, "colAtRisk")} className="cell-num">{s.atRisk ? <Count l={l} n={s.atRisk.windows} /> : vc(l, "notTracked")}</td>
                <td data-label={vc(l, "colRange")}><Range l={l} s={s} /></td>
                <td data-label={vc(l, "colExpired")} className="cell-num"><Count l={l} n={s.expired} /></td>
                <td data-label={vc(l, "colState")} data-row-wide=""><StateCell l={l} s={s} /></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
        {expired.length > 0 && (
          <details className="vm-details">
            <summary>{vc(l, data.streams.some((s) => s.expired > s.expiredLatest.length) ? "expiredShowMore" : "expiredShow", { n: Math.max(...data.streams.map((s) => s.expiredLatest.length)) })}</summary>
            <ul className="vm-windows">{expired.map((w, n) => <li key={n}><Worded l={l} words={streamWords} code={w.stream} /> <Stamp l={l} at={w.from} /> – <Stamp l={l} at={w.to} /> <Code l={l} v={w.collection} /></li>)}</ul>
          </details>
        )}
        <p className="vm-secondary">{vc(l, "resumeNote")}</p>
      </section>
    </section>
  );
}
