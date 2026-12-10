import { useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import type { CorrectionRecord, DocumentKey, DocumentRevisions } from "./api";
import { refusalText, stateText, verdictText } from "./copy";
import { dc, evictedBlockerText } from "./approval-copy";
import { readFailureOf } from "./model";
import { Code, CodeLine, Facts, Joined, ReadProblem, Reason, Stamp } from "./parts";
import { Button } from "../../../../shared/controls/Button";

const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;
const fields = ["issuer", "account", "document"] as const;

export function DocumentQuery({ l, value, onRead }: { l: Locale; value: DocumentKey | null; onRead: (k: DocumentKey) => void }) {
  const [draft, setDraft] = useState<DocumentKey>(value ?? { issuer: "", account: "", document: "" });
  const [problem, setProblem] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const k = { issuer: draft.issuer.trim(), account: draft.account.trim(), document: draft.document.trim() };
    const ok = fields.every((f) => idPattern.test(k[f]));
    setProblem(!ok);
    if (ok) onRead(k);
  };
  return (
    <form className="rs-doc-query" noValidate onSubmit={submit} data-review-item="S06:recon:action:document-read">
      {problem && <p className="service-field-error" id="rs-doc-problem" role="alert">{dc(l, "missing")}</p>}
      <div className="rs-doc-fields">
        {fields.map((f) => (
          <div key={f} className="service-field">
            <label htmlFor={"rs-doc-" + f}>{dc(l, f)}</label>
            <input id={"rs-doc-" + f} type="text" dir="ltr" autoComplete="off" spellCheck={false} value={draft[f]} aria-invalid={(problem && !idPattern.test(draft[f].trim())) || undefined}
              aria-describedby={problem ? "rs-doc-problem" : undefined} onChange={(e) => setDraft({ ...draft, [f]: e.target.value })} />
          </div>
        ))}
      </div>
      <Button type="submit" className="rs-button">{dc(l, "read")}</Button>
    </form>
  );
}

export function DocumentProblem({ l, error, onRetry }: { l: Locale; error: unknown; onRetry: () => void }) {
  if (readFailureOf(error) === "notFound") return <div className="rs-state" role="alert" data-state="notFound" data-review-item="S06:recon:state:not-found"><p>{dc(l, "notFound")}</p></div>;
  if (error instanceof AdminError && error.failure === "invalid") return <div className="rs-state" role="alert" data-state="invalid"><p>{dc(l, "invalid", { code: error.code || error.failure })}</p></div>;
  return <ReadProblem l={l} error={error} onRetry={onRetry} />;
}

function correctionState(l: Locale, c: CorrectionRecord): ReactNode {
  if (c.state === "proposed") return dc(l, "stateProposed");
  if (c.state === "approved") return dc(l, "stateApproved");
  if (c.state === "closed") return dc(l, "stateClosed");
  return <Code v={c.state} />;
}

function People({ l, c }: { l: Locale; c: CorrectionRecord }) {
  const split = (text: string, who: string) => { const [a, b] = text.split("\u0000"); return <>{a}<Code v={who} />{b}</>; };
  return (
    <>
      <Code v={c.proposer} />
      {c.approver && <span className="rs-row-sub">{split(dc(l, "approvedBy", { who: "\u0000" }), c.approver)}</span>}
      {c.closer && <span className="rs-row-sub">{split(dc(l, "closedBy", { who: "\u0000" }), c.closer)}</span>}
    </>
  );
}

function History({ l, rows }: { l: Locale; rows: CorrectionRecord[] }) {
  if (rows.length === 0) return <p>{dc(l, "noHistory")}</p>;
  return (
    <div className="live-table rs-table-wrap">
      <table className="rs-table rs-history" data-review-item="S06:recon:list:corrections">
        <caption className="visually-hidden">{dc(l, "history")}</caption>
        <thead><tr><th scope="col">{dc(l, "colChange")}</th><th scope="col">{dc(l, "colState")}</th><th scope="col">{dc(l, "colPeople")}</th><th scope="col">{dc(l, "colVoided")}</th><th scope="col">{dc(l, "colWhen")}</th></tr></thead>
        <tbody>{rows.map((c, n) => (
          <tr key={n}>
            <td data-label={dc(l, "colChange")}><Code v={`r${c.from} → r${c.to}`} /></td>
            <td data-label={dc(l, "colState")}>{correctionState(l, c)}{c.closing && <> <Code v={c.closing} /></>}</td>
            <td data-label={dc(l, "colPeople")}><People l={l} c={c} /></td>
            <td data-label={dc(l, "colVoided")}>{c.voided.length ? c.voided.map((r) => <CodeLine key={r} v={r} />) : dc(l, "none")}</td>
            <td data-label={dc(l, "colWhen")}><span className="rs-row-sub">{dc(l, "whenProposed")} <Stamp l={l} at={c.proposed} /></span>{c.decided && <span className="rs-row-sub">{dc(l, "whenDecided")} <Stamp l={l} at={c.decided} /></span>}</td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  );
}

function Blockers({ l, doc }: { l: Locale; doc: DocumentRevisions }) {
  const b = doc.blockers;
  if (b.runs.length === 0) return <p>{dc(l, "noBlockers")}</p>;
  return (
    <>
      <p className="rs-note">{dc(l, "blockersNote")}</p>
      {b.total > b.runs.length && <p className="rs-note">{dc(l, "shown", { n: b.runs.length, total: b.total })}</p>}
      <div className="live-table rs-table-wrap">
        <table className="rs-table rs-blockers" data-review-item="S06:recon:list:correction-blockers">
          <caption className="visually-hidden">{dc(l, "blockers")}</caption>
          <thead><tr><th scope="col">{dc(l, "colRun")}</th><th scope="col">{dc(l, "colRevision")}</th><th scope="col">{dc(l, "colReasons")}</th></tr></thead>
          <tbody>{b.runs.map((r) => (
            <tr key={r.run}>
              <td data-label={dc(l, "colRun")}><Code v={r.run} /></td>
              <td data-label={dc(l, "colRevision")}><Code v={"r" + r.revision} /></td>
              <td data-label={dc(l, "colReasons")}><ul className="rs-reasons">{r.reasons.map((c) => <Reason key={c} text={c === "evicted" ? evictedBlockerText(l, r.revision) : refusalText(l, "correction", c, r.revision)} code={c} />)}</ul></td>
            </tr>
          ))}</tbody>
        </table>
      </div>
    </>
  );
}

export function DocumentView({ l, doc, onSelectRun, actions, outcome }: { l: Locale; doc: DocumentRevisions; onSelectRun: (run: string) => void; actions?: ReactNode; outcome?: ReactNode }) {
  return (
    <div className="rs-documents-view" data-document={doc.document}>
      <section className="rs-section" aria-labelledby="rs-doc-current-title" data-review-item="S06:recon:field:document-current">
        <h4 id="rs-doc-current-title" className="rs-doc-title"><Joined items={[<Code v={doc.issuer} />, <Code v={doc.account} />, <Code v={doc.document} />]} /></h4>
        <Facts rows={[[dc(l, "current"), <Code v={"r" + doc.currentRevision} />]]} />
        <h5>{dc(l, "currentRuns")}</h5>
        {doc.currentRuns.length === 0 ? <p>{dc(l, "noCurrentRuns")}</p> : (
          <div className="live-table rs-table-wrap">
            <table className="rs-table rs-doc-runs">
              <caption className="visually-hidden">{dc(l, "currentRuns")}</caption>
              <thead><tr><th scope="col">{dc(l, "colRun")}</th><th scope="col">{dc(l, "colCurrency")}</th><th scope="col">{dc(l, "colState")}</th><th scope="col">{dc(l, "colVerdict")}</th></tr></thead>
              <tbody>{doc.currentRuns.map((r) => (
                <tr key={r.run}>
                  <td data-label={dc(l, "colRun")}><button type="button" className="rs-run-id" onClick={() => onSelectRun(r.run)}><bdi dir="ltr">{r.run}</bdi></button></td>
                  <td data-label={dc(l, "colCurrency")}><Code v={r.currency} /></td>
                  <td data-label={dc(l, "colState")}>{stateText(l, r.state)}</td>
                  <td data-label={dc(l, "colVerdict")}>{verdictText(l, r.verdict)}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
        <h5>{dc(l, "superseded")}</h5>
        <div data-review-item="S06:recon:list:superseded">
          {doc.superseded.runs.length === 0 ? <p>{dc(l, "noSuperseded")}</p> : (
            <>
              <p className="rs-note">{dc(l, "shown", { n: doc.superseded.runs.length, total: doc.superseded.total })}</p>
              <ul className="rs-plain-list">{doc.superseded.runs.map((r) => <li key={r}><button type="button" className="rs-run-id" onClick={() => onSelectRun(r)}><bdi dir="ltr">{r}</bdi></button></li>)}</ul>
            </>
          )}
        </div>
      </section>
      <section className="rs-section" aria-labelledby="rs-doc-pending-title" data-review-item="S06:recon:field:correction-pending">
        <h4 id="rs-doc-pending-title" tabIndex={-1}>{dc(l, "pending")}</h4>
        {outcome}
        {doc.pending ? (
          <Facts rows={[[dc(l, "colChange"), <Code v={`r${doc.pending.from} → r${doc.pending.to}`} />], [dc(l, "proposedBy"), <Code v={doc.pending.proposer} />],
            [dc(l, "proposedAt"), <Stamp l={l} at={doc.pending.proposed} />]]} />
        ) : <p>{dc(l, "noPending")}</p>}
        {actions}
      </section>
      <section className="rs-section" aria-labelledby="rs-doc-blockers-title">
        <h4 id="rs-doc-blockers-title">{dc(l, "blockers")}</h4>
        <Blockers l={l} doc={doc} />
      </section>
      <section className="rs-section" aria-labelledby="rs-doc-history-title">
        <h4 id="rs-doc-history-title">{dc(l, "history")}</h4>
        <History l={l} rows={doc.corrections} />
      </section>
    </div>
  );
}
