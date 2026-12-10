import { useState } from "react";
import { CommandPanel, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import { Mono, ReadState, useRead } from "../../../../shared/preservation/parts";
import type { Effective, RunDetail } from "./api";
import { ip } from "./prepare-copy";
import { costChoices, documentRevisionProblem, prepareFieldOf, prepareRefusal, receiptOf, reviewHref, reviewIdFor, totalProblem, type PrepareReceipt } from "./prepare-model";
import type { NormalizeContext } from "./Screen";
import { Button } from "../../../../shared/controls/Button";

export function InputPrepare({ ctx, e }: { ctx: NormalizeContext; e: Effective }) {
  const { l } = ctx;
  return (
    <section className="pv-section" aria-labelledby="nz-input-review">
      <h3 id="nz-input-review">{ip.title(l)}</h3>
      <p className="pv-note">{ip.lead(l)}</p>
      {!e.usable || !e.run ? <p className="pv-empty">{ip.notUsable(l)}</p> : <Prepare ctx={ctx} run={e.run} />}
    </section>
  );
}

function Prepare({ ctx, run }: { ctx: NormalizeContext; run: string }) {
  const { l, reads } = ctx;
  const detail = useRead(() => reads.run(run), "prepare-run:" + run);
  return (
    <ReadState l={l} title={ip.title(l)} read={detail.read} onRetry={detail.reload}>
      {(d) => <PrepareForm ctx={ctx} detail={d} />}
    </ReadState>
  );
}

function PrepareForm({ ctx, detail }: { ctx: NormalizeContext; detail: RunDetail }) {
  const { l, api, revision, onSignOut } = ctx;
  const [review, setReview] = useState("");
  const [receipt, setReceipt] = useState<PrepareReceipt | null>(null);
  const [unexpected, setUnexpected] = useState(false);
  const choices = costChoices(detail.sums);
  if (choices.fields.length === 0) return <p className="pv-empty">{ip.noCost(l)}</p>;
  const fields: FieldSpec[] = [
    { name: "document", label: ip.document(l), kind: "id", hint: ip.documentHint(l) },
    { name: "document_revision", label: ip.revision(l), kind: "text", hint: ip.revisionHint(l), width: "short" },
    { name: "field", label: ip.field(l), kind: "select", hint: ip.fieldHint(l), options: choices.fields.map((f) => ({ value: f, label: f })) },
    { name: "currency", label: ip.currency(l), kind: "select", hint: ip.currencyHint(l), width: "short", options: choices.currencies.map((c) => ({ value: c, label: c })) },
    { name: "total", label: ip.total(l), kind: "text", hint: ip.totalHint(l), format: "amount" },
  ];
  const check = (name: string, value: string) =>
    name === "total" && value && totalProblem(value) ? ip.totalInvalid(l) : name === "document_revision" && value && documentRevisionProblem(value) ? ip.revisionInvalid(l) : "";
  const describe = (err: unknown) => {
    const key = prepareRefusal(err);
    if (key === "entry" || key === "stale") return <><p>{ip.refusal[key](l)}</p><ul>{ip.checks[key](l).map((c) => <li key={c}>{c}</li>)}</ul></>;
    return key ? ip.refusal[key](l) : "";
  };
  const fieldError = (err: unknown): [string, string] | null => {
    const f = prepareFieldOf(err);
    return f ? [f, ip.fieldRefused[f](l)] : null;
  };
  const open = () => { setReceipt(null); setUnexpected(false); setReview(reviewIdFor(new Date())); };
  return (
    <>
      {receipt && (
        <div className={receipt.state === "blocked" ? "live-error" : "live-note-rule"} role="status" data-state={receipt.state}>
          <p>{receipt.state === "blocked" ? ip.preparedDifference(l) : ip.preparedMatch(l)}</p>
          <dl className="pv-facts nz-facts">
            <div><dt>{ip.reviewId(l)}</dt><dd><Mono v={receipt.review} /></dd></div>
            <div><dt>{ip.document(l)}</dt><dd><Mono v={receipt.document} /></dd></div>
            <div><dt>{ip.total(l)}</dt><dd><Mono v={receipt.total} /></dd></div>
          </dl>
          <p><a href={reviewHref(receipt.review, l)}>{ip.openReview(l)}</a></p>
        </div>
      )}
      {unexpected && <div className="live-error" role="alert"><p>{ip.unexpected(l)}</p></div>}
      {!review ? (
        <div className="live-buttons nz-actions"><Button onClick={open}>{ip.open(l)}</Button></div>
      ) : (
        <CommandPanel l={l} api={api} command="input.prepare" target={review} expected={revision} proposal={false} action={ip.open(l)} refusalTitle={ip.refusedTitle(l)}
          fields={fields} fixed={{ run: detail.run }} initial={{ field: choices.field, currency: choices.currency }} check={check} describe={describe} fieldError={fieldError}
          final={(err) => prepareRefusal(err) === "stale"} note={<p>{ip.note(l)}</p>}
          facts={[[ip.reviewId(l), <Mono v={review} />], [ip.run(l), <Mono v={detail.run} />]]}
          onClose={() => setReview("")} onSignedOut={onSignOut}
          onDone={(out) => { const got = receiptOf(out.fields, review); setReview(""); setReceipt(got); setUnexpected(!got); }} />
      )}
    </>
  );
}
