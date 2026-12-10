import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { OrgParty } from "../../../../service/admin";
import { c as sc } from "../../../../service/copy";
import { k } from "./copy";
import { Button } from "../../../../shared/controls/Button";

export type FieldProps = { l: Locale; id: string; label: string; hint?: string; error?: string };

export function described(id: string, hint?: string, error?: string): string | undefined {
  return [hint ? id + "-hint" : "", error ? id + "-error" : ""].filter(Boolean).join(" ") || undefined;
}

function Parts({ l, id, hint, error }: FieldProps) {
  return (
    <>
      {hint && <p className="service-hint" id={id + "-hint"}>{hint}</p>}
      {error && <p className="service-field-error" id={id + "-error"}><span className="visually-hidden">{sc.errorPrefix(l)} </span>{error}</p>}
    </>
  );
}

export function TextField({ value, onChange, ltr, upper, ...p }: FieldProps & { value: string; onChange: (v: string) => void; ltr?: boolean; upper?: boolean }) {
  return (
    <div className="service-field">
      <label htmlFor={p.id}>{p.label}</label>
      <Parts {...p} />
      <input
        id={p.id} value={value} dir={ltr ? "ltr" : undefined} className={[ltr ? "cust-id" : "", upper ? "cust-short" : ""].filter(Boolean).join(" ") || undefined} maxLength={upper ? 3 : undefined}
        autoCapitalize={upper ? "characters" : undefined} spellCheck={ltr ? false : undefined}
        aria-invalid={p.error ? true : undefined} aria-describedby={described(p.id, p.hint, p.error)}
        onChange={(e) => onChange(upper ? e.target.value.toUpperCase() : e.target.value)}
      />
    </div>
  );
}

export function DateField({ value, min, onChange, ...p }: FieldProps & { value: string; min: string; onChange: (v: string) => void }) {
  return (
    <div className="service-field">
      <label htmlFor={p.id}>{p.label}</label>
      <Parts {...p} />
      <input id={p.id} type="date" dir="ltr" min={min} value={value} aria-invalid={p.error ? true : undefined} aria-describedby={described(p.id, p.hint, p.error)} onChange={(e) => onChange(e.target.value)} />
    </div>
  );
}

export function optionText(p: OrgParty): string {
  const id = "\u2068" + p.id + "\u2069";
  return p.name && p.name !== p.id ? `${p.name} (${id})` : id;
}

export function PartySelect({ value, options, onChange, emptyText, ...p }: FieldProps & { value: string; options: OrgParty[]; onChange: (v: string) => void; emptyText?: string }) {
  return (
    <div className="service-field">
      <label htmlFor={p.id}>{p.label}</label>
      <Parts {...p} />
      <select id={p.id} className="live-select" value={value} aria-invalid={p.error ? true : undefined} aria-describedby={described(p.id, p.hint, p.error)} onChange={(e) => onChange(e.target.value)}>
        <option value="">{emptyText ?? k.choose(p.l)}</option>
        {options.map((o) => <option key={o.id} value={o.id}>{optionText(o)}</option>)}
      </select>
    </div>
  );
}

export function Choices<T extends string>({ l, id, legend, value, options, error, onChange }: {
  l: Locale; id: string; legend: string; value: string; options: { value: T; label: string; hint: string }[]; error?: string; onChange: (v: T) => void;
}) {
  return (
    <fieldset className="live-roles cust-choices" aria-describedby={error ? id + "-error" : undefined}>
      <legend>{legend}</legend>
      {error && <p className="service-field-error" id={id + "-error"}><span className="visually-hidden">{sc.errorPrefix(l)} </span>{error}</p>}
      {options.map((o, i) => (
        <label key={o.value}>
          <input id={`${id}-${i}`} type="radio" name={id} value={o.value} checked={value === o.value} aria-describedby={`${id}-${i}-hint`} onChange={() => onChange(o.value)} />
          <span className="cust-choice"><span>{o.label}</span><span className="cust-choice-hint" id={`${id}-${i}-hint`}>{o.hint}</span></span>
        </label>
      ))}
    </fieldset>
  );
}

export function Submit({ busy, idle, working }: { busy: boolean; idle: string; working: string }): ReactNode {
  return (
    <div className="live-buttons">
      <Button type="submit" variant="primary" blocked={busy} busy={busy}>{busy ? working : idle}</Button>
    </div>
  );
}
