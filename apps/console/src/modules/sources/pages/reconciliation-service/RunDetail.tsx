import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { EvictedRun, LiveRun } from "./api";
import { basisText, categoryText, rc, reasonText, refusalText, stateText, verdictText, voidReasonText } from "./copy";
import { indicatorsOf, reasonGroups, type BillingState, type CostState, type ReasonGroup } from "./model";
import { Code, CodeLine, Facts, Joined, Money, Reason, Stamp } from "./parts";

const groupKey: Record<ReasonGroup, "groupPermanent" | "groupResolve" | "groupTemporary" | "groupNotes"> = {
  permanent: "groupPermanent", resolve: "groupResolve", temporary: "groupTemporary", notes: "groupNotes",
};

function billingWord(l: Locale, s: BillingState, raw: string) {
  return s === "ready" ? rc(l, "readyToBill") : s === "not_ready" ? rc(l, "notReady") : rc(l, "unrecognised", { v: raw });
}

function costWord(l: Locale, s: CostState, raw: string) {
  return s === "determined" ? rc(l, "determined") : s === "undetermined" ? rc(l, "undetermined") : rc(l, "unrecognised", { v: raw });
}

export function Subject({ l, d, heading }: { l: Locale; d: { run: string; issuer: string; account: string; document: string; revision: number; currency: string }; heading: ReactNode }) {
  return (
    <header className="rs-detail-head" data-review-item="S06:recon:field:subject">
      {heading}
      <p className="rs-subject"><Joined items={[<Code v={d.issuer} />, <Code v={d.account} />, <Code v={d.document} />, <>{rc(l, "colRevision")} <Code v={"r" + d.revision} /></>, <Code v={d.currency} />]} /></p>
    </header>
  );
}

export function Standing({ l, d }: { l: Locale; d: LiveRun }) {
  const ind = indicatorsOf(d.readiness);
  const groups = reasonGroups(d.readiness);
  const costLower = ind.cost === "determined" ? rc(l, "costWord") : ind.cost === "undetermined" ? rc(l, "costWordNot") : rc(l, "unrecognised", { v: d.readiness.cost });
  return (
    <section className="rs-section" aria-labelledby="rs-standing-title">
      <h4 id="rs-standing-title">{rc(l, "current")}</h4>
      <p className="rs-note">{rc(l, "rechecked")}</p>
      <dl className="rs-indicators">
        <div data-review-item="S06:recon:field:readiness" data-indicator="billing" data-value={ind.billing}>
          <dt>{rc(l, "billing")}</dt><dd className="rs-indicator-value">{billingWord(l, ind.billing, d.readiness.verdict)}</dd>
        </div>
        <div data-review-item="S06:recon:field:cost" data-indicator="cost" data-value={ind.cost}>
          <dt>{rc(l, "cost")}</dt><dd className="rs-indicator-value">{costWord(l, ind.cost, d.readiness.cost)}</dd>
        </div>
      </dl>
      <p className="rs-combined">{rc(l, "combined", { billing: billingWord(l, ind.billing, d.readiness.verdict), cost: costLower })}</p>
      {groups.length === 0 ? <p>{rc(l, "noReasons")}</p> : groups.map((g) => (
        <div key={g.group} className="rs-reason-group" data-group={g.group}>
          <h5>{rc(l, groupKey[g.group])}</h5>
          <ul className="rs-reasons">{g.codes.map((c) => <Reason key={c} text={reasonText(l, c)} code={c} />)}</ul>
        </div>
      ))}
      <Facts id="rs-line-standing" rows={[[rc(l, "lineStanding"), d.lineStanding ? <span data-review-item="S06:recon:field:line-standing">{reasonText(l, d.lineStanding)}<CodeLine v={d.lineStanding} /></span> : "—"]]} />
      {d.billingLink && ind.billing !== "ready" && <p className="rs-warning live-strong">{rc(l, "linkedNotReady")}</p>}
    </section>
  );
}

export function Amounts({ l, d }: { l: Locale; d: LiveRun }) {
  return (
    <section className="rs-section" aria-labelledby="rs-amounts-title">
      <h4 id="rs-amounts-title">{rc(l, "amounts")}</h4>
      <dl className="rs-amounts" data-review-item="S06:recon:field:sides">
        <div><dt>{rc(l, "documentSide")}</dt><dd>{d.total ? <Money amount={d.total} currency={d.currency} /> : "—"}</dd></div>
        <div><dt>{rc(l, "internalSide")}</dt><dd>{d.internalPosted && d.internal ? <Money amount={d.internal} currency={d.currency} /> : <span className="rs-pending">{rc(l, "internalPending")}</span>}</dd></div>
        <div data-review-item="S06:recon:field:residual"><dt>{rc(l, "residual")}</dt><dd>{d.internalPosted && d.residual ? <Money amount={d.residual} currency={d.currency} /> : <span className="rs-pending">{rc(l, "internalPending")}</span>}</dd></div>
        <div><dt>{rc(l, "explained")}</dt><dd>{d.explained ? <Money amount={d.explained} currency={d.currency} /> : <span className="rs-pending">{rc(l, "noExplanation")}</span>}</dd></div>
      </dl>
      <h5>{rc(l, "categories")}</h5>
      {d.state === "open" && <p className="rs-note">{rc(l, "openCategories")}</p>}
      {d.categories.length === 0 ? <p>{rc(l, "noCategories")}</p> : (
        <div className="live-table rs-table-wrap">
          <table className="rs-table">
            <thead><tr><th scope="col">{rc(l, "colCategory")}</th><th scope="col" className="rs-num">{rc(l, "colLines")}</th><th scope="col" className="rs-num">{rc(l, "colAmount")}</th></tr></thead>
            <tbody>{d.categories.map((c) => <tr key={c.category}><td data-label={rc(l, "colCategory")}>{categoryText(l, c.category)} <Code v={c.category} /></td><td data-label={rc(l, "colLines")} className="rs-num"><bdi dir="ltr">{c.lines}</bdi></td><td data-label={rc(l, "colAmount")} className="rs-num"><Money amount={c.amount} currency={d.currency} /></td></tr>)}</tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function AsRecorded({ l, d }: { l: Locale; d: LiveRun }) {
  const closed = d.recorded.verdict !== "";
  return (
    <section className="rs-section" aria-labelledby="rs-recorded-title" data-review-item="S06:recon:field:recorded">
      <h4 id="rs-recorded-title">{rc(l, "asRecorded")}</h4>
      {closed ? (
        <>
          <p className="rs-note">{rc(l, "asRecordedNote")}</p>
          <Facts rows={[
            [rc(l, "recordedVerdict"), verdictText(l, d.recorded.verdict)],
            [rc(l, "recordedReconciled"), d.recorded.reconciled ? rc(l, "yes") : rc(l, "no")],
            [rc(l, "recordedUnchecked"), <bdi dir="ltr">{d.recorded.unchecked}</bdi>],
          ]} />
        </>
      ) : <p>{rc(l, "neverClosed")}</p>}
    </section>
  );
}

export function Links({ l, d }: { l: Locale; d: LiveRun }) {
  const doc = d.documentLink, counted = d.countedLink, billing = d.billingLink, pool = d.poolBalance;
  return (
    <section className="rs-section rs-links" aria-labelledby="rs-links-title" data-review-item="S06:recon:field:links">
      <h4 id="rs-links-title">{rc(l, "links")}</h4>
      <h5>{rc(l, "documentLink")}</h5>
      {doc ? <Facts rows={[[rc(l, "period"), <Code v={doc.period} />], [rc(l, "manifest"), <Code v={String(doc.manifest)} />], [rc(l, "artifact"), <Code v={doc.artifact} />],
        [rc(l, "extracted"), doc.extracted ? rc(l, "yes") : rc(l, "no")], [rc(l, "documentLines"), <bdi dir="ltr">{doc.lines}</bdi>]]} /> : <p>{rc(l, "noDocument")}</p>}
      <h5>{rc(l, "countedLink")}</h5>
      {counted ? <Facts rows={[[rc(l, "countedRuns"), <>{counted.runs.map((r) => <Code key={r} v={r} />)}</>], [rc(l, "rows"), <bdi dir="ltr">{counted.rows}</bdi>], [rc(l, "digest"), <details className="audit-fold"><summary>{l==="ko"?"감사 상세":l==="ar"?"تفاصيل التدقيق":"Audit details"}</summary><CodeLine v={counted.digest} long /></details>]]} /> : <p>{rc(l, "noCounted")}</p>}
      <h5>{rc(l, "billingLink")}</h5>
      {billing ? <Facts rows={[[rc(l, "customer"), <Code v={billing.customer} />], [rc(l, "period"), <Code v={billing.period} />], [rc(l, "artifact"), <Code v={billing.artifact} />],
        [rc(l, "sealed"), billing.sealed ? rc(l, "yes") : rc(l, "no")], [rc(l, "linkedAt"), <Stamp l={l} at={billing.linked} />]]} /> : <p>{rc(l, "noBilling")}</p>}
      <p className="rs-note">{rc(l, "billingNote")}</p>
      <h5>{rc(l, "poolBalance")}</h5>
      {pool ? <Facts rows={[[rc(l, "pool"), <><Code v={pool.kind} /> <Code v={pool.pool} /> <Code v={"v" + pool.version} /></>], [rc(l, "total"), <Money amount={pool.total} currency={d.currency} />],
        [rc(l, "allocated"), <Money amount={pool.allocated} currency={d.currency} />], [rc(l, "residual"), <Money amount={pool.residual} currency={d.currency} />]]} /> : <p>{rc(l, "noPool")}</p>}
    </section>
  );
}

export function Changes({ l, d, voidActions, onDocument }: { l: Locale; d: LiveRun; voidActions?: ReactNode; onDocument?: () => void }) {
  const block = (kind: "void" | "correction", codes: string[]) => (
    <div className="rs-change" data-change={kind}>
      {codes.length === 0 ? <p>{rc(l, kind === "void" ? "voidClear" : "correctionClear")}</p> : (
        <>
          <p>{rc(l, kind === "void" ? "voidRefused" : "correctionRefused")}</p>
          <ul className="rs-reasons">{codes.map((c) => <Reason key={c} text={refusalText(l, kind, c, d.revision)} code={c} />)}</ul>
        </>
      )}
    </div>
  );
  return (
    <section className="rs-section" aria-labelledby="rs-changes-title" data-review-item="S06:recon:field:refusals">
      <h4 id="rs-changes-title">{rc(l, "changes")}</h4>
      {d.state === "voided" && voidActions ? null : d.refusals.void.length === 0 && d.refusals.correction.length === 0 ? <p>{rc(l, "noBlock")}</p> : <>{block("void", d.refusals.void)}{block("correction", d.refusals.correction)}</>}
      {d.pendingVoid && (
        <div data-review-item="S06:recon:field:pending-void">
          <h5 className="rs-pending-title">{rc(l, "pendingVoid")}</h5>
          <Facts rows={[[rc(l, "voidReason"), voidReasonText(l, d.pendingVoid.reason)], [rc(l, "proposer"), <Code v={d.pendingVoid.proposer} />], [rc(l, "proposed"), <Stamp l={l} at={d.pendingVoid.proposed} />]]} />
        </div>
      )}
      {voidActions}
      {onDocument && d.basis === "provider_document" && <p><button type="button" className="rs-link" onClick={onDocument}>{rc(l, "toDocument")}</button></p>}
    </section>
  );
}

export function LiveDetail({ l, d, heading, actions, voidActions, onDocument }: { l: Locale; d: LiveRun; heading: ReactNode; actions?: ReactNode; voidActions?: ReactNode; onDocument?: () => void }) {
  return (
    <article className="rs-detail" aria-labelledby="rs-detail-title">
      <Subject l={l} d={d} heading={heading} />
      <p className="rs-note rs-meta"><Joined items={[basisText(l, d.basis), stateText(l, d.state), ...(d.superseded ? [rc(l, "colSuperseded")] : []), ...(d.voidReason ? [voidReasonText(l, d.voidReason)] : []),
        rc(l, "openedUnder", { n: d.profile }), <>{rc(l, "opened")} <Stamp l={l} at={d.opened} /></>, <>{rc(l, "colChanged")} <Stamp l={l} at={d.changed} /></>]} /></p>
      <Standing l={l} d={d} />
      <Amounts l={l} d={d} />
      <AsRecorded l={l} d={d} />
      {actions}
      <Changes l={l} d={d} voidActions={voidActions} onDocument={onDocument} />
      <Links l={l} d={d} />
    </article>
  );
}

export function TombstoneDetail({ l, d, heading }: { l: Locale; d: EvictedRun; heading: ReactNode }) {
  const s = d.tombstone;
  return (
    <article className="rs-detail" aria-labelledby="rs-detail-title" data-review-item="S06:recon:state:tombstone">
      <Subject l={l} d={{ run: d.run, ...s }} heading={heading} />
      <p className="rs-notice" role="status">{s.evictedAt ? <>{rc(l, "tombstoneAt", { at: "\u0000" }).split("\u0000")[0]}<Stamp l={l} at={s.evictedAt} />{rc(l, "tombstoneAt", { at: "\u0000" }).split("\u0000")[1]}</> : rc(l, "tombstone")}</p>
      <section className="rs-section" aria-labelledby="rs-tomb-title">
        <h4 id="rs-tomb-title">{rc(l, "asRecorded")}</h4>
        <Facts rows={[
          [rc(l, "basis"), basisText(l, s.basis)],
          [rc(l, "colState"), stateText(l, s.state)],
          [rc(l, "recordedVerdict"), verdictText(l, s.verdict)],
          [rc(l, "recordedReconciled"), s.reconciled ? rc(l, "yes") : rc(l, "no")],
          [rc(l, "recordedUnchecked"), <bdi dir="ltr">{s.unchecked}</bdi>],
          [rc(l, "documentSide"), s.total ? <Money amount={s.total} currency={s.currency} /> : "—"],
          [rc(l, "internalSide"), s.internal ? <Money amount={s.internal} currency={s.currency} /> : "—"],
          [rc(l, "residual"), s.residual ? <Money amount={s.residual} currency={s.currency} /> : "—"],
          [rc(l, "explained"), s.explained ? <Money amount={s.explained} currency={s.currency} /> : "—"],
          [rc(l, "customer"), s.customer ? <Code v={s.customer} /> : rc(l, "noCustomer")],
          [rc(l, "period"), <Code v={s.period} />],
          [rc(l, "voidReason"), s.voidReason ? voidReasonText(l, s.voidReason) : "—"],
          [rc(l, "colSuperseded"), s.superseded ? rc(l, "yes") : rc(l, "no")],
          [rc(l, "digest"), <details className="audit-fold"><summary>{l==="ko"?"감사 상세":l==="ar"?"تفاصيل التدقيق":"Audit details"}</summary><CodeLine v={s.digest} long /></details>],
          [rc(l, "opened"), <Stamp l={l} at={s.opened} />],
        ]} />
      </section>
    </article>
  );
}
