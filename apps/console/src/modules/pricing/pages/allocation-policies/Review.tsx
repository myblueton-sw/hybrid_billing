import type { Locale } from "../../../../shared/types";
import type { PoolDetail, Run } from "./api";
import { poolHref, reviewed } from "./model";
import { c, residualReasonLabel } from "./copy";
import { Facts, Id, Money, Person, Section } from "./Parts";

function Differences({ l, detail, run, query }: { l: Locale; detail: PoolDetail; run: Run; query: URLSearchParams }) {
  const review = run.review!;
  const cur = detail.version.currency;
  return (
    <>
      <p className="b03-text" data-b03-compared={review.current ? "current" : "none"}>
        {review.current ? c.comparedWith(l, <a href={poolHref(query, detail.id, review.current.version, review.current.run)}>{c.refLine(l, review.current.version, review.current.run)}</a>) : c.comparedNone(l)}
      </p>
      {review.differences.length > 0 && (
        <div className="b03-table-wrap">
          <table className="b03-table" id="b03-difference-table">
            <caption>{c.differencesTitle(l)}</caption>
            <thead>
              <tr><th scope="col">{c.colTarget(l)}</th><th scope="col" className="b03-num b03-at-narrow">{c.colDifference(l)}</th><th scope="col" className="b03-num">{c.colThisRun(l)}</th><th scope="col" className="b03-num">{c.colPublished(l)}</th><th scope="col" className="b03-num b03-at-roomy">{c.colDifference(l)}</th></tr>
            </thead>
            <tbody>
              {review.differences.map((d) => (
                <tr key={d.target}>
                  <th scope="row">{d.target.startsWith(":") ? <strong>{c.remainderRow(l, run.residualReason ? residualReasonLabel(l, run.residualReason) : "")}</strong> : <Id v={d.target} />}</th>
                  <td className="b03-num b03-at-narrow"><strong><Money amount={d.difference} currency={cur} /></strong></td>
                  <td className="b03-num">{d.amount ? <Money amount={d.amount} currency={cur} /> : <span className="b03-muted">{c.notInRun(l)}</span>}</td>
                  <td className="b03-num">{d.current ? <Money amount={d.current} currency={cur} /> : <span className="b03-muted">{review.current ? c.notInPublished(l) : "—"}</span>}</td>
                  <td className="b03-num b03-at-roomy"><strong><Money amount={d.difference} currency={cur} /></strong></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

export function ReviewSection({ l, detail, run, viewer, query }: { l: Locale; detail: PoolDetail; run: Run; viewer: string; query: URLSearchParams }) {
  const charged = run.purpose === "chargeback";
  return (
    <Section id="b03-review" title={c.reviewTitle(l)}>
      {!charged ? <p className="b03-text">{c.reviewNotChargeback(l)}</p> : !run.review ? <p className="b03-text">{c.reviewNotYet(l)}</p> : (
        <>
          {reviewed(run) ? (
            <Facts items={[[c.reviewedBy(l), <Person l={l} id={run.review.reviewer} viewer={viewer} />], [c.reviewDigest(l), <Id v={run.review.digest} />]]} />
          ) : <p className="b03-text" data-b03-review="pending"><strong>{c.reviewNone(l)}</strong></p>}
          {run.state === "sealed" && <Differences l={l} detail={detail} run={run} query={query} />}
        </>
      )}
    </Section>
  );
}

export function PublicationSection({ l, run, viewer }: { l: Locale; run: Run; viewer: string }) {
  return (
    <Section id="b03-publication" title={c.publicationTitle(l)}>
      {run.wasPublished ? (
        <>
          <p className="b03-text" data-b03-published="true">{c.publishedBy(l, <Person l={l} id={run.publisher} viewer={viewer} />)}</p>
          {run.digest && <Facts items={[[c.facts.digest(l), <Id v={run.digest} />]]} />}
        </>
      ) : <p className="b03-text" data-b03-published="false">{c.notPublished(l)}</p>}
    </Section>
  );
}
