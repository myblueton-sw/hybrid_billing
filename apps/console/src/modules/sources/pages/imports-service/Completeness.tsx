import { useRef, useState } from "react";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono, ReadState, Stamp, usePaged, useRead, PagedNav, PagedSummary } from "../../../../shared/preservation/parts";
import { AdminError, type Outcome } from "../../../../service/admin";
import type { Manifest, Subject, SubjectStatus } from "./api";
import { ic } from "./copy";
import { safeText } from "./model";
import { BlockerTable } from "./Quarantine";
import { describeFor, intakeTarget } from "./Files";
import type { IntakeContext } from "./Screen";

export function Completeness({ ctx }: { ctx: IntakeContext }) {
  const { l, generation, subject } = ctx;
  if (!subject) return <section className="pv-section"><h3>{ic.status(l)}</h3><p className="pv-note">{ic.chooseSubject(l)}</p></section>;
  return <SubjectView ctx={ctx} subject={subject} key={`${subject.provider}|${subject.scope}|${subject.period}|${generation}`} />;
}

function SubjectView({ ctx, subject }: { ctx: IntakeContext; subject: Subject }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.status(subject), `status${generation}`);
  return (
    <ReadState l={l} title={ic.status(l)} read={got.read} onRetry={got.reload}>
      {(s) => (
        <>
          <Status ctx={ctx} s={s} subject={subject} />
          <section className="pv-section" aria-labelledby="ik-c-blockers">
            <h3 id="ik-c-blockers">{ic.blockersTitle(l)}</h3>
            <BlockerTable l={l} blockers={s.blockers} total={s.blocker_total} />
          </section>
          {s.latest_manifest > 0 && <ManifestRecords ctx={ctx} subject={subject} number={s.latest_manifest} />}
          <Withdraw ctx={ctx} />
        </>
      )}
    </ReadState>
  );
}

function Status({ ctx, s, subject }: { ctx: IntakeContext; s: SubjectStatus; subject: Subject }) {
  const { l, api, onDone, onSignOut, revision } = ctx;
  const [open, setOpen] = useState(false);
  const [mustOther, setMustOther] = useState(false);
  const ready = s.would_refuse === "none";
  return (
    <section className="pv-section" aria-labelledby="ik-status">
      <div className="pv-head">
        <h3 id="ik-status">{ic.status(l)}</h3>
        <button type="button" className="live-secondary" aria-expanded={open} onClick={() => setOpen(!open)}>{ic.publish(l)}</button>
      </div>
      <div className={ready ? "live-note-rule ik-verdict" : "live-error ik-verdict"} role="status" data-would-refuse={s.would_refuse}>
        <p className="live-strong">{ic.wouldRefuse(l, s.would_refuse)}{mustOther && <> · {ic.otherPublisher(l)}</>}</p>
      </div>
      {s.originals_unavailable && <div className="live-error" role="status"><p>{ic.originalsUnavailable(l)}</p></div>}
      <dl className="pv-facts ik-facts">
        <div><dt>{ic.latest(l)}</dt><dd>{s.latest_manifest > 0 ? <bdi dir="ltr" className="live-mono">{s.latest_manifest}</bdi> : ic.noManifest(l)}</dd></div>
        <div><dt>{ic.colState(l)}</dt><dd>{ic.differs(l, s.differs)}</dd></div>
        <div><dt>{ic.staging(l)}</dt><dd><bdi dir="ltr">{s.staging}</bdi></dd></div>
        <div><dt>{ic.colWhat(l)}</dt><dd><bdi dir="ltr">{s.blocker_total}</bdi></dd></div>
        <div className="pv-span"><dt>{ic.behind(l)}</dt><dd><Counted v={s.behind} /></dd></div>
        <div className="pv-span"><dt>{ic.sameBytes(l)}</dt><dd><Counted v={s.same_bytes} /></dd></div>
        <div className="pv-span"><dt>{ic.policiesOff(l)}</dt><dd>{s.blocking_off.length === 0 ? ic.noPoliciesOff(l) : <ul className="ik-reasons">{s.blocking_off.map((p) => <li key={p}>{ic.policyOff(l, p)}</li>)}</ul>}</dd></div>
        {s.bytes_unavailable > 0 && <div className="pv-span"><dt>{ic.notHeld(l)}</dt><dd className="live-strong">{ic.unavailableCount(l, s.bytes_unavailable)}</dd></div>}
      </dl>
      {open && (
        <CommandPanel l={l} api={api} refusalTitle={ic.refusedTitle(l)} command="intake.source_publish" target={intakeTarget.subject} expected={revision} proposal={false} action={ic.publish(l)}
          describe={describeFor(l, "intake.source_publish")} note={<p>{ic.publishNote(l)}</p>}
          final={(err) => { const self = err instanceof AdminError && err.failure === "self"; if (self) setMustOther(true); return self; }}
          fixed={{ provider: subject.provider, scope: subject.scope, period: subject.period, expected: String(s.latest_manifest) }}
          facts={[[ic.colSubject(l), <bdi dir="ltr"><Mono v={subject.provider} /> · <Mono v={subject.scope} /> · <Mono v={subject.period} /></bdi>], [ic.latest(l), s.latest_manifest > 0 ? <Mono v={String(s.latest_manifest)} /> : ic.noManifest(l)], [ic.colState(l), ic.wouldRefuse(l, s.would_refuse)]]}
          onClose={() => setOpen(false)} onSignedOut={onSignOut} onDone={(out: Outcome) => { setOpen(false); onDone(ic.published(l, out.fields.manifest ?? "", out.state === "published")); }} />
      )}
    </section>
  );
}

function Counted({ v }: { v: { total: number; items: string[] } }) {
  if (v.total === 0) return <bdi dir="ltr">0</bdi>;
  return <><bdi dir="ltr">{v.total}</bdi>: {v.items.map((d, i) => <span key={d}>{i > 0 ? ", " : ""}<Mono v={d} /></span>)}</>;
}

function ManifestRecords({ ctx, subject, number }: { ctx: IntakeContext; subject: Subject; number: number }) {
  const { l, reads } = ctx;
  const meta = useRef<Manifest | null>(null);
  const list = usePaged(async (after, limit) => {
    const m = await reads.manifest(subject, number, after, limit);
    meta.current = m;
    const next = after + m.records.length < m.records_total ? after + m.records.length : null;
    return { page: { total: m.records_total, after, limit, next }, rows: m.records };
  }, `manifest${number}`);
  return (
    <section className="pv-section" aria-labelledby="ik-manifest">
      <h3 id="ik-manifest">{ic.manifest(l)} <bdi dir="ltr" className="live-mono">{number}</bdi></h3>
      <p className="pv-note">{ic.safeLead(l)}</p>
      <ReadState l={l} title={ic.manifest(l)} read={list.read} onRetry={list.reload}>
        {(data) => meta.current?.evicted ? <p className="pv-empty">{ic.manifestEvicted(l)}</p> : (
          <>
            {meta.current?.originals_unavailable && <div className="live-error" role="status"><p>{ic.originalsUnavailable(l)}</p></div>}
            <p className="pv-note">{ic.colReceived(l)}: <Stamp l={l} at={meta.current?.at ?? ""} /></p>
            <PagedSummary l={l} list={data} summary={list.summary} />
            <div className="live-table pv-table-wrap">
              <table className="pv-table">
                <caption className="visually-hidden">{ic.manifest(l)}</caption>
                <thead><tr><th scope="col">{ic.colKey(l)}</th><th scope="col">{ic.colLocator(l)}</th><th scope="col" className="pv-num">{ic.colAmount(l)}</th><th scope="col">{ic.colCurrency(l)}</th><th scope="col">{ic.colFile(l)}</th></tr></thead>
                <tbody>
                  {data.rows.map((r) => (
                    <tr key={r.artifact + r.key}>
                      <td className="pv-first"><Mono v={safeText(r.key)} /></td>
                      <td data-label={ic.colLocator(l)}><Mono v={safeText(r.locator)} /></td>
                      <td data-label={ic.colAmount(l)} className="pv-num"><Mono v={safeText(r.amount)} /></td>
                      <td data-label={ic.colCurrency(l)}><Mono v={safeText(r.currency)} /></td>
                      <td data-label={ic.colFile(l)}><Mono v={r.artifact} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <PagedNav l={l} title={ic.manifest(l)} list={data} go={list.go} />
          </>
        )}
      </ReadState>
    </section>
  );
}

function Withdraw({ ctx }: { ctx: IntakeContext }) {
  const { l, api, onDone, onSignOut, revision } = ctx;
  const [open, setOpen] = useState(false);
  return (
    <section className="pv-section" aria-labelledby="ik-withdraw">
      <div className="pv-head">
        <h3 id="ik-withdraw">{ic.withdraw(l)}</h3>
        <button type="button" className="live-secondary" aria-expanded={open} onClick={() => setOpen(!open)}>{ic.withdraw(l)}</button>
      </div>
      <p className="pv-note">{ic.withdrawNote(l)}</p>
      {open && (
        <CommandPanel l={l} api={api} refusalTitle={ic.refusedTitle(l)} command="intake.source_revision_withdraw_propose" target={intakeTarget.subject} expected={revision} proposal action={ic.withdraw(l)}
          describe={describeFor(l, "intake.source_revision_withdraw_propose")}
          fields={[{ name: "document", label: ic.document(l), kind: "id" }, { name: "revision", label: ic.revision(l), kind: "id", hint: ic.revisionHint(l) }]}
          onClose={() => setOpen(false)} onSignedOut={onSignOut} onDone={(out: Outcome) => { setOpen(false); onDone(ic.proposed(l, out.fields.proposal ?? "")); }} />
      )}
    </section>
  );
}
