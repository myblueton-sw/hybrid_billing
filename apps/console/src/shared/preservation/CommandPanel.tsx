import { createContext, useContext, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../types";
import { AdminError, attempt, type AdminClient, type Attempt, type CommandId, type Outcome } from "../../service/admin";
import { Summary, type Problems } from "../../service/Service";
import { pc, rationaleLabelOf } from "./copy";
import { ConfirmButtons } from "./parts";
import { destructive, noticeAfter, idProblem, mutating, rationaleProblem, refusalOf, twoPerson, untilProblem, untilValue, utf8Bytes, withoutRefusedPrefix } from "./model";

export type FieldSpec = {
  name: string;
  label: string;
  kind: "id" | "text" | "select" | "datetime";
  required?: boolean;
  when?: { field: string; value: string };
  options?: { value: string; label: string }[];
  hint?: string;
  width?: "short";
  format?: "amount";
};

export type Fact = [string, ReactNode];

type Props = {
  l: Locale;
  api: AdminClient;
  command: CommandId;
  target: string;
  expected?: () => Promise<string>;
  fixed?: Record<string, string>;
  proposal?: boolean;
  describe?: (err: unknown) => ReactNode;
  refusalTitle?: string;
  final?: (err: unknown) => boolean;
  action: string;
  fields?: FieldSpec[];
  facts?: Fact[];
  note?: ReactNode;
  overview?: ReactNode;
  approving?: boolean;
  rationaleLabel?: string;
  onDone: (out: Outcome, openNote?: string) => void;
  onClose: () => void;
  onSignedOut?: () => void;
  initial?: Record<string, string>;
  fieldError?: (err: unknown) => [string, string] | null;
  check?: (name: string, value: string) => string;
};

type Draft = Record<string, string>;

export const NoticeReset = createContext<() => void>(() => undefined);

export function useNotice(): [string, (text: string) => void, () => void] {
  const [notice, setNotice] = useState("");
  return [notice, (text) => setNotice((n) => noticeAfter(n, { kind: "done", text })), () => setNotice((n) => noticeAfter(n, { kind: "refused" }))];
}

function fieldProblem(l: Locale, f: FieldSpec, v: string): string {
  if (f.kind === "datetime") {
    const p = untilProblem(v, new Date());
    return p === "missing" ? pc.field.missing(l) : p === "past" ? pc.field.past(l) : p === "invalid" ? pc.field.invalid(l) : "";
  }
  if (f.kind === "select") return f.required !== false && !v ? pc.field.missing(l) : "";
  if (f.kind === "text") return f.required !== false && !v.trim() ? pc.field.missing(l) : "";
  const p = idProblem(v, f.required !== false);
  return p === "missing" ? pc.field.missing(l) : p === "invalid" ? pc.field.invalid(l) : "";
}

function valuesOf(fields: FieldSpec[], draft: Draft): Record<string, string> {
  const out: Record<string, string> = {};
  for (const f of fields) {
    const v = f.kind === "datetime" ? untilValue(draft[f.name] ?? "") : (draft[f.name] ?? "").trim();
    if (v) out[f.name] = v;
  }
  return out;
}

export function CommandPanel({ l, api, command, target, expected: revisionOf, fixed, proposal: twoPersonCommand, describe, refusalTitle, final, action, fields: specs = [], facts = [], note, overview, approving = false, rationaleLabel, onDone, onClose, onSignedOut, initial, fieldError, check }: Props) {
  const id = "pv-" + command.replace(/^[a-z_]+\./, "") + "-" + target.replace(/[^A-Za-z0-9-]/g, "");
  const [draft, setDraft] = useState<Draft>({ ...initial, rationale: command === "adjustment.add" || command === "adjustment.open" ? initial?.rationale ?? "" : "" });
  const fields = specs.filter(f => !f.when || draft[f.when.field] === f.when.value);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [summaryKey, setSummaryKey] = useState(0);
  const [step, setStep] = useState<"edit" | "confirm">("edit");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ text: ReactNode; alert: boolean } | null>(null);
  const [closed, setClosed] = useState(false);
  const tried = useRef<Attempt | null>(null);
  const sending = useRef(false);
  const live = useRef(true);
  const heading = useRef<HTMLHeadingElement>(null);
  const messageRef = useRef<HTMLDivElement>(null);

  const resetNotice = useContext(NoticeReset);
  const reason = rationaleLabelOf(l, rationaleLabel);
  useEffect(() => { live.current = true; resetNotice(); return () => { live.current = false; }; }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { heading.current?.focus(); }, [step]);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);

  const set = (name: string, v: string) => {
    setDraft((d) => {
      const next = { ...d, [name]: v };
      for (const f of specs) if (f.when?.field === name && f.when.value !== v) delete next[f.name];
      return next;
    });
    setErrors((e) => { const next = { ...e }; delete next[name]; for (const f of specs) if (f.when?.field === name) delete next[f.name]; return next; });
    tried.current = null;
    setMessage(null);
  };

  const review = (e: FormEvent) => {
    e.preventDefault();
    const found: Record<string, string> = {};
    for (const f of fields) {
      const p = fieldProblem(l, f, draft[f.name] ?? "") || check?.(f.name, draft[f.name] ?? "") || "";
      if (p) found[f.name] = p;
    }
    const r = rationaleProblem(draft.rationale ?? "");
    if (r) found.rationale = r === "missing" ? pc.field.rationaleMissing(l) : pc.field.rationaleLong(l);
    setErrors(found);
    if (Object.keys(found).length > 0) { setSummaryKey((n) => n + 1); return; }
    setMessage(null);
    setStep("confirm");
  };

  const send = async () => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setMessage(null);
    try {
      let expected = "";
      if (mutating(command)) {
        try {
          expected = revisionOf ? await revisionOf() : (await api.retention()).revision;
        } catch {
          if (live.current) setMessage({ text: pc.revisionFailed(l), alert: true });
          return;
        }
        if (!expected) { if (live.current) setMessage({ text: pc.revisionFailed(l), alert: true }); return; }
      }
      const request = tried.current ?? attempt();
      tried.current = request;
      const out = await api.command(command, target, expected, draft.rationale.trim(), { ...valuesOf(fields, draft), ...fixed }, mutating(command) ? request : { request: request.request, key: "" });
      if (!live.current) return;
      tried.current = null;
      if (command === "adjustment.open") onDone(out, draft.rationale.trim());
      else onDone(out);
    } catch (err) {
      if (!live.current) return;
      const failure = err instanceof AdminError ? err.failure : "unavailable";
      const kind = refusalOf(failure);
      if (kind !== "other") tried.current = null;
      resetNotice();
      if (kind === "unauthenticated" && onSignedOut) { onSignedOut(); return; }
      const named = err instanceof AdminError ? err.fields.filter((f) => fields.some((x) => x.name === f) || f === "rationale") : [];
      const placed = fieldError?.(err);
      if (placed && fields.some((x) => x.name === placed[0])) {
        setErrors({ [placed[0]]: placed[1] });
        setStep("edit");
        setSummaryKey((n) => n + 1);
        return;
      }
      if (kind === "invalid" && named.length > 0) {
        setErrors(Object.fromEntries(named.map((f) => [f, f === "rationale" ? pc.field.rationaleLong(l) : pc.field.invalid(l)])));
        setStep("edit");
        setSummaryKey((n) => n + 1);
        return;
      }
      if (final?.(err)) setClosed(true);
      setMessage({ text: describe?.(err) || pc.refusal(l, kind), alert: kind !== "conflict" });
    } finally {
      sending.current = false;
      if (live.current) setBusy(false);
    }
  };

  const problems: Problems = [...fields.filter((f) => errors[f.name]).map((f) => ({ field: id + "-" + f.name, message: errors[f.name] })),
    ...(errors.rationale ? [{ field: id + "-rationale", message: errors.rationale }] : [])];
  const shown = valuesOf(fields, draft);
  const proposal = twoPersonCommand ?? twoPerson.has(command);
  const refused = !!message && message.alert && !!refusalTitle && step === "confirm";

  return (
    <div className="pv-panel" data-command={command}>
      <h4 ref={heading} tabIndex={-1} className="pv-panel-title">{step === "edit" || refused ? action : pc.confirmTitle(l, action)}</h4>
      {overview}
      {message && (
        <div ref={messageRef} tabIndex={-1} className={message.alert && refusalTitle ? "service-summary pv-refusal" : message.alert ? "live-error" : "live-note-rule"} role={message.alert ? "alert" : "status"}>
          {message.alert && refusalTitle && <h5 className="pv-refusal-title">{refusalTitle}</h5>}
          {typeof message.text === "string" ? <p>{refusalTitle ? withoutRefusedPrefix(message.text) : message.text}</p> : message.text}
        </div>
      )}
      {step === "edit" ? (
        <form className="pv-form" noValidate onSubmit={review} aria-busy={busy || undefined}>
          {problems.length > 0 && <Summary locale={l} title={pc.check(l)} problems={problems} focusKey={summaryKey} />}
          {fields.map((f) => <Field key={f.name} l={l} id={id + "-" + f.name} f={f} value={draft[f.name] ?? ""} error={errors[f.name] ?? ""} set={(v) => set(f.name, v)} />)}
          <div className="service-field">
            <label htmlFor={id + "-rationale"}>{reason}</label>
            {errors.rationale && <p className="service-field-error" id={id + "-rationale-error"}>{errors.rationale}</p>}
            <textarea id={id + "-rationale"} rows={3} value={draft.rationale} aria-invalid={!!errors.rationale || undefined}
              aria-describedby={[id + "-rationale-hint", errors.rationale ? id + "-rationale-error" : ""].filter(Boolean).join(" ")} onChange={(e) => set("rationale", e.target.value)} />
            <p className="service-hint" id={id + "-rationale-hint"}>{pc.field.rationaleHint(l, utf8Bytes(draft.rationale.trim()))}</p>
          </div>
          <div className="live-buttons">
            <button type="submit" className="live-secondary">{pc.review(l)}</button>
            <button type="button" className="service-button-link" onClick={onClose}>{pc.cancel(l)}</button>
          </div>
        </form>
      ) : refused ? (
        <div className="live-buttons pv-refused-actions">
          <button type="button" className="live-secondary" onClick={() => setStep("edit")}>{pc.back(l)}</button>
          <button type="button" className="service-button-link" onClick={onClose}>{pc.cancel(l)}</button>
        </div>
      ) : (
        <div className="pv-confirm" aria-busy={busy || undefined}>
          {(proposal || approving || note) && (
            <div className="live-note-rule pv-impact">
              {proposal && <p>{pc.twoPersonNote(l)}</p>}
              {approving && <p>{pc.approveNote(l)}</p>}
              {note}
            </div>
          )}
          <dl className="pv-facts">
            {facts.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
            {fields.filter((f) => shown[f.name]).map((f) => (
              <div key={f.name}><dt>{f.label}</dt><dd>{f.kind === "select" ? f.options?.find((o) => o.value === shown[f.name])?.label ?? shown[f.name] : <bdi dir="ltr" className="live-mono">{shown[f.name]}</bdi>}</dd></div>
            ))}
            <div className="pv-span"><dt>{reason}</dt><dd className="pv-free">{draft.rationale.trim()}</dd></div>
          </dl>
          <ConfirmButtons l={l} destructive={destructive.has(command)} closed={closed} busy={busy} action={action} onSend={() => void send()} onBack={() => setStep("edit")} onClose={onClose} />
        </div>
      )}
    </div>
  );
}

function Field({ l, id, f, value, error, set }: { l: Locale; id: string; f: FieldSpec; value: string; error: string; set: (v: string) => void }) {
  const described = [f.hint || f.kind === "id" ? id + "-hint" : "", error ? id + "-error" : ""].filter(Boolean).join(" ") || undefined;
  const hint = f.hint ?? (f.kind === "id" ? pc.field.idHint(l) : "");
  const shape = [f.width === "short" ? "pv-short" : "", f.format === "amount" ? "live-mono pv-amount" : ""].filter(Boolean).join(" ") || undefined;
  const ltr = f.kind === "id" || f.width === "short" || f.format === "amount";
  return (
    <div className="service-field">
      <label htmlFor={id}>{f.label}</label>
      {error && <p className="service-field-error" id={id + "-error"}>{error}</p>}
      {f.kind === "select" ? (
        <select id={id} className={shape ? "live-select " + shape : "live-select"} dir={f.width === "short" ? "ltr" : undefined} value={value} aria-invalid={!!error || undefined} aria-describedby={described} onChange={(e) => set(e.target.value)}>
          <option value="">{pc.field.choose(l)}</option>
          {f.options?.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      ) : (
        <input id={id} type={f.kind === "datetime" ? "datetime-local" : "text"} dir={ltr ? "ltr" : undefined} className={shape} inputMode={f.format === "amount" ? "decimal" : undefined} value={value} aria-invalid={!!error || undefined}
          aria-describedby={described} autoComplete="off" spellCheck={false} onChange={(e) => set(e.target.value)} />
      )}
      {hint && <p className="service-hint" id={id + "-hint"}>{hint}</p>}
    </div>
  );
}
