import { FilePicker } from "../../../../shared/controls/FilePicker";
import { useContext, useEffect, useRef, useState, type FormEvent, type ReactNode, type RefObject } from "react";
import { AdminError, attempt, type Attempt } from "../../../../service/admin";
import { Summary, type Problems } from "../../../../service/Service";
import { NoticeReset } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { idProblem, rationaleProblem, refusalOf, utf8Bytes, withoutRefusedPrefix } from "../../../../shared/preservation/model";
import { Mono, ReadState, useRead } from "../../../../shared/preservation/parts";
import { sha256Hex, type Refused } from "./api";
import { ic } from "./copy";
import { mib, outcomeCode, refusalFor, totalsProblem } from "./model";
import type { IntakeContext } from "./Screen";
import { Button } from "../../../../shared/controls/Button";
import { Field } from "../../../../shared/controls/Field";
import type { Locale } from "../../../../shared/types";

type Mode = { kind: "upload" } | { kind: "reattach"; artifact: string };
type Spec = { name: string; label: string; required: boolean; check: "id" | "text" | "integer" | "totals"; hint?: string; upload: boolean };

const specs = (l: IntakeContext["l"]): Spec[] => [
  { name: "document", label: ic.document(l), required: true, check: "id", upload: true },
  { name: "revision", label: ic.revision(l), required: true, check: "integer", hint: ic.revisionHint(l), upload: true },
  { name: "sender", label: ic.sender(l), required: true, check: "text", upload: true },
  { name: "recipient", label: ic.recipient(l), required: true, check: "text", upload: true },
  { name: "original_number", label: ic.originalNumber(l), required: true, check: "text", upload: true },
  { name: "stated_totals", label: ic.statedTotals(l), required: true, check: "totals", hint: ic.totalsHint(l), upload: true },
  { name: "collection", label: ic.collectionField(l), required: false, check: "id", hint: ic.collectionHint(l), upload: true },
  { name: "source_version", label: ic.sourceVersion(l), required: true, check: "id", upload: false },
  { name: "mapping_target", label: ic.mappingTarget(l), required: true, check: "id", upload: false },
  { name: "mapping_revision", label: ic.mappingRevision(l), required: true, check: "integer", upload: false },
  { name: "cost_field", label: ic.costField(l), required: true, check: "id", upload: false },
  { name: "currency_field", label: ic.currencyField(l), required: true, check: "id", upload: false },
  { name: "key_field", label: ic.keyField(l), required: false, check: "id", hint: ic.keyHint(l), upload: false },
];

type Message = { text: string; reasons?: Refused; alert: boolean };

export function UploadPanel({ ctx, mode, onClose, onSending }: { ctx: IntakeContext; mode: Mode; onClose: () => void; onSending?: (busy: boolean) => void }) {
  const { l, api, reads, subject, onDone, onSignOut, revision } = ctx;
  const limits = useRead(reads.refusals, "limits");
  const fields = specs(l).filter((s) => mode.kind === "upload" || !s.upload);
  const id = mode.kind === "upload" ? "ik-upload" : "ik-reattach";
  const [draft, setDraft] = useState<Record<string, string>>({ rationale: "" });
  const [file, setFile] = useState<File | null>(null);
  const [digest, setDigest] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [summaryKey, setSummaryKey] = useState(0);
  const [step, setStep] = useState<"edit" | "confirm">("edit");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<Message | null>(null);
  const tried = useRef<Attempt | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const messageRef = useRef<HTMLDivElement>(null);
  const live = useRef(true);
  const resetNotice = useContext(NoticeReset);
  useEffect(() => { live.current = true; resetNotice(); return () => { live.current = false; }; }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { heading.current?.focus(); }, [step]);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);

  const maxBytes = limits.read.state === "ready" ? limits.read.data.max_bytes : 0;
  const set = (name: string, v: string) => {
    setDraft((d) => ({ ...d, [name]: v }));
    setErrors((e) => { const next = { ...e }; delete next[name]; return next; });
    tried.current = null;
    setMessage(null);
  };

  const problemOf = (s: Spec, v: string): string => {
    const t = v.trim();
    if (!t) return s.required ? pc.field.missing(l) : "";
    if (s.check === "id") return idProblem(t) ? pc.field.invalid(l) : "";
    if (s.check === "integer") return /^[1-9]\d{0,9}$/.test(t) ? "" : ic.revisionHint(l);
    if (s.check === "totals") return totalsProblem(t) ? ic.totalsInvalid(l) : "";
    return utf8Bytes(t) > 256 ? pc.field.rationaleLong(l) : "";
  };

  const review = async (e: FormEvent) => {
    e.preventDefault();
    const found: Record<string, string> = {};
    if (!file) found.file = ic.fileMissing(l);
    else if (maxBytes > 0 && file.size > maxBytes) found.file = ic.fileTooLarge(l, mib(maxBytes));
    for (const s of fields) {
      const p = problemOf(s, draft[s.name] ?? "");
      if (p) found[s.name] = p;
    }
    const r = rationaleProblem(draft.rationale ?? "");
    if (r) found.rationale = r === "missing" ? pc.field.rationaleMissing(l) : pc.field.rationaleLong(l);
    setErrors(found);
    if (Object.keys(found).length > 0) { setSummaryKey((n) => n + 1); return; }
    setDigest(file ? await sha256Hex(file) : "");
    if (live.current) { setMessage(null); setStep("confirm"); }
  };

  const values = (): Record<string, string> => {
    const out: Record<string, string> = {};
    if (subject) out.provider = subject.provider;
    if (mode.kind === "upload" && subject) { out.scope = subject.scope; out.period = subject.period; }
    for (const s of fields) { const v = (draft[s.name] ?? "").trim(); if (v) out[s.name] = v; }
    return out;
  };

  const send = async () => {
    if (busy || !file) return;
    setBusy(true);
    onSending?.(true);
    setMessage(null);
    try {
      let expected: string;
      try { expected = await revision(); } catch { if (live.current) setMessage({ text: pc.revisionFailed(l), alert: true }); return; }
      const request = tried.current ?? attempt();
      tried.current = request;
      const path = mode.kind === "upload" ? "/intake/uploads" : `/intake/artifacts/${encodeURIComponent(mode.artifact)}/reattach`;
      const out = await api.upload(path, values(), file, expected, draft.rationale.trim(), request);
      if (!live.current) return;
      tried.current = null;
      onClose();
      if (mode.kind === "reattach") { onDone(ic.reattached(l, mode.artifact)); return; }
      const gaps = (out.fields.gaps ?? "").split(",").filter(Boolean).map((g) => ic.reason(l, g));
      onDone(ic.uploaded(l, ic.state(l, out.fields.state ?? ""), out.fields.rows ?? "0") + (gaps.length ? " " + ic.gaps(l) + ": " + gaps.join("; ") : ""));
    } catch (err) {
      if (!live.current) return;
      tried.current = null;
      resetNotice();
      const e = err instanceof AdminError ? err : new AdminError("unavailable");
      if (e.failure === "unauthenticated") { onSignOut(); return; }
      if (e.code === "body_too_large") { setMessage({ text: ic.outcome(l, "too_large"), alert: true }); return; }
      const code = outcomeCode(mode.kind === "upload" ? "intake.source_upload" : "intake.source_reattach", e);
      if (code === "upload") {
        const kept = await reads.refusals().then((r) => refusalFor(r.refusals, digest), () => null);
        if (live.current) setMessage({ text: ic.outcome(l, "upload") + (kept ? "" : " " + ic.refusalNotFound(l)), reasons: kept ?? undefined, alert: true });
        return;
      }
      if (!code && e.failure === "invalid" && e.fields.length === 0) { setMessage({ text: ic.outcome(l, "mapping"), alert: true }); return; }
      setMessage({ text: (code && ic.outcome(l, code)) || pc.refusal(l, refusalOf(e.failure)), alert: true });
    } finally {
      if (live.current) {
        setBusy(false);
        onSending?.(false);
      }
    }
  };

  const problems: Problems = [
    ...(errors.file ? [{ field: id + "-file", message: errors.file }] : []),
    ...fields.filter((s) => errors[s.name]).map((s) => ({ field: id + "-" + s.name, message: errors[s.name] })),
    ...(errors.rationale ? [{ field: id + "-rationale", message: errors.rationale }] : []),
  ];
  const action = mode.kind === "upload" ? ic.uploadAction(l) : ic.reattach(l);
  const shown = values();

  return (
    <div className="pv-panel ik-upload" data-command={mode.kind === "upload" ? "intake.source_upload" : "intake.source_reattach"}>
      <h4 ref={heading} tabIndex={-1} className="pv-panel-title">{step === "edit" ? (mode.kind === "upload" ? ic.upload(l) : ic.reattach(l)) : message?.alert ? action : pc.confirmTitle(l, action)}</h4>
      <ReadState l={l} title={ic.upload(l)} read={limits.read} onRetry={limits.reload}>
        {(lim) => (
          <div className={lim.scanning ? "live-note-rule" : "live-error ik-no-scanner"} role={lim.scanning ? undefined : "alert"}>
            <p>{lim.scanning ? ic.syntheticScanner(l) : ic.noScanner(l)}</p>
          </div>
        )}
      </ReadState>
      <p className="pv-note">{mode.kind === "upload" ? ic.uploadLead(l) : ic.reattachNote(l)} {ic.stepUp(l)}</p>
      {message && (
        <RefusalBox l={l} boxRef={messageRef} text={message.text}>{message.reasons && <RefusedFacts l={l} r={message.reasons} />}</RefusalBox>
      )}
      {step === "edit" ? (
        <form className="pv-form ik-form" noValidate onSubmit={(e) => void review(e)} aria-busy={busy || undefined}>
          {problems.length > 0 && <Summary locale={l} title={pc.check(l)} problems={problems} focusKey={summaryKey} />}
          <div className="service-field">
            <label htmlFor={id + "-file"}>{ic.file(l)}</label>
            {errors.file && <p className="service-field-error" id={id + "-file-error"}>{errors.file}</p>}
            <FilePicker locale={l} filename={file?.name ?? ""} id={id + "-file"}  aria-invalid={!!errors.file || undefined} aria-describedby={id + "-file-hint"}
              onChange={(e) => { setFile(e.target.files?.[0] ?? null); set("file", ""); }} />
            <p className="service-hint" id={id + "-file-hint"}>{ic.fileHint(l, mib(maxBytes || 64 * 1024 * 1024))}</p>
          </div>
          <div className="ik-field-grid">
            {fields.filter((s) => s.upload).map((s) => <Input key={s.name} l={l} id={id + "-" + s.name} s={s} value={draft[s.name] ?? ""} error={errors[s.name] ?? ""} set={(v) => set(s.name, v)} />)}
          </div>
          <h5 className="ik-group">{ic.mapping(l)}</h5>
          <p className="pv-note">{ic.mappingLead(l)}</p>
          <div className="ik-field-grid">
            {fields.filter((s) => !s.upload).map((s) => <Input key={s.name} l={l} id={id + "-" + s.name} s={s} value={draft[s.name] ?? ""} error={errors[s.name] ?? ""} set={(v) => set(s.name, v)} />)}
          </div>
          <div className="service-field">
            <label htmlFor={id + "-rationale"}>{pc.field.rationale(l)}</label>
            {errors.rationale && <p className="service-field-error" id={id + "-rationale-error"}>{errors.rationale}</p>}
            <textarea id={id + "-rationale"} rows={2} value={draft.rationale} aria-invalid={!!errors.rationale || undefined} aria-describedby={id + "-rationale-hint"}
              onChange={(e) => set("rationale", e.target.value)} />
            <p className="service-hint" id={id + "-rationale-hint"}>{pc.field.rationaleHint(l, utf8Bytes(draft.rationale.trim()))}</p>
          </div>
          <div className="live-buttons">
            <Button type="submit">{pc.review(l)}</Button>
            <Button onClick={onClose}>{pc.cancel(l)}</Button>
          </div>
        </form>
      ) : message?.alert ? (
        <div className="live-buttons pv-refused-actions">
          <Button onClick={() => setStep("edit")}>{pc.back(l)}</Button>
          <Button onClick={onClose}>{pc.cancel(l)}</Button>
        </div>
      ) : (
        <div className="pv-confirm" aria-busy={busy || undefined}>
          <dl className="pv-facts">
            <div><dt>{ic.file(l)}</dt><dd><bdi dir="ltr" className="live-mono">{file?.name}</bdi></dd></div>
            <div><dt>{ic.colSize(l)}</dt><dd><bdi dir="ltr">{file?.size}</bdi></dd></div>
            <div className="pv-span"><dt>{ic.digestLocal(l)}</dt><dd><details className="audit-fold"><summary>{l==="ko"?"파일 식별값 보기":l==="ar"?"عرض بصمة الملف":"Show file fingerprint"}</summary><span className="ik-digest"><Mono v={digest} /></span></details></dd></div>
            {mode.kind === "reattach" && <div><dt>{ic.colFile(l)}</dt><dd><Mono v={mode.artifact} /></dd></div>}
            {Object.entries(shown).map(([name, v]) => (
              <div key={name}><dt>{name === "provider" ? ic.provider(l) : name === "scope" ? ic.scope(l) : name === "period" ? ic.period(l) : fields.find((s) => s.name === name)?.label}</dt><dd><bdi dir="ltr" className="live-mono">{v}</bdi></dd></div>
            ))}
            <div className="pv-span"><dt>{pc.field.rationale(l)}</dt><dd className="pv-free">{draft.rationale.trim()}</dd></div>
          </dl>
          <div className="live-buttons">
            <Button variant="primary" busy={busy} onClick={() => void send()}>{busy ? pc.sending(l) : action}</Button>
            <Button blocked={busy} onClick={() => setStep("edit")}>{pc.back(l)}</Button>
            <Button blocked={busy} onClick={onClose}>{pc.cancel(l)}</Button>
          </div>
        </div>
      )}
    </div>
  );
}

function Input({ l, id, s, value, error, set }: { l: Locale; id: string; s: Spec; value: string; error: string; set: (v: string) => void }) {
  return (
    <Field l={l} id={id} label={s.label} hint={s.hint || undefined} error={error || undefined}>
      {(control) => (
        <input {...control} type="text" dir={s.check === "text" ? undefined : "ltr"} inputMode={s.check === "integer" ? "numeric" : undefined} value={value} autoComplete="off" spellCheck={false}
          onChange={(e) => set(e.target.value)} />
      )}
    </Field>
  );
}

export function RefusalBox({ l, boxRef, text, children }: { l: IntakeContext["l"]; boxRef: RefObject<HTMLDivElement | null>; text: string; children?: ReactNode }) {
  return (
    <div ref={boxRef} tabIndex={-1} className="service-summary pv-refusal" role="alert">
      <h5 className="pv-refusal-title">{ic.refusedTitle(l)}</h5>
      <p>{withoutRefusedPrefix(text)}</p>
      {children}
    </div>
  );
}

export function RefusedFacts({ l, r }: { l: IntakeContext["l"]; r: Refused }) {
  return (
    <dl className="pv-facts ik-refused">
      <div className="pv-span"><dt>{ic.colDigest(l)}</dt><dd><details className="audit-fold"><summary>{l==="ko"?"파일 식별값 보기":l==="ar"?"عرض بصمة الملف":"Show file fingerprint"}</summary><span className="ik-digest"><Mono v={r.digest} /></span></details></dd></div>
      <div><dt>{ic.colFormat(l)}</dt><dd><Mono v={r.format} /></dd></div>
      <div><dt>{ic.colSize(l)}</dt><dd><bdi dir="ltr">{r.size}</bdi></dd></div>
      <div className="pv-span"><dt>{ic.colReasons(l)}</dt><dd><Reasons l={l} codes={r.reasons} /></dd></div>
    </dl>
  );
}

export function Reasons({ l, codes }: { l: IntakeContext["l"]; codes: string[] }) {
  if (codes.length === 0) return <>{pc.none(l)}</>;
  return <ul className="ik-reasons">{codes.map((c) => <li key={c}>{ic.reason(l, c)} <Mono v={c} /></li>)}</ul>;
}
