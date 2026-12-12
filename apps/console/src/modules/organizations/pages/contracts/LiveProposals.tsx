import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, attempt, type CommandId, type OrgParty, type OrgProfile } from "../../../../service/admin";
import type { ContractProposal } from "../../../../service/contracts";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import { k } from "./live-copy";
import { actorText, decisionBody, keepsAttempt, pendingFor, pendingNow, react, reasonTooLong, settle, utf8Bytes } from "./live-model";
import { staleGuard, type Shared } from "./LiveActions";
import { day, ltr, nameOf } from "./live-format";
import { kp } from "./proposal-copy";
import {
  decisionCommand, decisionsFor, eligibilityDiff, outOfDate, pendingProposals, proposalSequence, shortDigest, unreadableProposals, waitingOnViewer, type Decision, type ProposalKind,
} from "./proposal-model";
import { Button } from "../../../../shared/controls/Button";
import { ks } from "./start-copy";
import { partiesCheck, profileOf } from "./start-model";

export function Proposals(shared: Shared & { parties: OrgParty[]; profiles?: OrgProfile[]; target?: string }) {
  const { l, detail } = shared;
  const list = pendingProposals(detail);
  const unreadable = unreadableProposals(detail);
  const mine = waitingOnViewer(detail).length;
  if (list.length === 0 && unreadable === 0) return null;
  return (
    <section className="o03-proposals" aria-labelledby="o03-h-proposals">
      <h3 id="o03-h-proposals">{kp.title(l)}</h3>
      {mine > 0 && <p><StatusWord l={l} kind="action" />{kp.forYou(l, mine)}</p>}
      <p className="live-note">{kp.lead(l)}</p>
      {unreadable > 0 && <p className="live-note-rule"><StatusWord l={l} kind="blocked" />{kp.unreadable(l, unreadable)}</p>}
      {list.map((p) => <ProposalItem key={p.kind + p.digest} p={p} {...shared} />)}
    </section>
  );
}

function role(l: Locale, p: ContractProposal): string {
  if (p.viewer_may_withdraw) return kp.mine(l);
  if (p.viewer_may_approve) return kp.yours(l);
  return kp.others(l);
}

function Party({ id, parties }: { id: string; parties: OrgParty[] }) {
  const name = nameOf(id, parties);
  return <><bdi>{name}</bdi>{name !== id && <> {ltr(id)}</>}</>;
}

function Facts({ l, p, parties }: { l: Locale; p: ContractProposal; parties: OrgParty[] }) {
  const facts: [string, ReactNode][] = [];
  const pinned = proposalSequence(p);
  if (p.kind === "settle" && p.settle) facts.push([k.finalSettlement(l), kp.asOf(l, day(l, p.settle.as_of))]);
  if (p.kind === "change" && p.change) {
    facts.push([kp.from(l), kp.fromDay(l, day(l, p.change.from))]);
    facts.push([kp.revision(l), p.change.revision ? String(p.change.revision) : kp.keepRevision(l)]);
    facts.push([kp.termEnd(l), p.change.term_end ? day(l, p.change.term_end) : kp.keepRevision(l)]);
  }
  if (p.kind === "policy" && p.policy) {
    const v = p.policy.policy;
    facts.push([kp.from(l), kp.fromDay(l, day(l, v.from))]);
    facts.push([kp.colCycle(l), kp.policy(l, v.billing_cycle)]);
    facts.push([kp.colSuspended(l), kp.policy(l, v.suspended)]);
    facts.push([kp.colRemainder(l), kp.policy(l, v.remainder)]);
    facts.push([kp.colGrace(l), kp.graceDays(l, v.grace_days)]);
  }
  if (p.kind === "terms" || p.kind === "start") {
    const t = p.terms;
    facts.push([kp.revision(l), (t.revision === null ? k.unknown(l) : String(t.revision)) + (t.previous_revision ? " · " + kp.previous(l, String(t.previous_revision)) : "")]);
    if (t.customer) facts.push([k.customer(l), <Party id={t.customer} parties={parties} />]);
    facts.push([k.seller(l), t.seller ? <Party id={t.seller} parties={parties} /> : k.noSeller(l)]);
    facts.push([k.transactionPath(l), k.path(l, t.path)]);
  }
  if (p.kind === "start" && p.start) {
    facts.push([kp.from(l), kp.fromDay(l, day(l, p.start.from))]);
    facts.push([kp.termEnd(l), p.start.term_end ? day(l, p.start.term_end) : kp.openEnded(l)]);
  }
  return (
    <>
      <dl className="live-facts live-facts-grid o03-facts">
        {facts.map(([label, value], i) => <div key={i}><dt>{label}</dt><dd>{value}</dd></div>)}
      </dl>
      {pinned !== null && <p className="live-sub">{kp.sequence(l, String(pinned))}</p>}
    </>
  );
}

function StartParties({ l, p, parties, profiles }: { l: Locale; p: ContractProposal; parties: OrgParty[]; profiles: OrgProfile[] }) {
  const profile = profileOf(profiles, p.start?.profile ?? "");
  const check = partiesCheck(profile, p.terms.customer, p.terms.seller);
  const named = (id: string) => nameOf(id, parties);
  return (
    <div className="o03-start-check">
      <p className="live-meta">{ks.profileFact(l)}: <bdi>{profile?.name || p.start?.profile}</bdi>{profile && <> · {ks.buyerIssuer(l, named(profile.buyer), named(profile.issuer))}</>}</p>
      <p className={check === "match" ? "live-note" : "live-note-rule"}>
        {check !== "match" && <StatusWord l={l} kind="blocked" />}
        {check === "match" ? ks.match(l, named(p.terms.customer), named(p.terms.seller)) : ks.mismatch(l, check, named(profile?.buyer ?? ""), named(profile?.issuer ?? ""))}
      </p>
    </div>
  );
}

function Eligibility({ l, p }: { l: Locale; p: ContractProposal }) {
  if (p.kind !== "terms" && p.kind !== "change" && p.kind !== "start") return null;
  const diff = eligibilityDiff(p);
  const rows = [...diff.gained, ...diff.lost];
  const caption = p.kind === "start" ? kp.startEligibility(l) : kp.eligibility(l, p.kind === "change" ? day(l, p.change?.from ?? "") : "");
  const unchanged = kp.unchanged(l, diff.unchanged);
  return (
    <div className="o03-eligibility">
      <p className="live-meta">{caption}</p>
      {rows.length === 0 ? <p>{kp.noEligibilityChange(l)}</p> : (
        <div className="live-table">
          <table className="o03-fixed">
            <caption className="visually-hidden">{caption}</caption>
            <colgroup><col className="o03-c40" /><col className="o03-c30" /><col className="o03-c30" /></colgroup>
            <thead><tr><th scope="col">{k.components(l)}</th><th scope="col">{k.colKind(l)}</th><th scope="col">{kp.colEligibility(l)}</th></tr></thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id + r.change}>
                  <td>{ltr(r.id)}</td>
                  <td data-label={k.colKind(l)}>{k.component(l, r.kind)}</td>
                  <td data-label={kp.colEligibility(l)}><strong>{r.change === "gained" ? kp.gained(l) : kp.lost(l)}</strong></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {unchanged && <p className="live-sub">{unchanged}</p>}
    </div>
  );
}

function ProposalItem({ p, profiles, ...shared }: Shared & { p: ContractProposal; parties: OrgParty[]; profiles?: OrgProfile[]; target?: string }) {
  const { l } = shared;
  const [open, setOpen] = useState<Decision | null>(null);
  const toggles = useRef<Partial<Record<Decision, HTMLButtonElement | null>>>({});
  const choices = decisionsFor(p);
  const behind = outOfDate(p, shared.detail);
  const close = (done: boolean) => {
    const was = open;
    setOpen(null);
    if (!done && was) requestAnimationFrame(() => toggles.current[was]?.focus());
  };
  const id = "o03-proposal-" + p.kind;
  return (
    <article className="o03-proposal" aria-labelledby={id}>
      <h4 id={id}>{kp.kind(l, p.kind, p.change?.event_kind ?? "")}</h4>
      {behind && <p className="live-note-rule"><StatusWord l={l} kind="blocked" />{kp.outOfDate(l, p.viewer_may_withdraw)}</p>}
      <p>{kp.by(l, actorText(p.proposer_login, p.proposer) || k.notRecorded(l))} {role(l, p)}</p>
      <Facts l={l} p={p} parties={shared.parties} />
      {p.kind === "start" && p.start && profiles && <StartParties l={l} p={p} parties={shared.parties} profiles={profiles} />}
      <Eligibility l={l} p={p} />
      <div className="o03-fingerprint">
        <p>{kp.fingerprint(l)}: {ltr(shortDigest(p.digest))} — {kp.fingerprintHint(l)}</p>
        {p.digest.length > 12 && <details><summary>{kp.showFingerprint(l)}</summary><p>{ltr(p.digest)}</p></details>}
      </div>
      {choices.length > 0 && (
        <div className="live-buttons">
          {choices.map((choice) => {
            const command = decisionCommand(p.kind as ProposalKind, choice);
            return (
              <Button key={choice} ref={(el) => { toggles.current[choice] = el; }} type="button" variant={choice === "approve" ? "primary" : "secondary"} aria-expanded={open === choice} {...staleGuard(shared.stale)}
                onClick={() => setOpen(open === choice ? null : choice)}>
                {kp.command(l, command)}
              </Button>
            );
          })}
        </div>
      )}
      {open && <DecisionForm key={open} p={p} decision={open} {...shared} onClose={close} />}
    </article>
  );
}

function DecisionForm({ p, decision, onClose, target, ...shared }: Shared & { p: ContractProposal; decision: Decision; target?: string; onClose: (done: boolean) => void }) {
  const { l, detail, api, onDone, onReload, onDenied, onSignedOut } = shared;
  const contract = detail.contract.id;
  const command = decisionCommand(p.kind as ProposalKind, decision);
  const field = "o03-f-" + p.kind + "-" + decision;
  const [rationale, setRationale] = useState("");
  const [problem, setProblem] = useState("");
  const [message, setMessage] = useState<{ text: string; alert: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const messageRef = useRef<HTMLDivElement>(null);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);
  const body = decisionBody(contract, p);

  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || shared.stale) return;
    if (!rationale.trim()) { setProblem(k.form.rationaleMissing(l)); return; }
    if (reasonTooLong(rationale)) { setProblem(k.form.rationaleLong(l)); return; }
    setProblem("");
    setBusy(true);
    setMessage(null);
    const tried = pendingFor(command, contract, { ...body, rationale }, detail.revision, attempt);
    try {
      const out = await api.command(command as CommandId, target ?? contract, tried.expected, rationale, body, { request: tried.request, key: tried.key });
      settle(command, contract, "ok");
      const closed = out.fields.proposal === "closed" || out.fields.state === "closed";
      onDone(closed ? kp.closed(l) : decision === "approve" ? kp.approved(l, p.kind) : kp.withdrawn(l));
      onClose(true);
      await onReload();
    } catch (err) {
      const failure = err instanceof AdminError ? err.failure : "failed";
      const reaction = react(failure, err instanceof AdminError ? err.fields : []);
      settle(command, contract, reaction);
      if (failure === "self") setMessage({ text: kp.self(l), alert: false });
      else if (failure === "approval_stale" || failure === "stale" || reaction === "conflict") { setMessage({ text: kp.stale(l, decision, p.viewer_may_withdraw), alert: false }); await onReload(); }
      else if (reaction === "denied") onDenied();
      else if (reaction === "signin") onSignedOut();
      else if (reaction === "hint") { setMessage({ text: k.form.stillBlocked(l), alert: false }); await onReload(); }
      else if (reaction === "wait") setMessage({ text: sc.limited(l, retryPhrase(l, err instanceof AdminError ? err.retryAfter || 60 : 60)), alert: true });
      else if (keepsAttempt(reaction)) setMessage({ text: k.form.pending(l, kp.command(l, command)), alert: true });
      else if (reaction === "reason" || reaction === "field") setProblem(k.form.checkValue(l));
      else setMessage({ text: sc.failed(l), alert: true });
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="o03-form live-step" noValidate onSubmit={(e) => void send(e)} aria-busy={busy || undefined}>
      {pendingNow(command, contract) && !message && <p className="live-note-rule" role="status">{k.form.pending(l, kp.command(l, command))}</p>}
      {message && (
        <div ref={messageRef} tabIndex={-1} className={message.alert ? "live-error" : "live-note-rule"} role={message.alert ? "alert" : "status"}><p>{message.text}</p></div>
      )}
      <p className="live-impact">{decision === "approve" ? kp.approveImpact(l, p.kind) : kp.withdrawImpact(l)}</p>
      <div className="service-field live-reason">
        <label htmlFor={field}>{k.form.rationale(l)}</label>
        <p className="service-hint" id={field + "-hint"}>{k.form.rationaleHint(l, utf8Bytes(rationale))}</p>
        {problem && <p className="service-field-error" id={field + "-error"}><span className="visually-hidden">{sc.errorPrefix(l)} </span>{problem}</p>}
        <textarea id={field} rows={3} value={rationale} aria-invalid={!!problem || undefined}
          aria-describedby={[field + "-hint", problem ? field + "-error" : ""].filter(Boolean).join(" ")} onChange={(e) => { setRationale(e.target.value); setProblem(""); }} />
      </div>
      <div className="live-buttons">
        <Button type="submit" variant="primary" blocked={busy} {...staleGuard(shared.stale)}>
          {busy ? k.form.sending(l) : k.confirmVerb(l, kp.command(l, command))}
        </Button>
        <Button type="button" blocked={busy} onClick={() => onClose(false)}>{k.form.cancel(l)}</Button>
      </div>
    </form>
  );
}
