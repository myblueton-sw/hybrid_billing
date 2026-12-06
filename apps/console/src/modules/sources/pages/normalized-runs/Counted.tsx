import { useState } from "react";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono, ReadState, useRead } from "../../../../shared/preservation/parts";
import type { Effective, Subject } from "./api";
import { nc } from "./copy";
import { describeFor, runTarget, SubjectLine } from "./parts";
import type { NormalizeContext } from "./Screen";
import { InputPrepare } from "./InputPrepare";

export function Counted({ ctx }: { ctx: NormalizeContext }) {
  const { l, reads, generation, subject } = ctx;
  if (!subject) return <section className="pv-section"><h3>{nc.counted(l)}</h3><p className="pv-note">{nc.chooseSubject(l)}</p></section>;
  return <CountedView ctx={ctx} subject={subject} key={`${subject.provider}|${subject.scope}|${subject.period}|${generation}`} read={() => reads.effective(subject)} />;
}

function CountedView({ ctx, subject, read }: { ctx: NormalizeContext; subject: Subject; read: () => Promise<Effective> }) {
  const { l } = ctx;
  const got = useRead(read, "effective");
  return (
    <ReadState l={l} title={nc.counted(l)} read={got.read} onRetry={got.reload}>
      {(e) => (
        <>
          <section className="pv-section" aria-labelledby="nz-counted">
            <h3 id="nz-counted">{nc.counted(l)}</h3>
            <p className="pv-note">{nc.lossNote(l)}</p>
            <div className={e.usable ? "live-note-rule nz-verdict" : "live-error nz-verdict"} role="status" data-usable={e.usable} data-standing={e.standing}>
              <p className="live-strong">{nc.usable(l)}: {e.usable ? nc.yes(l) : nc.no(l)}{!e.usable && <> · {nc.notUsableBecause(l)}: {nc.standing(l, e.standing)} <Mono v={e.standing} /></>}</p>
            </div>
            {e.counted_conflict && <div className="live-error" role="status"><p>{nc.conflict(l)}</p></div>}
            <dl className="pv-facts nz-facts">
              <div className="pv-span"><dt>{nc.subject(l)}</dt><dd><SubjectLine s={subject} /></dd></div>
              <div><dt>{nc.colRun(l)}</dt><dd>{e.run ? <Mono v={e.run} /> : nc.none(l)}</dd></div>
              <div><dt>{nc.manifest(l)}</dt><dd>{e.manifest ? <Mono v={String(e.manifest)} /> : nc.none(l)}</dd></div>
              <div><dt>{nc.colState(l)}</dt><dd className="live-strong">{nc.standing(l, e.standing)}</dd></div>
              <div><dt>{nc.supersededRun(l)}</dt><dd>{e.superseded ? <Mono v={e.superseded} /> : nc.none(l)}</dd></div>
            </dl>
          </section>
          <InputPrepare ctx={ctx} e={e} />
          <Replacement ctx={ctx} subject={subject} e={e} />
        </>
      )}
    </ReadState>
  );
}

function Replacement({ ctx, subject, e }: { ctx: NormalizeContext; subject: Subject; e: Effective }) {
  const { l, api, reads, revision, onDone, onSignOut, session } = ctx;
  const [open, setOpen] = useState("");
  const runs = useRead(() => reads.runs(subject, 0, 100), "replacement-runs");
  const rep = e.replacement;
  const opener = runs.read.state === "ready" && rep ? runs.read.data.rows.find((r) => r.run === rep.run)?.opener ?? "" : "";
  const mine = !!rep && rep.proposer === session.user;
  const openedByMe = !!opener && opener === session.user;
  return (
    <section className="pv-section" aria-labelledby="nz-replacement">
      <h3 id="nz-replacement">{nc.pendingReplacement(l)}</h3>
      {!rep ? <p className="pv-empty">{nc.noReplacement(l)}</p> : (
        <>
          <dl className="pv-facts nz-facts">
            <div><dt>{nc.colRun(l)}</dt><dd><Mono v={rep.run} /></dd></div>
            <div><dt>{nc.proposer(l)}</dt><dd><Mono v={rep.proposer} /></dd></div>
            <div><dt>{nc.openedBy(l)}</dt><dd>{opener ? <Mono v={opener} /> : nc.none(l)}</dd></div>
          </dl>
          <div className="live-buttons nz-actions">
            {openedByMe && !mine && <p className="pv-note live-strong">{nc.openerCannot(l)}</p>}
            {!mine && !openedByMe && <button type="button" className="live-secondary" aria-expanded={open === "approve"} onClick={() => setOpen(open === "approve" ? "" : "approve")}>{nc.approveReplace(l)}</button>}
            {mine && <button type="button" className="live-secondary" aria-expanded={open === "withdraw"} onClick={() => setOpen(open === "withdraw" ? "" : "withdraw")}>{nc.withdrawProposal(l)}</button>}
          </div>
          {open === "approve" && (
            <CommandPanel l={l} api={api} command="normalization.normalized_run_replace_approve" target={runTarget(rep.run)} expected={revision} proposal={false} approving
              refusalTitle={nc.refusedTitle(l)} action={nc.approveReplace(l)} describe={describeFor(l, "normalization.normalized_run_replace_approve")}
              note={<p className="live-strong">{nc.openerCannot(l)}</p>}
              facts={[[nc.colRun(l), <Mono v={rep.run} />], [nc.counted(l), e.run ? <Mono v={e.run} /> : nc.none(l)], [nc.proposer(l), <Mono v={rep.proposer} />],
                [nc.openedBy(l), opener ? <Mono v={opener} /> : nc.none(l)], [nc.approver(l), <Mono v={session.user} />]]}
              onClose={() => setOpen("")} onSignedOut={onSignOut} onDone={() => { setOpen(""); onDone(nc.approvedDone(l)); }} />
          )}
          {open === "withdraw" && (
            <CommandPanel l={l} api={api} command="normalization.normalized_run_replace_withdraw" target={runTarget(rep.run)} expected={revision} proposal={false}
              refusalTitle={nc.refusedTitle(l)} action={nc.withdrawProposal(l)} describe={describeFor(l, "normalization.normalized_run_replace_withdraw")}
              facts={[[nc.colRun(l), <Mono v={rep.run} />]]} onClose={() => setOpen("")} onSignedOut={onSignOut} onDone={() => { setOpen(""); onDone(nc.withdrawn(l)); }} />
          )}
        </>
      )}
    </section>
  );
}
