import { useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Session } from "../../../../service/api";
import type { AdminClient, Outcome } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import { preservationReads, type BundleRow, type HoldRow, type PreservationReads, type ProposalRow } from "../../../../shared/preservation/api";
import { pc } from "../../../../shared/preservation/copy";
import { CommandPanel, NoticeReset, useNotice, type Fact } from "../../../../shared/preservation/CommandPanel";
import { Mono, PagedNav, PagedSummary, ReadState, Stamp, usePaged, useRead } from "../../../../shared/preservation/parts";
import { blockReasons, canDecide, deleteReasons, holdScope, releaseReasons, target } from "../../../../shared/preservation/model";
import "../../../../shared/list/list-pattern.css";
import "../../../../shared/preservation/preservation.css";
import { PageDenialFrame } from "../../../../shared/preservation/page-denial";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { Button } from "../../../../shared/controls/Button";

type Ctx = { l: Locale; api: AdminClient; reads: PreservationReads; me: string; onSignOut: () => void; onDone: (text: string) => void; generation: number };

export function PreservationP04({ l, view, session, onSignOut }: { l: Locale; view: string; session: Session; onSignOut: () => void }) {
  const api = useAdminClient();
  const reads = useMemo(() => preservationReads(api), [api]);
  const [notice, setNotice, clearNotice] = useNotice();
  const [generation, setGeneration] = useState(0);
  const onDone = (text: string) => {
    setNotice(text);
    setGeneration((n) => n + 1);
    requestAnimationFrame(() => document.getElementById("pv-p04-notice")?.focus());
  };
  const ctx: Ctx = { l, api, reads, me: session.user, onSignOut, onDone, generation };
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="pv-live pv-p04" data-section={view}>
      <PageDenialFrame l={l} target={screenLocal(l, screenTitles.P04)}>
      <div className="live-toolbar"><h2 id="pv-p04-title" tabIndex={-1}>{pc.title(l)}</h2></div>
      <p className="pv-note">{pc.memoryNote(l)}</p>
      {notice && <div id="pv-p04-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
      {view === "holds" ? <><Holds ctx={ctx} /><Proposals ctx={ctx} /></> : <><Blocked ctx={ctx} /><ExposedList ctx={ctx} /><Deletion ctx={ctx} /></>}
      </PageDenialFrame>
      </div>
    </NoticeReset.Provider>
  );
}

const finish = (ctx: Ctx, what: string, close: () => void) => (out: Outcome) => {
  close();
  const { l } = ctx;
  if (out.state === "proposed") ctx.onDone(pc.proposed(l, out.fields.proposal ?? ""));
  else if (out.fields.hold) ctx.onDone(pc.holdPlaced(l, out.fields.hold, out.fields.exposed ?? "0", out.fields.copies ?? "0"));
  else ctx.onDone(pc.done(l, what));
};

function Holds({ ctx }: { ctx: Ctx }) {
  const { l, api, reads, generation, onSignOut } = ctx;
  const list = usePaged(reads.holds, "holds" + generation);
  const [open, setOpen] = useState("");
  return (
    <section className="pv-section" aria-labelledby="pv-holds">
      <div className="pv-head">
        <h3 id="pv-holds">{pc.holds(l)}</h3>
        <Button type="button" aria-expanded={open === "place"} onClick={() => setOpen(open === "place" ? "" : "place")}>{pc.placeScopeHold(l)}</Button>
      </div>
      <p className="pv-note">{pc.holdsLead(l)}</p>
      {open === "place" && (
        <CommandPanel l={l} api={api} command="preservation.place_hold" target={target.scope} action={pc.placeScopeHold(l)} note={<p>{pc.holdNote(l)}</p>} onClose={() => setOpen("")} onSignedOut={onSignOut}
          onDone={finish(ctx, pc.placeHold(l), () => setOpen(""))}
          fields={[
            { name: "customer", label: pc.field.customer(l), kind: "id" },
            { name: "period", label: pc.field.period(l), kind: "id", hint: pc.field.periodHint(l) },
            { name: "reason", label: pc.field.holdReason(l), kind: "id" },
          ]} />
      )}
      <ReadState l={l} title={pc.holds(l)} read={list.read} onRetry={list.reload}>
        {(data) => data.page.total === 0 ? <p className="pv-empty">{pc.noHolds(l)}</p> : (
          <>
            <PagedSummary l={l} list={data} summary={list.summary} />
            <div className="live-table pv-table-wrap">
              <table className="pv-table">
                <caption className="visually-hidden">{pc.holds(l)}</caption>
                <thead><tr>
                  <th scope="col">{pc.colReason(l)}</th><th scope="col">{pc.colScope(l)}</th><th scope="col">{pc.colPlacer(l)}</th>
                  <th scope="col">{pc.colState(l)}</th><th scope="col">{pc.colAction(l)}</th>
                </tr></thead>
                <tbody>
                  {data.rows.map((h) => <HoldLine key={h.hold_id} ctx={ctx} h={h} open={open === h.hold_id} onOpen={() => setOpen(open === h.hold_id ? "" : h.hold_id)} onClose={() => setOpen("")} />)}
                </tbody>
              </table>
            </div>
            <PagedNav l={l} title={pc.holds(l)} list={data} go={list.go} />
          </>
        )}
      </ReadState>
    </section>
  );
}

function HoldLine({ ctx, h, open, onOpen, onClose }: { ctx: Ctx; h: HoldRow; open: boolean; onOpen: () => void; onClose: () => void }) {
  const { l, api, onSignOut } = ctx;
  const scope = holdScope(h);
  return (
    <>
      <tr>
        <td className="pv-first"><Mono v={h.hold_id} /><span className="pv-sub"><Mono v={h.reason} /></span></td>
        <td data-label={pc.colScope(l)}>
          {scope === "scope" ? <>{pc.colCustomer(l)}: <Mono v={h.customer} /><span className="pv-sub">{pc.colPeriod(l)}: <Mono v={h.period} /></span></>
            : <>{pc.colBundle(l)}: {h.bundles.map((b) => <span key={b} className="pv-chipless"><Mono v={b} /></span>)}</>}
        </td>
        <td data-label={pc.colPlacer(l)}><Mono v={h.placer} /></td>
        <td data-label={pc.colState(l)}>
          <span className="live-strong">{pc.holdState(l, h.state)}</span>
          {h.release_reason && <span className="pv-sub">{pc.releaseReason(l, h.release_reason)}</span>}
          {h.release_proposal && <span className="pv-sub">{pc.releasePending(l, h.release_proposal)}</span>}
        </td>
        <td data-label={pc.colAction(l)}>
          {h.state === "active" && !h.release_proposal ? <Button type="button" aria-expanded={open} onClick={onOpen}>{pc.proposeRelease(l)}</Button> : "—"}
        </td>
      </tr>
      {open && (
        <tr className="pv-follow"><td colSpan={5}>
          <CommandPanel l={l} api={api} command="preservation.propose_release" target={target.hold(h.hold_id)} action={pc.proposeRelease(l)} onClose={onClose} onSignedOut={onSignOut}
            onDone={finish(ctx, pc.proposeRelease(l), onClose)} facts={[[pc.holds(l), <Mono v={h.hold_id} />]]}
            fields={[{ name: "reason", label: pc.field.releaseReason(l), kind: "select", options: releaseReasons.map((r) => ({ value: r, label: pc.releaseReason(l, r) })) }]} />
        </td></tr>
      )}
    </>
  );
}

function Proposals({ ctx }: { ctx: Ctx }) {
  const { l, reads, generation } = ctx;
  const list = usePaged(reads.proposals, "proposals" + generation);
  const [open, setOpen] = useState("");
  return (
    <section className="pv-section" aria-labelledby="pv-proposals">
      <h3 id="pv-proposals">{pc.proposals(l)}</h3>
      <p className="pv-note">{pc.proposalsLead(l)}</p>
      <ReadState l={l} title={pc.proposals(l)} read={list.read} onRetry={list.reload}>
        {(data) => data.page.total === 0 ? <p className="pv-empty">{pc.noProposals(l)}</p> : (
          <>
            <PagedSummary l={l} list={data} summary={list.summary} />
            <div className="live-table pv-table-wrap">
              <table className="pv-table">
                <caption className="visually-hidden">{pc.proposals(l)}</caption>
                <thead><tr>
                  <th scope="col">{pc.colKind(l)}</th><th scope="col">{pc.colSubject(l)}</th><th scope="col">{pc.colProposer(l)}</th>
                  <th scope="col">{pc.colState(l)}</th><th scope="col">{pc.colAction(l)}</th>
                </tr></thead>
                <tbody>
                  {data.rows.map((p) => <ProposalLine key={p.proposal_id} ctx={ctx} p={p} open={open} setOpen={setOpen} />)}
                </tbody>
              </table>
            </div>
            <PagedNav l={l} title={pc.proposals(l)} list={data} go={list.go} />
          </>
        )}
      </ReadState>
    </section>
  );
}

function ProposalLine({ ctx, p, open, setOpen }: { ctx: Ctx; p: ProposalRow; open: string; setOpen: (v: string) => void }) {
  const { l, api, me, onSignOut } = ctx;
  const may = canDecide(p, me);
  const key = (what: string) => what + ":" + p.proposal_id;
  const close = () => setOpen("");
  const facts: Fact[] = [
    [pc.colProposal(l), <Mono v={p.proposal_id} />], [pc.colKind(l), pc.proposalKind(l, p.kind)], [pc.colSubject(l), <Mono v={p.subject} />],
    [pc.colProposer(l), <Mono v={p.proposer} />], [pc.field.proposerRationale(l), <span className="pv-free">{p.rationale}</span>],
  ];
  if (p.kind === "shorten" && p.shorten_until) facts.push([pc.factRetained(l), <Stamp l={l} at={p.shorten_until} />]);
  return (
    <>
      <tr>
        <td className="pv-first">{pc.proposalKind(l, p.kind)}<span className="pv-sub"><Mono v={p.proposal_id} /></span>{p.reason && <span className="pv-sub">{p.kind === "release" ? pc.releaseReason(l, p.reason) : p.kind === "purge" ? pc.purgeReason(l, p.reason) : pc.deleteReason(l, p.reason)}</span>}</td>
        <td data-label={pc.colSubject(l)}><Mono v={p.subject} />{p.closing_artifact && <span className="pv-sub"><Mono v={p.closing_artifact} /></span>}</td>
        <td data-label={pc.colProposer(l)}><Mono v={p.proposer} />{p.proposer === me && <span className="pv-sub">({pc.you(l)})</span>}<span className="pv-sub"><Stamp l={l} at={p.proposed_at} /></span></td>
        <td data-label={pc.colState(l)}><span className="live-strong">{pc.proposalState(l, p.state)}</span>{p.approver && <span className="pv-sub"><Mono v={p.approver} /></span>}</td>
        <td data-label={pc.colAction(l)}>
          <div className="pv-row-actions">
            {may.approve && <Button type="button" aria-expanded={open === key("approve")} onClick={() => setOpen(open === key("approve") ? "" : key("approve"))}>{pc.approve(l)}</Button>}
            {may.withdraw && <Button type="button" aria-expanded={open === key("withdraw")} onClick={() => setOpen(open === key("withdraw") ? "" : key("withdraw"))}>{pc.withdraw(l)}</Button>}
            {!may.approve && !may.withdraw && "—"}
          </div>
          {may.withdraw && <span className="pv-sub">{pc.ownProposal(l)}</span>}
        </td>
      </tr>
      {(open === key("approve") || open === key("withdraw")) && (
        <tr className="pv-follow"><td colSpan={5}>
          {open === key("approve")
            ? <CommandPanel l={l} api={api} command="preservation.approve" target={target.proposal(p.proposal_id)} action={pc.approve(l)} approving rationaleLabel={pc.field.approvalRationale(l)} facts={facts}
              note={p.kind === "purge" || p.kind === "delete" || p.kind === "shorten" ? <p>{pc.irreversible(l)}</p> : undefined} onClose={close} onSignedOut={onSignOut} onDone={finish(ctx, pc.approve(l), close)} />
            : <CommandPanel l={l} api={api} command="preservation.withdraw" target={target.proposal(p.proposal_id)} action={pc.withdraw(l)} facts={facts} onClose={close} onSignedOut={onSignOut} onDone={finish(ctx, pc.withdraw(l), close)} />}
        </td></tr>
      )}
    </>
  );
}

function Blocked({ ctx }: { ctx: Ctx }) {
  const { l, reads, generation } = ctx;
  const list = usePaged(reads.bundles, "blocked" + generation);
  return (
    <section className="pv-section" aria-labelledby="pv-blocked">
      <h3 id="pv-blocked">{pc.blocked(l)}</h3>
      <p className="pv-note">{pc.blockedLead(l)}</p>
      <ReadState l={l} title={pc.blocked(l)} read={list.read} onRetry={list.reload}>
        {(data) => {
          const rows = data.rows.filter((b) => b.state === "confirmed" && b.protected);
          return (
            <>
              <PagedSummary l={l} list={data} summary={list.summary} />
              {rows.length === 0 ? <p className="pv-empty">{pc.noBlocked(l)}</p> : (
                <div className="live-table pv-table-wrap">
                  <table className="pv-table">
                    <caption className="visually-hidden">{pc.blocked(l)}</caption>
                    <thead><tr><th scope="col">{pc.colBundle(l)}</th><th scope="col">{pc.colCustomer(l)}</th><th scope="col">{pc.colRetained(l)}</th><th scope="col">{pc.colBlocked(l)}</th></tr></thead>
                    <tbody>{rows.map((b) => <BlockedLine key={b.bundle_id} ctx={ctx} b={b} />)}</tbody>
                  </table>
                </div>
              )}
              <PagedNav l={l} title={pc.blocked(l)} list={data} go={list.go} />
            </>
          );
        }}
      </ReadState>
    </section>
  );
}

function BlockedLine({ ctx, b }: { ctx: Ctx; b: BundleRow }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.bundle(b.bundle_id), b.bundle_id + "\u0000" + generation);
  const reasons = blockReasons(b, got.read.state === "ready" ? got.read.data : null);
  return (
    <tr>
      <td className="pv-first"><a href={`#/evidence?lang=${l}&view=evidence&bundle=${encodeURIComponent(b.bundle_id)}`} aria-label={pc.openInS05(l, [b.customer,b.period,b.bundle_id.slice(-8)].join(" · "))}>{l==="ko"?"증빙 보기":l==="ar"?"عرض الأدلة":"View evidence"} · <bdi dir="ltr">{b.bundle_id.slice(-8)}</bdi></a></td>
      <td data-label={pc.colCustomer(l)}><Mono v={b.customer} /><span className="pv-sub"><Mono v={b.period} /></span></td>
      <td data-label={pc.colRetained(l)}><Stamp l={l} at={b.retained_until} /></td>
      <td data-label={pc.colBlocked(l)}>
        {reasons === null ? (got.read.state === "error" ? pc.unknown(l) : pc.loading(l)) : (
          <ul className="pv-refs">{reasons.map((r) => <li key={r}>{pc.block(l, r)}{r === "evidence_hold" ? `: ${b.holds}` : ""}</li>)}</ul>
        )}
      </td>
    </tr>
  );
}

function ExposedList({ ctx }: { ctx: Ctx }) {
  const { l, reads, generation } = ctx;
  const got = useRead(reads.exposed, "exposed" + generation);
  return (
    <section className="pv-section" aria-labelledby="pv-exposed">
      <h3 id="pv-exposed">{pc.exposed(l)}</h3>
      <p className="pv-note">{pc.exposedLead(l)}</p>
      <ReadState l={l} title={pc.exposed(l)} read={got.read} onRetry={got.reload}>
        {(data) => data.total === 0 ? <p className="pv-empty">{pc.noExposed(l)}</p> : (
          <>
            <p className="list-summary">{pc.exposedCount(l, data.total, data.complete)}</p>
            <ul className="pv-refs pv-exposed-list">
              {data.bundles.map((id) => <li key={id}><a href={`#/evidence?lang=${l}&view=evidence&bundle=${encodeURIComponent(id)}`} aria-label={pc.openInS05(l, id)}><Mono v={id} /></a></li>)}
            </ul>
          </>
        )}
      </ReadState>
    </section>
  );
}

function Deletion({ ctx }: { ctx: Ctx }) {
  const { l, api, onSignOut } = ctx;
  const [open, setOpen] = useState(false);
  const [artifact, setArtifact] = useState("");
  const close = () => { setOpen(false); setArtifact(""); };
  return (
    <section className="pv-section" aria-labelledby="pv-deletion">
      <div className="pv-head">
        <h3 id="pv-deletion">{pc.deletion(l)}</h3>
        <Button type="button" aria-expanded={open} onClick={() => (open ? close() : setOpen(true))}>{pc.deleteArtifact(l)}</Button>
      </div>
      <p className="pv-note">{pc.deletionLead(l)}</p>
      {open && (
        <div className="pv-panel">
          <div className="service-field">
            <label htmlFor="pv-delete-artifact">{pc.field.artifact(l)}</label>
            <input id="pv-delete-artifact" type="text" dir="ltr" value={artifact} autoComplete="off" spellCheck={false} aria-describedby="pv-delete-artifact-hint" onChange={(e) => setArtifact(e.target.value.trim())} />
            <p className="service-hint" id="pv-delete-artifact-hint">{pc.field.idHint(l)}</p>
          </div>
          {/^[A-Za-z0-9._:-]{1,119}$/.test(artifact) && (
            <CommandPanel key={artifact} l={l} api={api} command="preservation.delete_artifact" target={target.artifact(artifact)} action={pc.deleteArtifact(l)} note={<p>{pc.irreversible(l)}</p>}
              facts={[[pc.colArtifact(l), <Mono v={artifact} />]]} onClose={close} onSignedOut={onSignOut} onDone={finish(ctx, pc.deleteArtifact(l), close)}
              fields={[{ name: "reason", label: pc.field.deleteReason(l), kind: "select", options: deleteReasons.map((r) => ({ value: r, label: pc.deleteReason(l, r) })) }]} />
          )}
        </div>
      )}
    </section>
  );
}
