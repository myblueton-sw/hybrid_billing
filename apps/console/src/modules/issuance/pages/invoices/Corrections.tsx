import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type Fact, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import { refusalCode } from "../../../calculation/pages/billing-runs/runs-read";
import type { Inspection, Reader, Summary } from "./api";
import { correctionReasons, loadCorrections, type Correction, type CorrectionList, type CorrectionRead } from "./corrections-api";
import {
  approveBlock, correctionOrder, creditDraft, freshCorrectionId, linesField, mine, placeOf, remainingOf, replacementOptions, requestGate, subtractDecimals,
  type ActionGate, type CreditDraft,
} from "./corrections-model";
import { useCorrectionCopy } from "./corrections-copy";
import { ChainTable, ChainTotals, CorrectionCard, Money } from "./CorrectionParts";
import { detailHref, type RunLink } from "./model";
import { Ltr } from "./Parts";

const reloading = new Set(["revision_conflict", "evidence_stale", "invalid_stage", "not_requested", "correction_applied"]);
const finalCodes = new Set(["revision_conflict", "evidence_stale", "invalid_stage", "not_requested", "correction_applied", "original_replaced", "credit_used", "correction_pending", "permission_denied", "self_approval_denied", "not_requester"]);
export const maxLinesBytes = 4096;

type Open = { kind: "none" } | { kind: "credit"; id: string; locked: CreditDraft | null } | { kind: "reissue"; id: string; chosen: string; locked: boolean } | { kind: "approve"; id: string } | { kind: "withdraw"; id: string };

export type CorrectionsProps = {
  l: Locale; api: AdminClient; reader: Reader; row: Summary; inspection: Inspection; link: RunLink; docs: readonly Summary[]; user: string; query: URLSearchParams;
  onDone: (message: string) => void; onReload: () => void; initial?: CorrectionRead | null;
};

export function CorrectionsSection(props: CorrectionsProps) {
  const { l, reader, row } = props;
  const { c } = useCorrectionCopy();
  const [read, setRead] = useState<CorrectionRead | null>(props.initial ?? null);
  const seq = useRef(0);
  useEffect(() => {
    if (props.initial !== undefined) return;
    const mine = ++seq.current;
    setRead(null);
    loadCorrections(reader, { original: row.draft }).then((r) => { if (mine === seq.current) setRead(r); });
    return () => { seq.current++; };
  }, [reader, row.draft, props.initial]);
  return (
    <section className="i01-block i01-corrections" aria-labelledby="i01-corr-title" data-i01-section="corrections">
      <h3 id="i01-corr-title">{c(l, "head")}</h3>
      <p className="i01-text">{c(l, "intro")}</p>
      <p className="i01-muted i01-text">{c(l, "rights")}</p>
      {!read ? <p className="i01-muted" role="status">{c(l, "loading")}</p>
        : read.kind === "denied" ? <p className="i01-unknown">{c(l, "readDenied")}</p>
        : read.kind === "failed" ? <p className="i01-unknown" role="alert">{c(l, "readFailed")} <span className="i01-id"><Ltr v={read.code} /></span></p>
        : read.kind === "loaded" ? <Loaded {...props} read={read} list={read.list} /> : null}
      <p className="i01-muted i01-text">{c(l, "synthetic")}</p>
    </section>
  );
}

type LoadedProps = CorrectionsProps & { read: CorrectionRead; list: CorrectionList };

function Loaded(props: LoadedProps) {
  const { l, row, list, read, query, inspection } = props;
  const { c, blocker } = useCorrectionCopy();
  const [open, setOpen] = useState<Open>({ kind: "none" });
  const place = placeOf(list, row.draft);
  const own = [...mine(list, row.draft)].sort(correctionOrder);
  const credit = requestGate("credit", row, props.link, read, row.draft);
  const reissue = requestGate("reissue", row, props.link, read, row.draft);
  const close = () => setOpen({ kind: "none" });
  const head = place && place.doc.replaced_by ? place.chain.head : "";
  const originalApprover = inspection.review?.actor ?? row.review_actor ?? "";
  return (
    <>
      {place ? <ChainTable l={l} chain={place.chain} draft={row.draft} query={query} /> : <p>{c(l, "chainNone")}</p>}
      {place && <ChainTotals l={l} totals={list.totals.filter((t) => t.currency === place.chain.currency)} />}
      {head && <p><a href={detailHref(head, query)}>{c(l, "goHead", { id: head })}</a></p>}
      <div className="i01-corr-actions" role="group" aria-label={c(l, "head")}>
        <Request l={l} kind="credit" gate={credit} onOpen={() => setOpen({ kind: "credit", id: freshCorrectionId(row.draft), locked: null })} reasonText={blocker} />
        <Request l={l} kind="reissue" gate={reissue} onOpen={() => setOpen({ kind: "reissue", id: freshCorrectionId(row.draft), chosen: "", locked: false })} reasonText={blocker} />
      </div>
      {open.kind === "credit" && <CreditForm {...props} open={open} setOpen={setOpen} onClose={close} />}
      {open.kind === "reissue" && <ReissueForm {...props} open={open} setOpen={setOpen} onClose={close} />}
      <h4 id="i01-corr-list-title">{c(l, "listHead")}</h4>
      {own.length === 0 ? <p>{c(l, "listNone")}</p> : (
        <ul className="i01-corr-list" aria-labelledby="i01-corr-list-title">
          {own.map((item) => (
            <CorrectionCard key={item.id} l={l} item={item} actions={
              <ItemActions {...props} item={item} open={open} setOpen={setOpen} onClose={close} originalApprover={originalApprover} />
            } />
          ))}
        </ul>
      )}
      {own.length > 0 && <p className="i01-count" role="status">{(read.kind === "loaded" && read.more ? c(l, "listMore", { n: own.length }) : c(l, "listEnd", { n: own.length }))}</p>}
    </>
  );
}

function Request({ l, kind, gate, onOpen, reasonText }: { l: Locale; kind: "credit" | "reissue"; gate: ActionGate; onOpen: () => void; reasonText: (l: Locale, b: Exclude<ActionGate, { allowed: true }>["reason"]) => string }) {
  const { c } = useCorrectionCopy();
  const reasonId = `i01-${kind}-why`;
  const blocked = !gate.allowed;
  return (
    <div className="i01-corr-request">
      <Button id={`i01-${kind}`} variant={kind === "credit" ? "primary" : "secondary"} blocked={blocked} reasonId={!gate.allowed ? reasonId : undefined} onClick={onOpen}>
        {c(l, kind === "credit" ? "creditAction" : "reissueAction")}
      </Button>
      {!gate.allowed && <p id={reasonId} className="i01-why i01-text" data-i01-gate={gate.reason}>{reasonText(l, gate.reason)}</p>}
    </div>
  );
}

function usePanelParts(l: Locale, onReload: () => void) {
  const { c, refusal, reason } = useCorrectionCopy();
  const describe = (err: unknown): ReactNode => {
    const code = refusalCode(err);
    if (!code) return "";
    return (
      <>
        <p>{refusal(l, code)}</p>
        {reloading.has(code) && <Button variant="secondary" onClick={onReload}>{c(l, "reload")}</Button>}
      </>
    );
  };
  const fields: FieldSpec[] = [
    { name: "reason", label: c(l, "reasonField"), kind: "select", required: true, options: correctionReasons.map((r) => ({ value: r, label: reason(l, r) })) },
    { name: "evidence", label: c(l, "evidenceField"), kind: "id", required: true, hint: c(l, "evidenceHint") },
  ];
  return { describe, fields, final: (err: unknown) => finalCodes.has(refusalCode(err)) };
}

function CreditForm(props: LoadedProps & { open: Extract<Open, { kind: "credit" }>; setOpen: (o: Open) => void; onClose: () => void }) {
  const { l, api, row, inspection, open, setOpen, onClose, onDone, onReload } = props;
  const { c, lineProblem } = useCorrectionCopy();
  const [entered, setEntered] = useState<Record<number, string>>({});
  const [tried, setTried] = useState(false);
  const parts = usePanelParts(l, onReload);
  const list = props.read.kind === "loaded" ? props.read.list : null;
  if (inspection.next || !list) return <p className="i01-why i01-text">{c(l, "linesWait")}</p>;
  const remaining = remainingOf(inspection.lines, list, row.draft);
  const scale = row.scale;
  const draft = creditDraft(inspection.lines, entered, scale, remaining);
  const field = linesField(draft.lines);
  const tooLong = new TextEncoder().encode(field).length > maxLinesBytes;
  const after = subtractDecimals(placeOf(list, row.draft)?.doc.effective ?? inspection.total, draft.total);
  const proceed = () => {
    setTried(true);
    if (Object.keys(draft.problems).length > 0 || draft.lines.length === 0 || tooLong) return;
    setOpen({ ...open, locked: draft });
  };
  const values = { period: row.period };
  const locked = open.locked;
  return (
    <div className="i01-corr-form" data-i01-form="credit">
      <h4 id="i01-credit-title" tabIndex={-1}>{c(l, "creditAction")}</h4>
      <p className="i01-text">{c(l, "creditHelp")}</p>
      <p className="i01-text">{c(l, "creditPeriod", values)}</p>
      <div className="table-wrap i01-lines-wrap" tabIndex={0} role="region" aria-labelledby="i01-credit-title">
        <table className="data-table row-list i01-corr-entry">
          <thead><tr><th scope="col">{c(l, "colLine")}</th><th scope="col">{c(l, "colTax")}</th><th scope="col" className="cell-num">{c(l, "colRemaining")}</th><th scope="col">{c(l, "colEnter")}</th></tr></thead>
          <tbody>
            {inspection.lines.map((line) => {
              const left = remaining(line.index);
              const problem = tried || entered[line.index] ? draft.problems[line.index] : undefined;
              const inputId = `i01-credit-line-${line.index}`;
              return (
                <tr key={line.index}>
                  <th scope="row" data-label={c(l, "colLine")}><span className="i01-lines"><Ltr v={line.index + 1} /><span className="i01-muted" dir="auto">{line.text}</span></span></th>
                  <td data-label={c(l, "colTax")}>{line.tax ? c(l, "yes") : c(l, "no")}</td>
                  <td className="cell-num" data-label={c(l, "colRemaining")}><Money l={l} amount={left} currency={row.currency} /></td>
                  <td data-label={c(l, "colEnter")}>
                    <div className="i01-corr-cell">
                      <label className="sr-only" htmlFor={inputId}>{c(l, "colEnter")} <Ltr v={line.index + 1} /></label>
                      <input id={inputId} type="text" dir="ltr" inputMode="decimal" className="live-mono pv-amount" value={entered[line.index] ?? ""} readOnly={!!locked} aria-readonly={locked ? "true" : undefined}
                        aria-invalid={problem ? "true" : undefined} aria-describedby={problem ? inputId + "-error" : undefined} autoComplete="off" spellCheck={false}
                        onChange={(e) => setEntered({ ...entered, [line.index]: e.target.value })} />
                      {!locked && <button type="button" className="i01-text-link" aria-label={c(l, "fullLineLabel", { n: line.index + 1 })} onClick={() => setEntered({ ...entered, [line.index]: left })}>{c(l, "fullLine")}</button>}
                    </div>
                    {problem && <p id={inputId + "-error"} className="service-field-error">{lineProblem(l, problem, { scale, remaining: left })}</p>}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <dl className="i01-sum-list">
        <div className="i01-sum-total"><dt>{c(l, "creditTotal")}</dt><dd><Money l={l} amount={draft.total} currency={row.currency} /></dd></div>
        <div><dt>{c(l, "creditAfter")}</dt><dd><Money l={l} amount={after} currency={row.currency} /></dd></div>
      </dl>
      {tried && draft.lines.length === 0 && Object.keys(draft.problems).length === 0 && <p className="service-field-error" role="alert">{c(l, "noLine")}</p>}
      {tooLong && <p className="service-field-error" role="alert">{c(l, "tooManyLines")}</p>}
      {!locked ? (
        <div className="live-buttons">
          <Button variant="primary" onClick={proceed}>{c(l, "continue")}</Button>
          <button type="button" className="service-button-link" onClick={onClose}>{c(l, "cancel")}</button>
        </div>
      ) : (
        <>
          <p><button type="button" className="i01-text-link" onClick={() => setOpen({ ...open, locked: null })}>{c(l, "changeLines")}</button></p>
          <CommandPanel l={l} api={api} command="correction.request" target={open.id} proposal={false} action={c(l, "creditAction")} refusalTitle={c(l, "refused")}
            fixed={{ original: row.draft, original_digest: inspection.digest, kind: "credit", lines: linesField(locked.lines) }} fields={parts.fields}
            facts={[[c(l, "creditTotal"), <Money l={l} amount={locked.total} currency={row.currency} />], [c(l, "creditAfter"), <Money l={l} amount={after} currency={row.currency} />]] satisfies Fact[]}
            note={<><p>{c(l, "creditPeriod", values)}</p><p>{c(l, "approveNote")}</p></>} describe={parts.describe} final={parts.final}
            onClose={onClose} onDone={() => { onClose(); onDone(c(l, "requested", { id: open.id })); }} />
        </>
      )}
    </div>
  );
}

function ReissueForm(props: LoadedProps & { open: Extract<Open, { kind: "reissue" }>; setOpen: (o: Open) => void; onClose: () => void }) {
  const { l, api, row, inspection, docs, open, setOpen, onClose, onDone, onReload } = props;
  const { c } = useCorrectionCopy();
  const parts = usePanelParts(l, onReload);
  const list = props.read.kind === "loaded" ? props.read.list : null;
  if (!list) return null;
  const options = replacementOptions(docs, row, list);
  const chosen = options.find((d) => d.draft === open.chosen);
  const effective = placeOf(list, row.draft)?.doc.effective ?? inspection.total;
  return (
    <div className="i01-corr-form" data-i01-form="reissue">
      <h4 tabIndex={-1}>{c(l, "reissueAction")}</h4>
      <p className="i01-text">{c(l, "reissueHelp")}</p>
      {list.partial ? <p className="i01-unknown">{c(l, "replacementPartial")}</p> : options.length === 0 ? <p className="i01-why i01-text">{c(l, "replacementNone")}</p> : open.locked && chosen ? (
        <p><strong>{c(l, "replacementField")}</strong> <Ltr v={chosen.draft} /> <button type="button" className="i01-text-link" onClick={() => setOpen({ ...open, locked: false })}>{c(l, "changeReplacement")}</button></p>
      ) : (
        <fieldset className="i01-corr-choices">
          <legend>{c(l, "replacementField")}</legend>
          {options.map((d) => (
            <label key={d.draft} className="i01-corr-choice">
              <input type="radio" name="i01-replacement" value={d.draft} checked={open.chosen === d.draft} onChange={() => setOpen({ ...open, chosen: d.draft })} />
              <span><Ltr v={d.draft} /> · <Money l={l} amount={d.total} currency={d.currency} /></span>
            </label>
          ))}
        </fieldset>
      )}
      {chosen && (
        <dl className="i01-sum-list">
          <div><dt>{c(l, "reissueCredit")}</dt><dd><Money l={l} amount={effective} currency={row.currency} /></dd></div>
          <div className="i01-sum-total"><dt>{c(l, "reissueNew")}</dt><dd><Money l={l} amount={chosen.total} currency={chosen.currency} /></dd></div>
        </dl>
      )}
      {!open.locked ? (
        <div className="live-buttons">
          <Button variant="primary" blocked={!chosen} reasonId={!chosen ? "i01-reissue-choose" : undefined} onClick={() => chosen && setOpen({ ...open, locked: true })}>{c(l, "continue")}</Button>
          {!chosen && options.length > 0 && <p id="i01-reissue-choose" className="i01-why">{c(l, "chooseReplacement")}</p>}
          <button type="button" className="service-button-link" onClick={onClose}>{c(l, "cancel")}</button>
        </div>
      ) : chosen ? (
        <CommandPanel l={l} api={api} command="correction.request" target={open.id} proposal={false} action={c(l, "reissueAction")} refusalTitle={c(l, "refused")}
          fixed={{ original: row.draft, original_digest: inspection.digest, kind: "reissue", replacement: chosen.draft, replacement_digest: chosen.digest }} fields={parts.fields}
          facts={[[c(l, "factReplacement"), <Ltr v={chosen.draft} />], [c(l, "reissueCredit"), <Money l={l} amount={effective} currency={row.currency} />], [c(l, "reissueNew"), <Money l={l} amount={chosen.total} currency={chosen.currency} />]] satisfies Fact[]}
          note={<p>{c(l, "approveNote")}</p>} describe={parts.describe} final={parts.final}
          onClose={onClose} onDone={() => { onClose(); onDone(c(l, "requested", { id: open.id })); }} />
      ) : null}
    </div>
  );
}

function ItemActions(props: LoadedProps & { item: Correction; open: Open; setOpen: (o: Open) => void; onClose: () => void; originalApprover: string }) {
  const { l, api, item, open, setOpen, onClose, onDone, onReload, user, docs, originalApprover } = props;
  const { c, approveBlocked, withdrawOther } = useCorrectionCopy();
  const parts = usePanelParts(l, onReload);
  if (item.state !== "requested") return null;
  const block = approveBlock(item, user, originalApprover, docs);
  const requester = item.requester === user;
  const base = `i01-act-${item.id.replace(/[^A-Za-z0-9-]/g, "-")}`;
  if ((open.kind === "approve" || open.kind === "withdraw") && open.id === item.id) {
    const approve = open.kind === "approve";
    return (
      <CommandPanel l={l} api={api} command={approve ? "correction.approve" : "correction.withdraw"} target={item.id} proposal={false} action={c(l, approve ? "approveAction" : "withdrawAction")} refusalTitle={c(l, "refused")}
        fixed={approve ? { digest: item.digest } : {}} facts={[[c(l, "factChange"), <Money l={l} amount={item.difference} currency={item.currency} />], [c(l, "factAfter"), <Money l={l} amount={item.target} currency={item.currency} />]] satisfies Fact[]}
        note={<p>{c(l, approve ? "approveNote" : "withdrawNote")}</p>} describe={parts.describe} final={parts.final}
        onClose={onClose} onDone={() => { onClose(); onDone(c(l, approve ? "approved" : "withdrawn", { id: item.id })); }} />
    );
  }
  return (
    <div className="i01-corr-item-actions">
      <div className="i01-corr-request">
        <Button variant="primary" blocked={!!block} reasonId={block ? base + "-approve-why" : undefined} onClick={() => setOpen({ kind: "approve", id: item.id })}>{c(l, "approveAction")}</Button>
        {block && <p id={base + "-approve-why"} className="i01-why i01-text">{approveBlocked(l, block)}</p>}
      </div>
      <div className="i01-corr-request">
        <Button variant="secondary" blocked={!requester} reasonId={!requester ? base + "-withdraw-why" : undefined} onClick={() => setOpen({ kind: "withdraw", id: item.id })}>{c(l, "withdrawAction")}</Button>
        {!requester && <p id={base + "-withdraw-why"} className="i01-why i01-text">{withdrawOther(l, item.requester)}</p>}
      </div>
    </div>
  );
}
