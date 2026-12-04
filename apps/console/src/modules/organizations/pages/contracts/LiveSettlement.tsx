import { useEffect, useRef, useState, type FormEvent } from "react";
import { AdminError, attempt } from "../../../../service/admin";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { k } from "./live-copy";
import {
  actorText, decisionBody, keepsAttempt, pendingFor, pendingNow, pendingSettlement, react, reasonTooLong, settle, settlementChoices, utf8Bytes, type SettlementDecision,
} from "./live-model";
import { staleNote, type Shared } from "./LiveActions";
import { day } from "./live-format";

export function SettlementProposal(shared: Shared) {
  const { l, detail } = shared;
  const proposal = pendingSettlement(detail);
  const [open, setOpen] = useState<SettlementDecision | null>(null);
  if (!proposal || !proposal.settle) return null;
  const choices = settlementChoices(proposal);
  return (
    <section className="live-group o03-proposal" aria-labelledby="o03-h-settle-proposal">
      <h3 id="o03-h-settle-proposal">{k.proposal.title(l)}</h3>
      <p>{k.proposal.by(l, actorText(proposal.proposer_login, proposal.proposer), day(l, proposal.settle.as_of))}</p>
      <p className="live-note">{k.proposal.waiting(l)}</p>
      {choices.length > 0 && (
        <div className="live-buttons">
          {choices.map((choice) => (
            <button key={choice} type="button" className="live-secondary" aria-expanded={open === choice} disabled={shared.stale}
              aria-describedby={shared.stale ? staleNote : undefined} onClick={() => setOpen(open === choice ? null : choice)}>
              {k.command(l, choice)}
            </button>
          ))}
        </div>
      )}
      {open && <DecisionForm key={open} command={open} {...shared} onClose={() => setOpen(null)} />}
    </section>
  );
}

function DecisionForm({ command, onClose, ...shared }: Shared & { command: SettlementDecision; onClose: () => void }) {
  const { l, detail, api, onDone, onReload, onDenied, onSignedOut } = shared;
  const contract = detail.contract.id;
  const proposal = pendingSettlement(detail);
  const [rationale, setRationale] = useState("");
  const [problem, setProblem] = useState("");
  const [message, setMessage] = useState<{ text: string; alert: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const messageRef = useRef<HTMLDivElement>(null);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);
  if (!proposal) return null;
  const body = decisionBody(contract, proposal);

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
      const out = await api.command(command, contract, tried.expected, rationale, body, { request: tried.request, key: tried.key });
      settle(command, contract, "ok");
      onDone(out.fields.proposal === "closed" ? k.proposal.closed(l) : k.done(l, k.command(l, command), "", k.settlement(l, out.state)));
      onClose();
      await onReload();
    } catch (err) {
      const failure = err instanceof AdminError ? err.failure : "failed";
      const reaction = react(failure, err instanceof AdminError ? err.fields : []);
      settle(command, contract, reaction);
      if (reaction === "denied") onDenied();
      else if (reaction === "signin") onSignedOut();
      else if (failure === "stale" || reaction === "conflict") { setMessage({ text: k.proposal.stale(l), alert: false }); await onReload(); }
      else if (reaction === "hint") { setMessage({ text: k.form.stillBlocked(l), alert: false }); await onReload(); }
      else if (reaction === "wait") setMessage({ text: sc.limited(l, retryPhrase(l, err instanceof AdminError ? err.retryAfter || 60 : 60)), alert: true });
      else if (keepsAttempt(reaction)) setMessage({ text: k.form.pending(l, k.command(l, command)), alert: true });
      else if (reaction === "reason" || reaction === "field") setProblem(k.form.checkValue(l));
      else setMessage({ text: sc.failed(l), alert: true });
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="o03-form live-step" noValidate onSubmit={(e) => void send(e)} aria-busy={busy || undefined}>
      {pendingNow(command, contract) && !message && <p className="live-note-rule" role="status">{k.form.pending(l, k.command(l, command))}</p>}
      {message && (
        <div ref={messageRef} tabIndex={-1} className={message.alert ? "live-error" : "live-note-rule"} role={message.alert ? "alert" : "status"}><p>{message.text}</p></div>
      )}
      <p className="live-impact">{command === "contract.settle_approve" ? k.proposal.approveImpact(l) : k.proposal.withdrawImpact(l)}</p>
      <div className="service-field live-reason">
        <label htmlFor="o03-f-decision-rationale">{k.form.rationale(l)}</label>
        <p className="service-hint" id="o03-f-decision-hint">{k.form.rationaleHint(l, utf8Bytes(rationale))}</p>
        {problem && <p className="service-field-error" id="o03-f-decision-error"><span className="visually-hidden">{sc.errorPrefix(l)} </span>{problem}</p>}
        <textarea id="o03-f-decision-rationale" rows={3} value={rationale} aria-invalid={!!problem || undefined}
          aria-describedby={["o03-f-decision-hint", problem ? "o03-f-decision-error" : ""].filter(Boolean).join(" ")} onChange={(e) => { setRationale(e.target.value); setProblem(""); }} />
      </div>
      <div className="live-buttons">
        <button type="submit" className="live-primary" disabled={busy || shared.stale} aria-describedby={shared.stale ? staleNote : undefined}>
          {busy ? k.form.sending(l) : k.confirmVerb(l, k.command(l, command))}
        </button>
        <button type="button" className="service-button-link" disabled={busy} onClick={onClose}>{k.form.cancel(l)}</button>
      </div>
    </form>
  );
}
