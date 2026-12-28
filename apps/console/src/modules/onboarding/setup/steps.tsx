import { useRef, useState, type ClipboardEvent } from "react";
import type { Locale } from "../../../shared/types";
import { setupCopy } from "./copy";
import { accountProblem, detectedValue, extractAccountId, optionNotes, optionOf, questionOf, type Entry } from "./model";
import type { OptionState } from "./rules";
import { t } from "./screen-copy";
import { clipboardWrite, copyValue, type Write } from "./parts";
import { Button } from "../../../shared/controls/Button";

export const optionLabel = (l: Locale, cloud: string, question: string, option: string) => {
  const o = optionOf(cloud, question, option);
  return o ? setupCopy(o.copy, l) : option;
};

export const questionLabel = (l: Locale, cloud: string, question: string) => {
  const q = questionOf(cloud, question);
  return q ? setupCopy(q.copy, l) : question;
};

export function OptionList({ l, cloud, question, options, selected, onSelect, invalid }: {
  l: Locale; cloud: string; question: string; options: OptionState[]; selected: string; onSelect: (id: string) => void; invalid: boolean;
}) {
  const base = `cloud-opt-${question.replace(/\./g, "-")}`;
  return (
    <fieldset className="cloud-options" role="radiogroup" aria-invalid={invalid || undefined} aria-describedby={invalid ? "cloud-choose-error" : undefined}>
      <legend className="sr-only">{questionLabel(l, cloud, question)}</legend>
      {options.map((o) => {
        const id = `${base}-${o.id}`;
        const notes = optionNotes(cloud, question, o.id);
        const reason = !o.enabled && o.disabled ? `${id}-reason` : "";
        const tag = notes.unverified ? `${id}-tag` : "";
        const described = [reason, tag].filter(Boolean).join(" ") || undefined;
        return (
          <div key={o.id} className="cloud-option" data-selected={selected === o.id || undefined} data-blocked={!o.enabled || undefined}>
            <input
              type="radio"
              id={id}
              name={base}
              value={o.id}
              checked={selected === o.id}
              aria-disabled={!o.enabled || undefined}
              aria-describedby={described}
              onChange={() => {
                if (o.enabled) onSelect(o.id);
              }}
            />
            <div className="cloud-option-text">
              <label htmlFor={id}>{optionLabel(l, cloud, question, o.id)}</label>
              {tag && (
                <span id={tag} className="cloud-tag">
                  {t(l, "opt.notVerified")}
                </span>
              )}
              {reason && o.disabled && (
                <p id={reason} className="cloud-reason">
                  {setupCopy(o.disabled.reason, l)} {setupCopy(o.disabled.alternative, l)}
                </p>
              )}
              {o.enabled && notes.unsupported && (
                <details className="cloud-why">
                  <summary>{t(l, "opt.cantConnect")}</summary>
                  <p>{setupCopy(notes.unsupported.reason, l)}</p>
                  <p>
                    {t(l, "opt.alternative")} {setupCopy(notes.unsupported.alternative, l)}
                  </p>
                </details>
              )}
            </div>
          </div>
        );
      })}
    </fieldset>
  );
}

export function DetectedLine({ l, cloud, question, facts }: { l: Locale; cloud: string; question: string; facts: Record<string, string> }) {
  const value = detectedValue(cloud, question, facts);
  if (!value) return null;
  return <p className="cloud-detected">{t(l, "kind.detected", { value: optionLabel(l, cloud, question, value) })}</p>;
}

export function ChangeLine({ l, cloud, changes }: { l: Locale; cloud: string; changes: string[] | null }) {
  if (changes === null) return null;
  return (
    <p className="cloud-impact" id="cloud-impact">
      {changes.length === 0
        ? t(l, "change.none")
        : t(l, "change.preview", { n: changes.length, list: changes.map((q) => questionLabel(l, cloud, q)).join(", ") })}
    </p>
  );
}

export function AccountField({ l, value, onValue, invalid, taken, inputRef }: {
  l: Locale; value: string; onValue: (value: string, taken: boolean) => void; invalid: boolean; taken: boolean; inputRef: React.RefObject<HTMLInputElement | null>;
}) {
  const paste = (e: ClipboardEvent<HTMLInputElement>) => {
    e.preventDefault();
    const found = extractAccountId(e.clipboardData.getData("text"));
    onValue(found ? found.digits : "", !!found?.extracted);
  };
  const described = ["cloud-account-help", taken ? "cloud-account-taken" : "", invalid ? "cloud-account-error" : ""].filter(Boolean).join(" ");
  return (
    <div className="cloud-field">
      <label htmlFor="cloud-account">{t(l, "step.account")}</label>
      <p id="cloud-account-help" className="cloud-help">
        {t(l, "account.help")}
      </p>
      <input
        ref={inputRef}
        id="cloud-account"
        className="cloud-account-input"
        inputMode="numeric"
        autoComplete="off"
        spellCheck={false}
        dir="ltr"
        value={value}
        aria-invalid={invalid || undefined}
        aria-describedby={described}
        onPaste={paste}
        onChange={(e) => onValue(e.target.value.replace(/[^\d\s-]/g, "").slice(0, 20), false)}
        onBlur={() => {
          const found = extractAccountId(value);
          if (found && found.digits !== value) onValue(found.digits, found.extracted);
        }}
      />
      {taken && (
        <p id="cloud-account-taken" className="cloud-help">
          {t(l, "account.taken")}
        </p>
      )}
      {invalid && (
        <p id="cloud-account-error" className="cloud-error" role="alert">
          {t(l, "account.error")}
        </p>
      )}
    </div>
  );
}

export function useAccountDraft(initial: string) {
  const [value, setValue] = useState(initial);
  const [taken, setTaken] = useState(false);
  const [invalid, setInvalid] = useState(false);
  const ref = useRef<HTMLInputElement | null>(null);
  return {
    value,
    taken,
    invalid,
    ref,
    set(next: string, wasTaken: boolean) {
      setValue(next);
      setTaken(wasTaken);
      if (invalid && !accountProblem(next)) setInvalid(false);
    },
    check(): boolean {
      const bad = accountProblem(value);
      setInvalid(bad);
      if (bad) ref.current?.focus();
      return !bad;
    },
  };
}

export function WhoStep({ l, link, onMine, write = clipboardWrite }: { l: Locale; link: string; onMine: () => void; write?: Write }) {
  const [sharing, setSharing] = useState(false);
  const [copied, setCopied] = useState<boolean | null>(null);
  const localOnly = link && /^(localhost|127\..*|\[::1\])$/.test(new URL(link).hostname);
  return (
    <div className="cloud-who">
      <div className="cloud-actions">
        <Button variant="primary" onClick={onMine}>{t(l, "who.me")}</Button>
        {link && (
          <Button aria-expanded={sharing} aria-controls="cloud-handoff" onClick={() => {
            setCopied(null);
            setSharing(!sharing);
          }}>{t(l, "who.request")}</Button>
        )}
      </div>
      <div id="cloud-handoff" hidden={!sharing}>
        {sharing && (
          <div className="cloud-handoff">
            <p>{t(l, "who.share")}</p>
            {localOnly && <p className="cloud-note">{t(l, "who.local")}</p>}
            <div className="cloud-actions">
              <Button onClick={() => void copyValue(write, link, setCopied)}>{t(l, "who.copy")}</Button>
              <span role="status">{copied === null ? "" : t(l, copied ? "copy.linkCopied" : "copy.failed")}</span>
            </div>
            {copied === false && <input aria-label={t(l, "who.link")} dir="ltr" readOnly value={link} onFocus={(e) => e.currentTarget.select()} />}
            <details className="cloud-fold">
              <summary>{t(l, "who.permissions")}</summary>
              <p>{t(l, "who.note")}</p>
              <div className="cloud-actions">
                <a href="#/users">{t(l, "who.invite")}</a>
                <a href="#/access">{t(l, "who.access")}</a>
              </div>
            </details>
          </div>
        )}
      </div>
    </div>
  );
}

export function StepListItem({ l, cloud, entry, href, facts, kindAnswer, options, accessLive = false }: {
  l: Locale; cloud: string; entry: Entry; href: string; facts: Record<string, string>; kindAnswer: string | undefined; options: OptionState[] | null; accessLive?: boolean;
}) {
  const name = entry.kind === "question" && entry.question ? stepName(l, cloud, entry) : t(l, `step.${entry.kind}` as "step.who");
  if (entry.kind === "question" && entry.implicit && entry.question && entry.answer)
    return (
      <li data-status="implicit">
        <span className="cloud-step-name">{name}</span>
        <ImplicitText l={l} cloud={cloud} question={entry.question} answer={entry.answer} facts={facts} kindAnswer={kindAnswer} options={options} compact />
      </li>
    );
  if (entry.status === "current")
    return (
      <li data-status="current" aria-current="step">
        <strong>{name}</strong>
      </li>
    );
  if (entry.status === "done")
    return (
      <li data-status="done">
        <a href={href}>{name}</a>
      </li>
    );
  return (
    <li data-status="future">
      <span>{name}</span>
      {entry.kind === "access" && !accessLive && <span className="cloud-note"> · {t(l, "wiz.future")}</span>}
    </li>
  );
}

export function stepName(l: Locale, cloud: string, entry: Entry): string {
  const key = `step.${entry.key}`;
  const known = ["step.payer", "step.resale", "step.kind", "step.scope", "step.basis", "step.destination", "step.kms"];
  return known.includes(key) ? t(l, key as "step.payer") : entry.question ? questionLabel(l, cloud, entry.question) : entry.key;
}

export function ImplicitText({ l, cloud, question, answer, facts, kindAnswer, options, compact = false }: {
  l: Locale; cloud: string; question: string; answer: string; facts: Record<string, string>; kindAnswer: string | undefined; options: OptionState[] | null; compact?: boolean;
}) {
  const detected = detectedValue(cloud, question, facts);
  const blocked = (options ?? []).filter((o) => !o.enabled && o.disabled);
  return (
    <span className="cloud-implicit">
      <span>
        {t(l, detected ? "detail.detected" : "detail.onlyOption")} {optionLabel(l, cloud, question, answer)}
      </span>
      {!compact && question.endsWith(".scope") && kindAnswer === "member" && <span className="cloud-note">{t(l, "scope.member")}</span>}
      {!compact && !detected && blocked.length > 0 && (
        <details className="cloud-why">
          <summary>{t(l, "opt.why")}</summary>
          {blocked.map((o) => (
            <p key={o.id}>
              <span>{optionLabel(l, cloud, question, o.id)}: </span>
              {setupCopy(o.disabled!.reason, l)} {setupCopy(o.disabled!.alternative, l)}
            </p>
          ))}
        </details>
      )}
    </span>
  );
}
