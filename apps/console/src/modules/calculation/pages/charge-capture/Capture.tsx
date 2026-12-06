import { useMemo, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { attempt, type AdminClient, type Outcome } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono } from "../../../../shared/preservation/parts";
import { Reason } from "../../../sources/pages/reconciliation-service/parts";
import { useDetail } from "../../../pricing/pages/fx-records/parts";
import { pricingReads, type Summary } from "../../../pricing/pages/billing-setup/api";
import { c } from "./copy";
import { ReadFailure } from "./Candidates";
import { reasonText } from "./reasons";
import { captureRefusal, captureValues, newId, readProblem, reviewFacts, type ReviewFacts } from "./model";

export function describeCapture(l: Locale) {
  return (err: unknown): ReactNode => {
    const { reasons, code } = captureRefusal(err);
    if (reasons.length === 0) return c.captureCode(l, code);
    return (
      <>
        <p>{c.reasonsLead(l)}</p>
        <ul className="rs-reasons">{reasons.map((r) => <Reason key={r} text={reasonText(l, r) || c.unknownReason(l)} code={r} />)}</ul>
      </>
    );
  };
}

const approvedOf = (rows: Summary[]) => rows.filter((r) => r.state === "approved");

export function Capture({ l, api, revision, onSignedOut, onCaptured }: { l: Locale; api: AdminClient; revision: () => Promise<string>; onSignedOut: () => void; onCaptured: (out: Outcome) => void }) {
  const reads = useMemo(() => pricingReads(api), [api]);
  const [records, retryRecords] = useDetail("capture-records", async () => {
    const [p, b] = await Promise.all([reads.list("policy")(""), reads.list("binding")("")]);
    return { policies: approvedOf(p.rows), bindings: approvedOf(b.rows) };
  });
  const [policy, setPolicy] = useState("");
  const [binding, setBinding] = useState("");
  const [review, setReview] = useState("");
  const [facts, setFacts] = useState<ReviewFacts | null>(null);
  const [reviewError, setReviewError] = useState("");
  const [busy, setBusy] = useState(false);
  const [target, setTarget] = useState(() => newId("candidate", new Date()));
  if (records.status === "loading" || records.status === "idle") return <p className="live-meta" role="status">{c.loading(l)}</p>;
  if (records.status === "error") return <ReadFailure l={l} id="cc-records-denied" error={records.error} onRetry={retryRecords} target={c.capture(l)} />;
  const { policies, bindings } = records.value;
  if (policies.length === 0 || bindings.length === 0) return <p className="live-empty">{c.noRecords(l)} <a href={`#/rates?view=setup&lang=${l}`}>{c.openSetup(l)}</a></p>;
  const chosen = policies.find((p) => p.id === policy) ?? null;
  const readReview = async () => {
    const id = review.trim();
    if (!id || busy) return;
    setBusy(true);
    setReviewError("");
    setFacts(null);
    try {
      const out = await api.command("input.inspect", id, "", "", {}, { request: attempt().request, key: "" });
      const got = reviewFacts(out.fields, id);
      if (got) setFacts(got); else setReviewError(c.read(l, "failed"));
    } catch (err) {
      const p = readProblem(err);
      setReviewError(p === "denied" || p === "missing" ? c.reviewMissing(l) : c.read(l, "failed"));
    } finally {
      setBusy(false);
    }
  };
  const select = (id: string, label: string, value: string, set: (v: string) => void, rows: Summary[]) => (
    <div className="service-field">
      <label htmlFor={id}>{label}</label>
      <select id={id} className="live-select" value={value} onChange={(e) => set(e.target.value)}>
        <option value="">{c.none(l)}</option>
        {rows.map((r) => <option key={r.id} value={r.id}>{`⁨${r.id}⁩ v${r.version || 1} · ${r.from}`}</option>)}
      </select>
    </div>
  );
  return (
    <div className="cc-capture">
      {select("cc-policy", c.policy(l), policy, setPolicy, policies)}
      {select("cc-binding", c.binding(l), binding, setBinding, bindings)}
      <div className="service-field">
        <label htmlFor="cc-review">{c.review(l)}</label>
        {reviewError && <p className="service-field-error" id="cc-review-error">{reviewError}</p>}
        <div className="bs-inline">
          <input id="cc-review" dir="ltr" value={review} autoComplete="off" spellCheck={false} aria-describedby={`cc-review-hint${reviewError ? " cc-review-error" : ""}`} onChange={(e) => { setReview(e.target.value); setFacts(null); }} />
          <button type="button" className="live-secondary" aria-disabled={busy || !review.trim() || undefined} onClick={() => void readReview()}>{c.readReview(l)}</button>
        </div>
        <p className="service-hint" id="cc-review-hint">{c.reviewHint(l)} <a href={`#/reconciliation?lang=${l}`}>{c.openReconciliation(l)}</a></p>
      </div>
      {facts && !facts.usable && <p className="live-note-rule" role="status">{c.reviewUnusable(l)}</p>}
      {chosen && binding && facts && (
        <CommandPanel key={`${chosen.id}|${binding}|${review}|${target}`} l={l} api={api} command="pricing_policy.capture" target={target} expected={revision} proposal={false} action={c.captureAction(l)} refusalTitle={c.refused(l)}
          fixed={captureValues(chosen, binding, review.trim(), facts)}
          facts={[[c.candidateId(l), <Mono v={target} />], [c.policy(l), <Mono v={`${chosen.id} · ${chosen.digest}`} />], [c.binding(l), <Mono v={binding} />],
            [c.review(l), <Mono v={review.trim()} />], [c.reviewState(l), <><Mono v={facts.state} /> · {facts.usable ? c.yes(l) : c.no(l)}</>], [c.inputDigest(l), <Mono v={`${facts.digest} · ${facts.scopeRevision}`} />]]}
          describe={describeCapture(l)} final={() => true} onSignedOut={onSignedOut}
          onClose={() => setTarget(newId("candidate", new Date()))} onDone={(out) => { setTarget(newId("candidate", new Date())); onCaptured(out); }} />
      )}
    </div>
  );
}
