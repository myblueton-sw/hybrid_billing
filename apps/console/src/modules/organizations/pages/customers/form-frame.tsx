import { useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { CommandId } from "../../../../service/admin";
import { Summary } from "../../../../service/Service";
import { c as sc } from "../../../../service/copy";
import { Reason, reasonProblem } from "../../../identity/pages/users/Live";
import { w } from "../../../identity/pages/users/live-copy";
import { errorText, type Errors, type FormKind, type Notice } from "./model";
import type { Sent } from "./send";
import { Submit } from "./fields";
import { Button } from "../../../../shared/controls/Button";

export type SendFn = (form: FormKind, id: CommandId, target: string, reason: string, values: Record<string, string>) => Promise<Sent | null>;
export type Shared = { l: Locale; busy: FormKind | null; send: SendFn; onReload: () => void; onSignOut: () => void; onSaid: (form: FormKind, text: string, plan?: string) => void };

export function useFormState<F extends { reason: string }>(empty: F) {
  const [form, setForm] = useState<F>(empty);
  const [errors, setErrors] = useState<Errors>({});
  const [notice, setNotice] = useState<Notice | null>(null);
  const [summaryKey, setSummaryKey] = useState(0);
  const edit = (patch: Partial<F>, derive?: (next: F) => F) => {
    setForm((cur) => (derive ? derive({ ...cur, ...patch }) : { ...cur, ...patch }));
    setErrors((e) => {
      const next = { ...e };
      for (const key of Object.keys(patch)) delete next[key];
      return next;
    });
    setNotice(null);
  };
  const fail = (found: Errors, shown: Notice | null) => {
    setErrors(found);
    setNotice(shown);
    if (Object.keys(found).length) setSummaryKey((n) => n + 1);
  };
  const reset = (next: F) => { setForm(next); setErrors({}); setNotice(null); };
  return { form, errors, notice, summaryKey, edit, fail, reset };
}

export function messages(l: Locale, codes: Errors, reason: string): Errors {
  const out: Errors = {};
  for (const [field, code] of Object.entries(codes)) out[field] = errorText(l, code);
  const problem = reasonProblem(l, reason);
  if (problem && !out.reason) out.reason = problem;
  return out;
}

export function FormFrame({ l, id, title, order, fieldId, state, busy, idle, working, onSubmit, onSignOut, children }: {
  l: Locale; id: string; title: string; order: string[]; fieldId: (field: string) => string;
  state: { form: { reason: string }; errors: Errors; notice: Notice | null; summaryKey: number; edit: (patch: { reason: string }) => void };
  busy: boolean; idle: string; working: string; onSubmit: () => void; onSignOut: () => void; children: ReactNode;
}) {
  const problems = order.filter((f) => state.errors[f]).map((f) => ({ field: fieldId(f), message: state.errors[f] }));
  const submit = (e: FormEvent) => { e.preventDefault(); if (!busy) onSubmit(); };
  return (
    <form className="panel cust-form" id={id} aria-labelledby={id + "-title"} onSubmit={submit} noValidate aria-busy={busy || undefined}>
      <h3 id={id + "-title"}>{title}</h3>
      {problems.length > 0 && <Summary locale={l} title={sc.check(l)} problems={problems} focusKey={state.summaryKey} />}
      {state.notice && (
        <div className="live-error cust-notice" role="alert" id={id + "-notice"}>
          <p>{state.notice.text}</p>
          {state.notice.signin && <Button type="button" onClick={onSignOut}>{w.signInAgain(l)}</Button>}
        </div>
      )}
      {children}
      <Reason l={l} id={id + "-reason"} value={state.form.reason} onChange={(v) => state.edit({ reason: v })} error={state.errors.reason ?? ""} />
      <Submit busy={busy} idle={idle} working={working} />
    </form>
  );
}
