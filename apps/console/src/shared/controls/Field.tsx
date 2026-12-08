import type { ReactNode } from "react";
import type { Locale } from "../types";
import { describedBy } from "./Button";
import { controlCopy } from "./copy";

export type FieldControl = {
  id: string;
  "aria-describedby"?: string;
  "aria-invalid"?: "true";
  "aria-required"?: "true";
};

export function fieldIds(id: string) {
  return { hint: `${id}-hint`, error: `${id}-error` };
}

export function Field({ l, id, label, hint, error, required = false, className, children }: {
  l: Locale;
  id: string;
  label: ReactNode;
  hint?: ReactNode;
  error?: ReactNode;
  required?: boolean;
  className?: string;
  children: (control: FieldControl) => ReactNode;
}) {
  const ids = fieldIds(id);
  const control: FieldControl = {
    id,
    "aria-describedby": describedBy(error ? ids.error : undefined, hint ? ids.hint : undefined),
    "aria-invalid": error ? "true" : undefined,
    "aria-required": required ? "true" : undefined,
  };
  return (
    <div className={className ? `field ${className}` : "field"} data-invalid={error ? "true" : undefined}>
      <label htmlFor={id} className="field-label">
        {label}
        {required && <span className="field-required"> {controlCopy.required(l)}</span>}
      </label>
      {hint && <p id={ids.hint} className="field-hint">{hint}</p>}
      {error && (
        <p id={ids.error} className="field-error">
          <span className="field-error-mark" aria-hidden="true" />
          <span className="field-error-text"><strong className="field-error-lead">{controlCopy.errorLead(l)}</strong> {error}</span>
        </p>
      )}
      {children(control)}
    </div>
  );
}
