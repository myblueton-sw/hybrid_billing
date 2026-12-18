import { useMemo, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { attempt, type AdminClient, type Outcome } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono } from "../../../../shared/preservation/parts";
import { Reason } from "../../../sources/pages/reconciliation-service/parts";
import { useDetail, type Loaded } from "../../../pricing/pages/fx-records/parts";
import { pricingReads, type Summary } from "../../../pricing/pages/billing-setup/api";
import { c } from "./copy";
import { ReadFailure } from "./Candidates";
import { reasonText } from "./reasons";
import { matchingLinks, captureRefusal, captureValues, newId, pickerState, readProblem, reviewFacts, reviewOption, type ReviewFacts } from "./model";
import { chargeReads, reviewListBound, type ReviewList } from "./api";
import { Button } from "../../../../shared/controls/Button";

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

export function Capture({ initial, l, api, revision, onSignedOut, onCaptured }: { initial: string; l: Locale; api: AdminClient; revision: () => Promise<string>; onSignedOut: () => void; onCaptured: (out: Outcome) => void }) {
  const reads = useMemo(() => pricingReads(api), [api]);
  const [records, retryRecords] = useDetail("capture-records", async () => {
    const [p, b] = await Promise.all([reads.list("policy")(""), reads.list("binding")("")]);
    const policies = approvedOf(p.rows);
    if (initial && !policies.some(x => x.id === initial)) {
      const extra = await reads.detail("policy", initial)();
      if (extra.id === initial && extra.state === "approved") policies.unshift(extra);
    }
    return { policies, bindings: approvedOf(b.rows), more: !!b.next };
  });
  const [reviews, retryReviews] = useDetail("capture-reviews", chargeReads(api).reviews("eligible"));
  const [typed, setTyped] = useState("");
  const [older, setOlder] = useState(false);
  const [policy, setPolicy] = useState(initial);
  const [binding, setBinding] = useState("");
  const [rate, retryRate] = useDetail(policy || null, reads.detail("policy", policy));
  const [source, retrySource] = useDetail(binding || null, reads.detail("binding", binding));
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
  const current = rate.status === "ready" && rate.value.id === chosen?.id && rate.value.digest === chosen.digest ? rate.value : null;
  const selected = source.status === "ready" && source.value.id === binding ? source.value : null;
  const links = current && selected ? matchingLinks(current, selected) : [];
  const options = reviews.status === "ready" && selected && current ? {
    ...reviews, value: {...reviews.value, rows: reviews.value.rows.filter(row => links.some(link => link.run === row.run && link.account === row.account && link.from.slice(0,7) === row.period))}
  } : reviews;
  const resetReview = () => { setReview(""); setFacts(null); setTyped(""); setReviewError(""); };
  const typedError = !!reviewError && !!typed.trim() && review === typed.trim();
  const readReview = async (given: string) => {
    const id = given.trim();
    if (busy) return;
    setReview(id);
    setFacts(null);
    if (!id) return;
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
      <select id={id} className="live-select" value={value} disabled={busy} onChange={(e) => { resetReview(); set(e.target.value); }}>
        <option value="">{c.none(l)}</option>
        {rows.map((r) => <option key={r.id} value={r.id}>{`⁨${r.id}⁩ v${r.version || 1} · ${r.from}`}</option>)}
      </select>
    </div>
  );
  return (
    <div className="cc-capture">
      {select("cc-policy", c.policy(l), policy, setPolicy, policies)}
      {policy && !chosen && <p role="alert">{c.noRecords(l)}</p>}
      {rate.status === "error" && <ReadFailure l={l} id="cc-policy-error" error={rate.error} onRetry={retryRate} target={c.policy(l)} />}
      {current?.scope && <p><strong><bdi>{current.scope.customer}</bdi></strong> · <bdi>{current.scope.contract}</bdi> · <bdi>{current.scope.billingProfile}</bdi> · <bdi>{current.target?.currency}</bdi></p>}
      {select("cc-binding", c.binding(l), binding, setBinding, bindings)}
      {source.status === "error" && <ReadFailure l={l} id="cc-source-error" error={source.error} onRetry={retrySource} target={c.binding(l)} />}
      {records.value.more && <p>{l === "ko" ? "첫 페이지의 연결 규칙만 표시합니다." : l === "ar" ? "تظهر روابط الصفحة الأولى فقط." : "Only bindings from the first page are shown."}</p>}
      {current && selected && !links.length && <p role="alert">{l === "ko" ? "계약과 적용 기간이 일치하는 승인된 원천 실행이 없습니다." : l === "ar" ? "لا يوجد تشغيل معتمد يطابق العقد والفترة." : "No approved source run matches this contract and period."} <a href={`#/rates?view=setup&record=binding&lang=${l}`}>{c.openSetup(l)}</a></p>}
      {links.length > 0 && <>
      <ReviewPicker l={l} state={options} onRetry={retryReviews} value={review} error={typedError ? "" : reviewError} busy={busy} onPick={(id) => void readReview(id)} onOlder={() => { setOlder(true); requestAnimationFrame(() => document.getElementById("cc-review")?.focus()); }} />
      {busy && <p className="live-meta" role="status">{c.reviewReading(l)}</p>}
      <details className="cc-older" open={older} onToggle={(e) => setOlder(e.currentTarget.open)}>
        <summary>{c.reviewById(l)}</summary>
        <div className="service-field">
          <label htmlFor="cc-review">{c.review(l)}</label>
          {typedError && <p className="service-field-error" id="cc-review-typed-error">{reviewError}</p>}
          <div className="bs-inline">
            <input id="cc-review" dir="ltr" value={typed} autoComplete="off" spellCheck={false} aria-describedby={`cc-review-hint${typedError ? " cc-review-typed-error" : ""}`} aria-invalid={typedError || undefined} onChange={(e) => setTyped(e.target.value)} />
            <button type="button" className="live-secondary" aria-disabled={busy || !typed.trim() || undefined} onClick={() => void readReview(typed)}>{c.readReview(l)}</button>
          </div>
          <p className="service-hint" id="cc-review-hint">{c.reviewByIdHint(l, reviewListBound)}</p>
        </div>
      </details>
      {facts && !facts.usable && <p className="live-note-rule" role="status">{c.reviewUnusable(l)}</p>}
      {chosen && binding && facts?.usable && (
        <CommandPanel key={`${chosen.id}|${binding}|${review}|${target}`} l={l} api={api} command="pricing_policy.capture" target={target} expected={revision} proposal={false} action={c.captureAction(l)} refusalTitle={c.refused(l)}
          fixed={captureValues(chosen, binding, review, facts)}
          facts={[[c.candidateId(l), <Mono v={target} />], [c.policy(l), <Mono v={`${chosen.id} · ${chosen.digest}`} />], [c.binding(l), <Mono v={binding} />],
            [c.review(l), <Mono v={review} />], [c.reviewState(l), <><Mono v={facts.state} /> · {facts.usable ? c.yes(l) : c.no(l)}</>], [c.inputDigest(l), <Mono v={`${facts.digest} · ${facts.scopeRevision}`} />]]}
          describe={describeCapture(l)} final={() => true} onSignedOut={onSignedOut}
          onClose={() => setTarget(newId("candidate", new Date()))} onDone={(out) => { setTarget(newId("candidate", new Date())); onCaptured(out); }} />
      )}
      </>}
    </div>
  );
}

function ReviewPicker({ l, state, onRetry, value, error, busy, onPick, onOlder }: { l: Locale; state: Loaded<ReviewList>; onRetry: () => void; value: string; error: string; busy: boolean; onPick: (id: string) => void; onOlder: () => void }) {
  const rows = state.status === "ready" ? state.value.rows : [];
  const kind = pickerState(state.status, state.status === "error" ? state.error : null, rows.length);
  if (kind === "loading") return <p className="live-meta" role="status">{c.reviewsLoading(l)}</p>;
  if (kind === "denied" || kind === "failed") return <ReadFailure l={l} id="cc-reviews-denied" error={state.status === "error" ? state.error : null} onRetry={onRetry} target={c.reviewsList(l)} />;
  if (kind === "empty") return <p className="live-empty">{c.reviewsEmpty(l)} <a href={`#/reconciliation?lang=${l}`}>{c.openReconciliation(l)}</a></p>;
  const list = state.status === "ready" ? state.value : null;
  const picked = rows.some((r) => r.review === value) ? value : "";
  return (
    <div className="service-field">
      <label htmlFor="cc-review-pick">{c.reviewPick(l)}</label>
      {error && <p className="service-field-error" id="cc-review-error">{error}</p>}
      <select id="cc-review-pick" className="live-select" dir="ltr" value={picked} aria-busy={busy} aria-describedby={`cc-review-pick-hint${error ? " cc-review-error" : ""}`} onChange={(e) => onPick(e.target.value)}>
        <option value="">{c.none(l)}</option>
        {rows.map((r) => <option key={r.review} value={r.review}>{reviewOption(r)}</option>)}
      </select>
      <p className="service-hint" id="cc-review-pick-hint">{c.reviewPickHint(l)}{list?.truncated && <> {c.reviewsTruncated(l, list.rows.length, list.total)} <Button type="button" variant="ghost" onClick={onOlder}>{c.reviewById(l)}</Button></>}</p>
    </div>
  );
}
