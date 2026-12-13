import type { Locale } from "../../../../shared/types";
import type { PoolDetail } from "./api";
import { poolHref } from "./model";
import { c, standingReasonLabel } from "./copy";
import { CalcBadge, Id, Ltr, Period, Person, Section, StateBadge, When } from "./Parts";

export function ApprovalRecord({ l, detail, viewer }: { l: Locale; detail: PoolDetail; viewer: string }) {
  const a = detail.version.approval;
  return (
    <Section id="b01-approval" title={c.approvalTitle(l)}>
      {!a ? <p className="b01-text">{c.approvalNone(l)}</p> : (
        <dl className="b01-facts" data-b01-approval="recorded">
          <div><dt>{c.approver(l)}</dt><dd><Person l={l} id={a.approver} viewer={viewer} /></dd></div>
          <div><dt>{c.reference(l)}</dt><dd><Id v={a.reference} /></dd></div>
          <div><dt>{c.artifact(l)}</dt><dd><Id v={a.artifact} /></dd></div>
          <div><dt>{c.digest(l)}</dt><dd><Id v={a.digest} /></dd></div>
          <div><dt>{c.retainUntil(l)}</dt><dd><When v={a.retainUntil} /></dd></div>
          <div><dt>{c.finalDays(l)}</dt><dd><Ltr v={a.finalDays} /></dd></div>
          {a.attestation && <div><dt>{c.attestation(l)}</dt><dd>{a.attestation === "operator_attested" ? c.attested(l) : <Id v={a.attestation} />}</dd></div>}
        </dl>
      )}
    </Section>
  );
}

export function History({ l, detail, query }: { l: Locale; detail: PoolDetail; query: URLSearchParams }) {
  const shown = detail.version.version;
  return (
    <Section id="b01-history" title={c.historyTitle(l)}>
      <div className="b01-table-wrap">
        <table className="b01-table" id="b01-versions">
          <thead>
            <tr>
              <th scope="col">{c.colVersion(l)}</th><th scope="col">{c.colPeriod(l)}</th><th scope="col">{c.colState(l)}</th><th scope="col">{c.colCalc(l)}</th><th scope="col">{c.facts.standing(l)}</th>
            </tr>
          </thead>
          <tbody>
            {[...detail.versions].reverse().map((r) => (
              <tr key={r.version} aria-current={r.version === shown ? "true" : undefined}>
                <th scope="row">
                  {r.version === shown ? <strong><Ltr v={"v" + r.version} /> <span className="b01-muted">({c.viewing(l)})</span></strong> : <a href={poolHref(query, detail.id, r.version)}><Ltr v={"v" + r.version} /></a>}
                </th>
                <td><Period l={l} start={r.start} end={r.end} /></td>
                <td><StateBadge l={l} state={r.state} /></td>
                <td><CalcBadge l={l} state={r.calculation} /></td>
                <td>{r.standing.result === "current" ? <strong>{c.current(l)}</strong> : r.standing.reasons.map((x) => standingReasonLabel(l, x)).join(", ")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Section>
  );
}

export function Uses({ l, detail }: { l: Locale; detail: PoolDetail }) {
  const uses = detail.version.uses;
  return (
    <Section id="b01-uses" title={c.usesTitle(l)} note={c.usesNote(l)}>
      {uses.length === 0 ? <p className="b01-text">{c.usesNone(l)}</p> : (
        <div className="b01-table-wrap">
          <table className="b01-table">
            <thead><tr><th scope="col">{c.colTarget(l)}</th><th scope="col">{c.colConsumer(l)}</th><th scope="col">{c.colActor(l)}</th><th scope="col">{c.colTaken(l)}</th></tr></thead>
            <tbody>
              {uses.map((u) => (
                <tr key={u.sequence}>
                  <th scope="row"><Id v={u.target} /></th>
                  <td><Id v={u.consumerKind + ":" + u.consumerId} /></td>
                  <td><Id v={u.actor} /></td>
                  <td><When v={u.taken} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export function ApprovalsTab({ l, detail, viewer, query }: { l: Locale; detail: PoolDetail; viewer: string; query: URLSearchParams }) {
  return (
    <>
      <ApprovalRecord l={l} detail={detail} viewer={viewer} />
      <History l={l} detail={detail} query={query} />
      <Uses l={l} detail={detail} />
    </>
  );
}
