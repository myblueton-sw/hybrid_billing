import { Mono, ReadState, Stamp, useRead } from "../../../../shared/preservation/parts";
import type { Blocker, Subject } from "./api";
import { ic } from "./copy";
import { Reasons } from "./Upload";
import type { IntakeContext } from "./Screen";

export function Quarantine({ ctx }: { ctx: IntakeContext }) {
  const { l, reads, generation, subject } = ctx;
  const got = useRead(reads.refusals, "refusals" + generation);
  return (
    <>
      {subject ? <BlockerList ctx={ctx} subject={subject} /> : <section className="pv-section"><h3>{ic.blockersTitle(l)}</h3><p className="pv-note">{ic.chooseSubject(l)}</p></section>}
      <section className="pv-section" aria-labelledby="ik-refusals">
        <h3 id="ik-refusals">{ic.refusals(l)}</h3>
        <p className="pv-note">{ic.refusalsLead(l)}</p>
        <ReadState l={l} title={ic.refusals(l)} read={got.read} onRetry={got.reload}>
          {(data) => (
            <>
              {!data.scanning && <div className="live-error ik-no-scanner" role="status"><p>{ic.noScanner(l)}</p></div>}
              {data.refusals.length === 0 ? <p className="pv-empty">{ic.noRefusals(l)}</p> : (
                <div className="live-table pv-table-wrap">
                  <table className="pv-table">
                    <caption className="visually-hidden">{ic.refusals(l)}</caption>
                    <thead><tr><th scope="col">{ic.colDigest(l)}</th><th scope="col">{ic.colFormat(l)}</th><th scope="col" className="pv-num">{ic.colSize(l)}</th><th scope="col">{ic.colReasons(l)}</th><th scope="col">{ic.colReceived(l)}</th></tr></thead>
                    <tbody>
                      {[...data.refusals].reverse().map((r, i) => (
                        <tr key={r.digest + r.at + i}>
                          <td className="pv-first"><details className="audit-fold"><summary>{l==="ko"?"파일 식별값 보기":l==="ar"?"عرض بصمة الملف":"Show file fingerprint"}</summary><span className="ik-digest"><Mono v={r.digest} /></span></details></td>
                          <td data-label={ic.colFormat(l)}><Mono v={r.format} /></td>
                          <td data-label={ic.colSize(l)} className="pv-num"><bdi dir="ltr">{r.size}</bdi></td>
                          <td data-label={ic.colReasons(l)}><Reasons l={l} codes={r.reasons} /></td>
                          <td data-label={ic.colReceived(l)}><Stamp l={l} at={r.at} /></td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </>
          )}
        </ReadState>
      </section>
    </>
  );
}

function BlockerList({ ctx, subject }: { ctx: IntakeContext; subject: Subject }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.status(subject), `blockers${generation}:${subject.provider}|${subject.scope}|${subject.period}`);
  return (
    <section className="pv-section" aria-labelledby="ik-blockers">
      <h3 id="ik-blockers">{ic.blockersTitle(l)}</h3>
      <ReadState l={l} title={ic.blockersTitle(l)} read={got.read} onRetry={got.reload}>
        {(s) => <BlockerTable l={l} blockers={s.blockers} total={s.blocker_total} />}
      </ReadState>
    </section>
  );
}

export function BlockerTable({ l, blockers, total }: { l: IntakeContext["l"]; blockers: Blocker[]; total: number }) {
  if (total === 0) return <p className="pv-empty">{ic.noBlockers(l)}</p>;
  return (
    <>
      {blockers.length < total && <p className="pv-note">{ic.blockersShown(l, blockers.length, total)}</p>}
      <div className="live-table pv-table-wrap">
        <table className="pv-table">
          <caption className="visually-hidden">{ic.blockersTitle(l)}</caption>
          <thead><tr><th scope="col">{ic.colWhat(l)}</th><th scope="col">{ic.colDocument(l)}</th><th scope="col">{ic.colKey(l)}</th><th scope="col">{ic.colCurrency(l)}</th></tr></thead>
          <tbody>
            {blockers.map((b, i) => (
              <tr key={i} data-blocker={b.what}>
                <td className="pv-first"><span className="live-strong">{ic.blocker(l, b.what)}</span><span className="pv-sub"><Mono v={b.what} /></span></td>
                <td data-label={ic.colDocument(l)}><Mono v={b.document} />{b.collection && <span className="pv-sub"><Mono v={b.collection} /></span>}</td>
                <td data-label={ic.colKey(l)}><Mono v={b.key} />{b.held_by && <span className="pv-sub">{ic.heldBy(l)} <Mono v={b.held_by} /></span>}</td>
                <td data-label={ic.colCurrency(l)}><Mono v={b.currency} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
