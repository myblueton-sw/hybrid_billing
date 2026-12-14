import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type Fact, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import { grouped, roundHalfEven } from "../../../calculation/pages/billing-runs/runs-model";
import type { Inspection, Reader, Summary } from "./api";
import { correctionReasons, loadSectionReads, type Correction, type CorrectionList, type CorrectionRead } from "./corrections-api";
import {
  approveBlock, correctionOrder, correctionRefusal, correctionsHref, creditDraft, creditFields, decisionFields, freshCorrectionId, isZeroDecimal, linesTooLong, mine, placeOf, remainingOf,
  reissueFields, replacementOptions, requestGate, subtractDecimals, type ActionGate, type CreditDraft,
} from "./corrections-model";
import { useCorrectionCopy } from "./corrections-copy";
import { ChainTable, ChainTotals, CorrectionCard, Filled, Money } from "./CorrectionParts";
import { detailHref, monthHref, type RunLink } from "./model";
import { Ltr } from "./Parts";

const reloading = new Set(["revision_conflict", "evidence_stale", "invalid_stage", "not_requested", "correction_applied", "line_unknown", "prerequisite_failed", "invalid_request"]);
const finalCodes = new Set(["revision_conflict", "evidence_stale", "invalid_stage", "not_requested", "correction_applied", "original_replaced", "credit_used", "correction_pending", "permission_denied", "self_approval_denied", "not_requester", "unsupported_capability"]);

type Open = { kind: "none" } | { kind: "credit"; id: string; locked: CreditDraft | null } | { kind: "reissue"; id: string; chosen: string; locked: boolean } | { kind: "approve"; id: string } | { kind: "withdraw"; id: string };

export type LinesMore = { more: "idle" | "busy" | "failed"; onMore: () => void };

export type CorrectionsProps = {
  l: Locale; api: AdminClient; reader: Reader; row: Summary; inspection: Inspection; link: RunLink; docs: readonly Summary[]; user: string; query: URLSearchParams;
  onDone: (message: string) => void; onReload: () => void; lines?: LinesMore; initial?: CorrectionRead | null; initialMonth?: CorrectionRead | null;
};

export function CorrectionsSection(props: CorrectionsProps) {
  const { l, reader, row } = props;
  const { c } = useCorrectionCopy();
  const [read, setRead] = useState<CorrectionRead | null>(props.initial ?? null);
  const [month, setMonth] = useState<CorrectionRead | null>(props.initialMonth ?? null);
  const seq = useRef(0);
  useEffect(() => {
    if (props.initial !== undefined) return;
    const mine = ++seq.current;
    setRead(null);
    setMonth(null);
    loadSectionReads(reader, row.draft, row.period).then(([r, m]) => { if (mine === seq.current) { setRead(r); setMonth(m); } });
    return () => { seq.current++; };
  }, [reader, row.draft, row.period, props.initial]);
  const credit = requestGate("credit", row, props.link, read, row.draft, month, props.docs);
  const reissue = requestGate("reissue", row, props.link, read, row.draft, month, props.docs);
  const closedOff = !credit.allowed && !reissue.allowed && credit.reason === "run_open" && reissue.reason === "run_open";
  return (
    <section className="i01-block i01-corrections" aria-labelledby="i01-corr-title" data-i01-section="corrections">
      <h3 id="i01-corr-title">{c(l, "head")}</h3>
      {closedOff ? <Requests {...props} credit={credit} reissue={reissue} onOpen={() => undefined} runLink /> : (
        <>
          <p className="i01-text">{c(l, "intro")}</p>
          <p className="i01-muted i01-text">{c(l, "rights")}</p>
          {!read ? <p className="i01-muted" role="status">{c(l, "loading")}</p>
            : read.kind === "denied" ? <p className="i01-unknown">{c(l, "readDenied")}</p>
            : read.kind === "failed" ? <p className="i01-unknown" role="alert">{c(l, "readFailed")} <span className="i01-id"><Ltr v={read.code} /></span></p>
            : <Loaded {...props} read={read} list={read.list} month={month} credit={credit} reissue={reissue} />}
          <p className="i01-muted i01-text">{c(l, "synthetic")}</p>
        </>
      )}
    </section>
  );
}

type Gates = { credit: ActionGate; reissue: ActionGate };
type LoadedProps = CorrectionsProps & Gates & { read: CorrectionRead; list: CorrectionList; month: CorrectionRead | null };

const refocus = (id: string) => setTimeout(() => document.getElementById(id)?.focus(), 0);

function Requests({ l, row, query, credit, reissue, onOpen, runLink = false }: CorrectionsProps & Gates & { onOpen: (kind: "credit" | "reissue") => void; runLink?: boolean }) {
  const { c, blocker } = useCorrectionCopy();
  const shared = !credit.allowed && !reissue.allowed && credit.reason === reissue.reason ? credit.reason : "";
  const reasonOf = (kind: "credit" | "reissue", gate: ActionGate) => (gate.allowed ? undefined : shared ? "i01-request-why" : `i01-${kind}-why`);
  const one = (kind: "credit" | "reissue", gate: ActionGate) => (
    <div className="i01-corr-request">
      <Button id={`i01-${kind}`} variant={kind === "credit" ? "primary" : "secondary"} blocked={!gate.allowed} reasonId={reasonOf(kind, gate)} onClick={() => onOpen(kind)}>
        {c(l, kind === "credit" ? "creditAction" : "reissueAction")}
      </Button>
      {!gate.allowed && !shared && <p id={`i01-${kind}-why`} className="i01-why i01-text" data-i01-gate={gate.reason}>{blocker(l, gate.reason)}</p>}
    </div>
  );
  return (
    <div className="i01-corr-requests">
      <div className="i01-corr-actions" role="group" aria-label={c(l, "head")}>
        {one("credit", credit)}
        {one("reissue", reissue)}
      </div>
      {shared && (
        <p id="i01-request-why" className="i01-why i01-text" data-i01-gate={shared}>
          {blocker(l, shared)}{runLink && <> <a href={monthHref(row.period, query)}>{c(l, "openRun", { period: row.period })}</a></>}
        </p>
      )}
    </div>
  );
}

function Loaded(props: LoadedProps) {
  const { l, row, list, read, query, inspection } = props;
  const { c } = useCorrectionCopy();
  const [open, setOpen] = useState<Open>({ kind: "none" });
  const opener = useRef("");
  const place = placeOf(list, row.draft);
  const own = [...mine(list, row.draft)].sort(correctionOrder);
  const close = () => { setOpen({ kind: "none" }); if (opener.current) refocus(opener.current); };
  const begin = (next: Open, from: string) => { opener.current = from; setOpen(next); };
  const head = place && place.doc.replaced_by ? place.chain.head : "";
  const originalApprover = inspection.review?.actor ?? row.review_actor ?? "";
  return (
    <>
      {place ? <ChainTable l={l} chain={place.chain} draft={row.draft} query={query} /> : <p>{c(l, "chainNone")}</p>}
      {place && <ChainTotals l={l} totals={list.totals.filter((t) => t.currency === place.chain.currency)} />}
      {head && <p><a href={detailHref(head, query)}><Filled text={c(l, "goHead")} values={{ id: head }} /></a></p>}
      <p><a href={correctionsHref(query, row.period)}><Filled text={c(l, "monthLink")} values={{ period: row.period }} /></a></p>
      <Requests {...props} onOpen={(kind) => begin(kind === "credit" ? { kind, id: freshCorrectionId(row.draft), locked: null } : { kind, id: freshCorrectionId(row.draft), chosen: "", locked: false }, `i01-${kind}`)} />
      {open.kind === "credit" && <CreditForm {...props} open={open} setOpen={setOpen} onClose={close} />}
      {open.kind === "reissue" && <ReissueForm {...props} open={open} setOpen={setOpen} onClose={close} />}
      <h4 id="i01-corr-list-title">{c(l, "listHead")}</h4>
      {own.length === 0 ? <p>{c(l, "listNone")}</p> : (
        <ul className="i01-corr-list" aria-labelledby="i01-corr-list-title">
          {own.map((item) => (
            <CorrectionCard key={item.id} l={l} item={item} actions={
              <ItemActions {...props} item={item} open={open} begin={begin} onClose={close} originalApprover={originalApprover} />
            } />
          ))}
        </ul>
      )}
      {own.length > 0 && <p className="i01-count" role="status">{(read.kind === "loaded" && read.more ? c(l, "listMore", { n: own.length }) : c(l, "listEnd", { n: own.length }))}</p>}
    </>
  );
}

function usePanelParts(l: Locale, onReload: () => void) {
  const { c, refusal, reason } = useCorrectionCopy();
  const describe = (err: unknown): ReactNode => {
    const code = correctionRefusal(err);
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
  return { describe, fields, final: (err: unknown) => finalCodes.has(correctionRefusal(err)) };
}

const capText = (amount: string, scale: number, currency: string) => `${currency} ${grouped(roundHalfEven(amount, scale))}`;

function CreditForm(props: LoadedProps & { open: Extract<Open, { kind: "credit" }>; setOpen: (o: Open) => void; onClose: () => void }) {
  const { l, api, row, inspection, open, setOpen, onClose, onDone, onReload, lines: more } = props;
  const { c, lineProblem } = useCorrectionCopy();
  const [entered, setEntered] = useState<Record<number, string>>({});
  const [tried, setTried] = useState(false);
  const parts = usePanelParts(l, onReload);
  const list = props.read.kind === "loaded" ? props.read.list : null;
  if (inspection.next || !list) {
    return (
      <div className="i01-corr-form" data-i01-form="credit">
        <p id="i01-lines-wait" className="i01-why i01-text">{c(l, "linesWait")}</p>
        {more && inspection.next && <Button busy={more.more === "busy"} onClick={more.onMore}>{c(l, "loadLines", { n: inspection.lines.length, total: inspection.count })}</Button>}
        {more?.more === "failed" && <p className="i01-error" role="alert">{c(l, "linesFailed")}</p>}
        <p><button type="button" className="service-button-link" onClick={onClose}>{c(l, "cancel")}</button></p>
      </div>
    );
  }
  const remaining = remainingOf(inspection.lines, list, row.draft);
  const scale = row.scale;
  const draft = creditDraft(inspection.lines, entered, scale, remaining);
  const tooLong = linesTooLong(draft.lines);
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
          <colgroup><col /><col className="i01-w-9" /><col className="i01-w-17" /><col className="i01-w-24" /></colgroup>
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
                  <td className="cell-num" data-label={c(l, "colRemaining")}><Money l={l} amount={left} currency={row.currency} recorded={false} /></td>
                  <td data-label={c(l, "colEnter")}>
                    <div className="i01-corr-cell">
                      <label className="sr-only" htmlFor={inputId}>{c(l, "colEnter")} <Ltr v={line.index + 1} /></label>
                      <input id={inputId} type="text" dir="ltr" inputMode="decimal" className="live-mono pv-amount" value={entered[line.index] ?? ""} readOnly={!!locked} aria-readonly={locked ? "true" : undefined}
                        aria-invalid={problem ? "true" : undefined} aria-describedby={problem ? inputId + "-error" : undefined} autoComplete="off" spellCheck={false}
                        onChange={(e) => setEntered({ ...entered, [line.index]: e.target.value })} />
                      {!locked && <button type="button" className="i01-text-link" aria-label={c(l, "fullLineLabel", { n: line.index + 1 })} onClick={() => setEntered({ ...entered, [line.index]: left })}>{c(l, "fullLine")}</button>}
                    </div>
                    {problem && <p id={inputId + "-error"} className="service-field-error">{lineProblem(l, problem, { scale, remaining: capText(left, scale, row.currency) })}</p>}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <dl className="i01-sum-list">
        <div className="i01-sum-total"><dt>{c(l, "creditTotal")}</dt><dd>{isZeroDecimal(draft.total) ? <span className="i01-muted">{c(l, "nothingEntered")}</span> : <Money l={l} amount={draft.total} currency={row.currency} recorded={false} />}</dd></div>
        <div><dt>{c(l, "creditAfter")}</dt><dd><Money l={l} amount={after} currency={row.currency} recorded={false} /></dd></div>
      </dl>
      {tried && draft.lines.length === 0 && Object.keys(draft.problems).length === 0 && <p className="service-field-error" role="alert">{c(l, "noLine")}</p>}
      {tooLong && <p className="service-field-error" role="alert" data-i01-error="too-long">{c(l, "tooManyLines")}</p>}
      {!locked ? (
        <div className="live-buttons">
          <Button variant="primary" onClick={proceed}>{c(l, "continue")}</Button>
          <button type="button" className="service-button-link" onClick={onClose}>{c(l, "cancel")}</button>
        </div>
      ) : (
        <>
          <p><button type="button" className="i01-text-link" onClick={() => setOpen({ ...open, locked: null })}>{c(l, "changeLines")}</button></p>
          <CommandPanel l={l} api={api} command="correction.request" target={open.id} proposal={false} action={c(l, "creditAction")} refusalTitle={c(l, "refused")}
            fixed={creditFields(row.draft, inspection.digest, locked.lines)} fields={parts.fields}
            facts={[[c(l, "creditTotal"), <Money l={l} amount={locked.total} currency={row.currency} recorded={false} />], [c(l, "creditAfter"), <Money l={l} amount={after} currency={row.currency} recorded={false} />]] satisfies Fact[]}
            note={<><p>{c(l, "creditPeriod", values)}</p><p>{c(l, "approveNote")}</p></>} describe={parts.describe} final={parts.final}
            onClose={onClose} onDone={() => { onClose(); onDone(c(l, "requested", { id: open.id })); }} />
        </>
      )}
    </div>
  );
}

function ReissueForm(props: LoadedProps & { open: Extract<Open, { kind: "reissue" }>; setOpen: (o: Open) => void; onClose: () => void }) {
  const { l, api, row, inspection, docs, open, setOpen, onClose, onDone, onReload, month } = props;
  const { c, blocker } = useCorrectionCopy();
  const parts = usePanelParts(l, onReload);
  const list = props.read.kind === "loaded" ? props.read.list : null;
  if (!list) return null;
  const known = month?.kind === "loaded" && !month.list.partial ? month.list : null;
  const options = known ? replacementOptions(docs, row, known) : [];
  const chosen = options.find((d) => d.draft === open.chosen);
  const effective = placeOf(list, row.draft)?.doc.effective ?? inspection.total;
  const why = !known ? "replacement_unknown" : options.length === 0 ? "no_replacement" : !chosen ? "choose" : "";
  return (
    <div className="i01-corr-form" data-i01-form="reissue">
      <h4 tabIndex={-1}>{c(l, "reissueAction")}</h4>
      <p className="i01-text">{c(l, "reissueHelp")}</p>
      {why === "replacement_unknown" || why === "no_replacement" ? null : open.locked && chosen ? (
        <p><strong>{c(l, "replacementField")}</strong> <Ltr v={chosen.draft} /> <button type="button" className="i01-text-link" onClick={() => setOpen({ ...open, locked: false })}>{c(l, "changeReplacement")}</button></p>
      ) : (
        <fieldset className="i01-corr-choices">
          <legend>{c(l, "replacementField")}</legend>
          {options.map((d) => (
            <label key={d.draft} className="i01-corr-choice">
              <input type="radio" name="i01-replacement" value={d.draft} checked={open.chosen === d.draft} onChange={() => setOpen({ ...open, chosen: d.draft })} />
              <span className="i01-lines">
                <span><Ltr v={d.draft} /> · <Money l={l} amount={d.total} currency={d.currency} /></span>
                <span className="i01-muted">
                  {d.review_actor && <Filled text={c(l, "approvedBy")} values={{ who: d.review_actor }} />}
                  {d.review_actor && d.submitted_at ? " · " : ""}
                  {d.submitted_at && <Filled text={c(l, "submittedAt")} values={{ at: d.submitted_at.replace("T", " ").replace(/(\.\d+)?Z$/, " UTC") }} />}
                </span>
              </span>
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
        <>
          {why && <p id="i01-reissue-why" className="i01-why i01-text">{why === "choose" ? c(l, "chooseReplacement") : blocker(l, why)}</p>}
          <div className="live-buttons">
            <Button variant="primary" blocked={!!why} reasonId={why ? "i01-reissue-why" : undefined} onClick={() => chosen && setOpen({ ...open, locked: true })}>{c(l, "continue")}</Button>
            <button type="button" className="service-button-link" onClick={onClose}>{c(l, "cancel")}</button>
          </div>
        </>
      ) : chosen ? (
        <CommandPanel l={l} api={api} command="correction.request" target={open.id} proposal={false} action={c(l, "reissueAction")} refusalTitle={c(l, "refused")}
          fixed={reissueFields(row.draft, inspection.digest, chosen)} fields={parts.fields}
          facts={[[c(l, "factReplacement"), <Ltr v={chosen.draft} />], [c(l, "reissueCredit"), <Money l={l} amount={effective} currency={row.currency} />], [c(l, "reissueNew"), <Money l={l} amount={chosen.total} currency={chosen.currency} />]] satisfies Fact[]}
          note={<p>{c(l, "approveNote")}</p>} describe={parts.describe} final={parts.final}
          onClose={onClose} onDone={() => { onClose(); onDone(c(l, "requested", { id: open.id })); }} />
      ) : null}
    </div>
  );
}

function ItemActions(props: LoadedProps & { item: Correction; open: Open; begin: (o: Open, from: string) => void; onClose: () => void; originalApprover: string }) {
  const { l, api, item, open, begin, onClose, onDone, onReload, user, docs, originalApprover } = props;
  const { c, approveBlocked, withdrawOther } = useCorrectionCopy();
  const parts = usePanelParts(l, onReload);
  if (item.state !== "requested") return null;
  const block = approveBlock(item, user, originalApprover, docs);
  const requester = item.requester === user;
  const base = `i01-act-${item.id.replace(/[^A-Za-z0-9-]/g, "-")}`;
  if ((open.kind === "approve" || open.kind === "withdraw") && open.id === item.id) {
    const approve = open.kind === "approve";
    const facts: Fact[] = [[c(l, "factChange"), <Money l={l} amount={item.difference} currency={item.currency} />], [c(l, "factAfter"), <Money l={l} amount={item.target} currency={item.currency} />]];
    if (item.replacement) facts.push([c(l, "factReplacement"), <Ltr v={item.replacement.draft} />], [c(l, "factReplacementTotal"), <Money l={l} amount={item.replacement.total} currency={item.currency} />]);
    return (
      <CommandPanel l={l} api={api} command={approve ? "correction.approve" : "correction.withdraw"} target={item.id} proposal={false} action={c(l, approve ? "approveAction" : "withdrawAction")} refusalTitle={c(l, "refused")}
        fixed={decisionFields(approve, item)} facts={facts}
        note={<p>{c(l, approve ? "approveNote" : "withdrawNote")}</p>} describe={parts.describe} final={parts.final}
        onClose={onClose} onDone={() => { onClose(); onDone(c(l, approve ? "approved" : "withdrawn", { id: item.id })); }} />
    );
  }
  return (
    <div className="i01-corr-item-actions">
      <div className="i01-corr-request">
        <Button id={base + "-approve"} variant="primary" blocked={!!block} reasonId={block ? base + "-approve-why" : undefined} onClick={() => begin({ kind: "approve", id: item.id }, base + "-approve")}>{c(l, "approveAction")}</Button>
        {block && <p id={base + "-approve-why"} className="i01-why i01-text">{approveBlocked(l, block)}</p>}
      </div>
      <div className="i01-corr-request">
        <Button id={base + "-withdraw"} variant="secondary" blocked={!requester} reasonId={!requester ? base + "-withdraw-why" : undefined} onClick={() => begin({ kind: "withdraw", id: item.id }, base + "-withdraw")}>{c(l, "withdrawAction")}</Button>
        {!requester && <p id={base + "-withdraw-why"} className="i01-why i01-text">{withdrawOther(l, item.requester)}</p>}
      </div>
    </div>
  );
}
