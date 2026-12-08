import { Mono, ReadState, Stamp, useRead } from "../../../../shared/preservation/parts";
import type { RunRow } from "./api";
import { nc } from "./copy";
import { SubjectLine } from "./parts";
import type { NormalizeContext } from "./Screen";

export function History({ ctx }: { ctx: NormalizeContext }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.runs(null, 0, 100), "history" + generation);
  return (
    <ReadState l={l} title={nc.evicted(l)} read={got.read} onRetry={got.reload}>
      {(data) => {
        const gone = data.rows.filter((r) => r.evicted);
        const ended = data.rows.filter((r) => !r.evicted && (r.state === "discarded" || r.state === "abandoned"));
        return (
          <>
            <section className="pv-section" aria-labelledby="nz-ended">
              <h3 id="nz-ended">{nc.ended(l)}</h3>
              {ended.length === 0 ? <p className="pv-empty">{nc.noEnded(l)}</p> : (
                <div className="live-table pv-table-wrap">
                  <table className="pv-table ik-table">
                    <caption className="visually-hidden">{nc.ended(l)}</caption>
                    <thead><tr><th scope="col">{nc.colRun(l)}</th><th scope="col">{nc.colInput(l)}</th><th scope="col">{nc.colState(l)}</th><th scope="col">{nc.colOpened(l)}</th></tr></thead>
                    <tbody>{ended.map((r) => <EndedLine key={r.run} l={l} r={r} />)}</tbody>
                  </table>
                </div>
              )}
            </section>
            <section className="pv-section" aria-labelledby="nz-evicted">
              <h3 id="nz-evicted">{nc.evicted(l)}</h3>
              <p className="pv-note">{nc.evictedLead(l)}</p>
              {gone.length === 0 ? <p className="pv-empty">{nc.noEvicted(l)}</p> : (
                <div className="live-table pv-table-wrap">
                  <table className="pv-table ik-table">
                    <caption className="visually-hidden">{nc.evicted(l)}</caption>
                    <thead><tr><th scope="col">{nc.colRun(l)}</th><th scope="col">{nc.colState(l)}</th><th scope="col" className="pv-num">{nc.colCounts(l)}</th><th scope="col">{nc.removedAt(l)}</th></tr></thead>
                    <tbody>
                      {gone.map((r) => (
                        <tr key={r.run}>
                          <td className="pv-first"><Mono v={r.run} /><span className="pv-sub ik-digest"><Mono v={r.print} /></span>{r.counted && <span className="pv-sub live-strong">{nc.wasCounted(l)}</span>}</td>
                          <td data-label={nc.colState(l)}><span>{nc.state(l, r.state)}</span><span className="pv-sub">{nc.verdict(l, r.format)}</span><span className="pv-sub">{nc.verdict(l, r.billing)}</span></td>
                          <td data-label={nc.colCounts(l)} className="pv-num">{nc.counts(l, r.checked, r.normal, r.errors, r.quarantined)}</td>
                          <td data-label={nc.removedAt(l)}><Stamp l={l} at={r.evicted_at} /></td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </>
        );
      }}
    </ReadState>
  );
}

function EndedLine({ l, r }: { l: NormalizeContext["l"]; r: RunRow }) {
  return (
    <tr>
      <td className="pv-first"><Mono v={r.run} /></td>
      <td data-label={nc.colInput(l)}><SubjectLine s={r} /><span className="pv-sub">{nc.manifest(l)} <Mono v={String(r.manifest)} /></span></td>
      <td data-label={nc.colState(l)}><span className="live-strong">{nc.state(l, r.state)}</span></td>
      <td data-label={nc.colOpened(l)}><Stamp l={l} at={r.opened} /><span className="pv-sub">{nc.openedBy(l)} <Mono v={r.opener} /></span></td>
    </tr>
  );
}
