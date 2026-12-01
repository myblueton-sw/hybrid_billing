import { useContext, useEffect, useRef, useState, type FormEvent } from "react";
import { AdminError, attempt, type Attempt } from "../../../../service/admin";
import { Summary, type Problems } from "../../../../service/Service";
import { NoticeReset } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { idProblem, rationaleProblem, refusalOf, utf8Bytes } from "../../../../shared/preservation/model";
import { Mono, ReadState, Stamp, useRead } from "../../../../shared/preservation/parts";
import type { ArtifactRow, Sheet } from "./api";
import { ic } from "./copy";
import { entriesOf, entryProblems, fileActions, outcomeCode, verifyAttemptLimit, type Entry } from "./model";
import { Checks, intakeTarget, SubjectCell } from "./Files";
import { RefusalBox } from "./Upload";
import type { IntakeContext } from "./Screen";

const failedHere = new Map<string, number>();

export function Extractions({ ctx }: { ctx: IntakeContext }) {
  const { l, reads, generation, subject } = ctx;
  const got = useRead(() => reads.artifacts(subject, 0, 100), `extractions${generation}:${subject ? [subject.provider, subject.scope, subject.period].join("|") : "*"}`);
  const [open, setOpen] = useState("");
  return (
    <section className="pv-section" aria-labelledby="ik-extractions">
      <h3 id="ik-extractions" tabIndex={-1}>{ic.extractions(l)}</h3>
      <p className="pv-note">{ic.extractionsLead(l)}</p>
      <ReadState l={l} title={ic.extractions(l)} read={got.read} onRetry={got.reload}>
        {(data) => {
          const rows = data.rows.filter((a) => a.role === "derived");
          return rows.length === 0 ? <p className="pv-empty">{ic.noExtractions(l)}</p> : (
            <div className="live-table pv-table-wrap">
              <table className="pv-table ik-table">
                <caption className="visually-hidden">{ic.extractions(l)}</caption>
                <thead><tr><th scope="col">{ic.extraction(l)}</th><th scope="col">{ic.original(l)}</th><th scope="col">{ic.colState(l)}</th><th scope="col">{ic.colChecks(l)}</th><th scope="col">{ic.colAction(l)}</th></tr></thead>
                <tbody>
                  {rows.map((a) => <ExtractionLine key={a.id} ctx={ctx} a={a} open={open === a.id} onOpen={() => setOpen(open === a.id ? "" : a.id)} onClose={() => setOpen("")} />)}
                </tbody>
              </table>
            </div>
          );
        }}
      </ReadState>
    </section>
  );
}

function ExtractionLine({ ctx, a, open, onOpen, onClose }: { ctx: IntakeContext; a: ArtifactRow; open: boolean; onOpen: () => void; onClose: () => void }) {
  const { l } = ctx;
  const can = fileActions(a);
  return (
    <>
      <tr>
        <td className="pv-first"><Mono v={a.id} /><span className="pv-sub"><Mono v={a.method} /></span><span className="pv-sub"><SubjectCell a={a} /></span>
          {a.method.startsWith("synthetic") && <span className="pv-sub">{ic.synthetic(l)}</span>}</td>
        <td data-label={ic.original(l)}><Mono v={a.original} /></td>
        <td data-label={ic.colState(l)}><span className="live-strong">{a.verified ? ic.verified(l) : ic.notVerified(l)}</span><span className="pv-sub">{ic.state(l, a.state)} · <Stamp l={l} at={a.registered} /></span></td>
        <td data-label={ic.colChecks(l)}><Checks l={l} a={a} /></td>
        <td data-label={ic.colAction(l)}>{can.verify ? <button type="button" className="live-secondary" aria-expanded={open} onClick={onOpen}>{ic.verify(l)}</button> : "—"}</td>
      </tr>
      {open && <tr className="pv-follow"><td colSpan={5}><BlindSheet ctx={ctx} artifact={a.id} onClose={onClose} /></td></tr>}
    </>
  );
}

function BlindSheet({ ctx, artifact, onClose }: { ctx: IntakeContext; artifact: string; onClose: () => void }) {
  const { l, reads } = ctx;
  const got = useRead(() => reads.sheet(artifact), "sheet:" + artifact);
  return (
    <div className="pv-panel ik-sheet" data-command="intake.extraction_verify">
      <ReadState l={l} title={ic.sheet(l)} read={got.read} onRetry={got.reload}>
        {(sheet) => <SheetForm ctx={ctx} sheet={sheet} onClose={onClose} />}
      </ReadState>
    </div>
  );
}

function SheetForm({ ctx, sheet, onClose }: { ctx: IntakeContext; sheet: Sheet; onClose: () => void }) {
  const { l, api, onDone, onSignOut, revision } = ctx;
  const id = "ik-sheet";
  const [entered, setEntered] = useState<Record<string, Entry>>({});
  const [evidence, setEvidence] = useState("");
  const [rationale, setRationale] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [summaryKey, setSummaryKey] = useState(0);
  const [step, setStep] = useState<"edit" | "confirm">("edit");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [failed, setFailed] = useState(failedHere.get(sheet.artifact) ?? 0);
  const tried = useRef<Attempt | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const messageRef = useRef<HTMLDivElement>(null);
  const live = useRef(true);
  const resetNotice = useContext(NoticeReset);
  useEffect(() => { live.current = true; resetNotice(); return () => { live.current = false; }; }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { heading.current?.focus(); }, [step]);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);

  const change = (key: string, field: keyof Entry, v: string) => {
    setEntered((e) => ({ ...e, [key]: { ...(e[key] ?? { amount: "", currency: "" }), [field]: v } }));
    setErrors((e) => { const next = { ...e }; delete next[key + ":" + field]; return next; });
    tried.current = null;
    setMessage("");
  };

  const review = (e: FormEvent) => {
    e.preventDefault();
    const found: Record<string, string> = {};
    for (const p of entryProblems(sheet.rows, entered)) found[p.key + ":" + p.field] = p.field === "amount" ? ic.amountInvalid(l) : ic.currencyInvalid(l);
    const ev = idProblem(evidence);
    if (ev) found.evidence = ev === "missing" ? pc.field.missing(l) : pc.field.invalid(l);
    const r = rationaleProblem(rationale);
    if (r) found.rationale = r === "missing" ? pc.field.rationaleMissing(l) : pc.field.rationaleLong(l);
    setErrors(found);
    if (Object.keys(found).length > 0) { setSummaryKey((n) => n + 1); return; }
    setMessage("");
    setStep("confirm");
  };

  const send = async () => {
    if (busy) return;
    setBusy(true);
    setMessage("");
    try {
      let expected: string;
      try { expected = await revision(); } catch { if (live.current) setMessage(pc.revisionFailed(l)); return; }
      const request = tried.current ?? attempt();
      tried.current = request;
      const out = await api.command("intake.extraction_verify", intakeTarget.artifact(sheet.artifact), expected, rationale.trim(), { evidence: evidence.trim(), entries: entriesOf(sheet.rows, entered) }, request);
      if (!live.current) return;
      tried.current = null;
      onClose();
      onDone(ic.verifiedDone(l, out.fields.records ?? ""));
    } catch (err) {
      if (!live.current) return;
      tried.current = null;
      resetNotice();
      const e = err instanceof AdminError ? err : new AdminError("unavailable");
      if (e.failure === "unauthenticated") { onSignOut(); return; }
      const code = outcomeCode("intake.extraction_verify", e);
      if (code === "verify_stage") {
        const n = (failedHere.get(sheet.artifact) ?? 0) + 1;
        failedHere.set(sheet.artifact, n);
        setFailed(n);
      }
      setMessage((code && ic.outcome(l, code)) || pc.refusal(l, refusalOf(e.failure)));
    } finally {
      if (live.current) setBusy(false);
    }
  };

  const problems: Problems = [
    ...sheet.rows.flatMap((row) => (["amount", "currency"] as const).filter((f) => errors[row.key + ":" + f]).map((f) => ({ field: `${id}-${f}-${row.key}`, message: errors[row.key + ":" + f] }))),
    ...(errors.evidence ? [{ field: id + "-evidence", message: errors.evidence }] : []),
    ...(errors.rationale ? [{ field: id + "-rationale", message: errors.rationale }] : []),
  ];

  return (
    <>
      <h4 ref={heading} tabIndex={-1} className="pv-panel-title">{step === "edit" ? ic.sheet(l) : message ? ic.verify(l) : pc.confirmTitle(l, ic.verify(l))}</h4>
      <p className="pv-note">{ic.sheetLead(l)}</p>
      <dl className="pv-facts ik-facts">
        <div><dt>{ic.extraction(l)}</dt><dd><Mono v={sheet.artifact} /></dd></div>
        <div><dt>{ic.original(l)}</dt><dd><Mono v={sheet.original} /></dd></div>
        <div><dt>{ic.method(l)}</dt><dd><Mono v={sheet.method} /></dd></div>
      </dl>
      <div className={failed >= verifyAttemptLimit ? "live-error" : "live-note-rule"} role="status" data-attempts={failed}>
        <p>{ic.attempts(l, failed)}</p>
        <p className="pv-sub">{ic.attemptsServer(l)}</p>
      </div>
      {message && <RefusalBox l={l} boxRef={messageRef} text={message} />}
      {step === "edit" ? (
        <form className="pv-form ik-form" noValidate onSubmit={review} aria-busy={busy || undefined}>
          {problems.length > 0 && <Summary locale={l} title={pc.check(l)} problems={problems} focusKey={summaryKey} />}
          <div className="live-table pv-table-wrap">
            <table className="pv-table ik-sheet-table">
              <caption className="visually-hidden">{ic.sheet(l)}</caption>
              <thead><tr><th scope="col">{ic.colKey(l)}</th><th scope="col">{ic.colLocator(l)}</th><th scope="col">{ic.colAmount(l)}</th><th scope="col">{ic.colCurrency(l)}</th></tr></thead>
              <tbody>
                {sheet.rows.map((row) => (
                  <tr key={row.key}>
                    <td className="pv-first"><Mono v={row.key} /></td>
                    <td data-label={ic.colLocator(l)}><Mono v={row.locator} /></td>
                    {(["amount", "currency"] as const).map((f) => {
                      const fid = `${id}-${f}-${row.key}`;
                      const err = errors[row.key + ":" + f];
                      return (
                        <td key={f} data-label={f === "amount" ? ic.colAmount(l) : ic.colCurrency(l)}>
                          {err && <p className="service-field-error" id={fid + "-error"}>{err}</p>}
                          <input id={fid} dir="ltr" inputMode={f === "amount" ? "decimal" : undefined} autoComplete="off" spellCheck={false} className={f === "currency" ? "ik-currency" : "ik-amount"}
                            aria-label={f === "amount" ? ic.amountFor(l, row.key) : ic.currencyFor(l, row.key)} aria-invalid={!!err || undefined} aria-describedby={err ? fid + "-error" : undefined}
                            value={entered[row.key]?.[f] ?? ""} onChange={(e) => change(row.key, f, e.target.value)} />
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="service-field">
            <label htmlFor={id + "-evidence"}>{ic.evidence(l)}</label>
            {errors.evidence && <p className="service-field-error" id={id + "-evidence-error"}>{errors.evidence}</p>}
            <input id={id + "-evidence"} dir="ltr" autoComplete="off" spellCheck={false} value={evidence} aria-invalid={!!errors.evidence || undefined} aria-describedby={id + "-evidence-hint"}
              onChange={(e) => { setEvidence(e.target.value); tried.current = null; }} />
            <p className="service-hint" id={id + "-evidence-hint"}>{ic.evidenceHint(l)} {pc.field.idHint(l)}</p>
          </div>
          <div className="service-field">
            <label htmlFor={id + "-rationale"}>{pc.field.rationale(l)}</label>
            {errors.rationale && <p className="service-field-error" id={id + "-rationale-error"}>{errors.rationale}</p>}
            <textarea id={id + "-rationale"} rows={2} value={rationale} aria-invalid={!!errors.rationale || undefined} aria-describedby={id + "-rationale-hint"}
              onChange={(e) => { setRationale(e.target.value); tried.current = null; }} />
            <p className="service-hint" id={id + "-rationale-hint"}>{pc.field.rationaleHint(l, utf8Bytes(rationale.trim()))}</p>
          </div>
          <div className="live-buttons">
            <button type="submit" className="live-secondary">{pc.review(l)}</button>
            <button type="button" className="service-button-link" onClick={onClose}>{pc.cancel(l)}</button>
          </div>
        </form>
      ) : message ? (
        <div className="live-buttons pv-refused-actions">
          <button type="button" className="live-secondary" onClick={() => setStep("edit")}>{pc.back(l)}</button>
          <button type="button" className="service-button-link" onClick={onClose}>{pc.cancel(l)}</button>
        </div>
      ) : (
        <div className="pv-confirm" aria-busy={busy || undefined}>
          <div className="live-table pv-table-wrap">
            <table className="pv-table">
              <caption className="visually-hidden">{ic.sheetFacts(l)}</caption>
              <thead><tr><th scope="col">{ic.colKey(l)}</th><th scope="col">{ic.colLocator(l)}</th><th scope="col" className="pv-num">{ic.colAmount(l)}</th><th scope="col">{ic.colCurrency(l)}</th></tr></thead>
              <tbody>
                {sheet.rows.map((row) => (
                  <tr key={row.key}>
                    <td className="pv-first"><Mono v={row.key} /></td>
                    <td data-label={ic.colLocator(l)}><Mono v={row.locator} /></td>
                    <td data-label={ic.colAmount(l)} className="pv-num"><Mono v={entered[row.key]?.amount.trim() ?? ""} /></td>
                    <td data-label={ic.colCurrency(l)}><Mono v={entered[row.key]?.currency.trim() ?? ""} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <dl className="pv-facts">
            <div><dt>{ic.evidence(l)}</dt><dd><Mono v={evidence.trim()} /></dd></div>
            <div className="pv-span"><dt>{pc.field.rationale(l)}</dt><dd className="pv-free">{rationale.trim()}</dd></div>
          </dl>
          <div className="live-buttons">
            <button type="button" className="live-primary" disabled={busy} onClick={() => void send()}>{busy ? pc.sending(l) : ic.verify(l)}</button>
            <button type="button" className="live-secondary" disabled={busy} onClick={() => setStep("edit")}>{pc.back(l)}</button>
            <button type="button" className="service-button-link" disabled={busy} onClick={onClose}>{pc.cancel(l)}</button>
          </div>
        </div>
      )}
    </>
  );
}
