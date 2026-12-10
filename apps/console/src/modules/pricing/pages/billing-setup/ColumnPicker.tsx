import type { Locale } from "../../../../shared/types";
import { Mono } from "../../../../shared/preservation/parts";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { Facts, type Loaded } from "../fx-records/parts";
import { b, k } from "./copy";
import { choose, costColumns, focusTarget, optionsFor, pickRoles, targetFor, versionLabel, versionsOf, type PickProblem, type Picks, type Target } from "./target-fields";
import { Button } from "../../../../shared/controls/Button";

const denied = (e: unknown) => !!e && typeof e === "object" && (("code" in e && (e as { code: unknown }).code === "permission_denied") || ("failure" in e && (e as { failure: unknown }).failure === "denied"));

export function pickError(l: Locale, problem: PickProblem): { name: string; text: string } | null {
  switch (problem) {
    case "": case "loading": return null;
    case "missing_version": return { name: "version", text: k.missingVersion(l) };
    case "missing_class": return { name: "class", text: k.missingClass(l) };
    default: return { name: problem, text: k.notOffered(l) };
  }
}

export function Columns({ l, base, state, onRetry, picks, onPicks, error }: {
  l: Locale; base: string; state: Loaded<Target[]>; onRetry: () => void; picks: Picks; onPicks: (p: Picks) => void; error: { name: string; text: string } | null;
}) {
  if (state.status === "idle" || state.status === "loading") return <p className="live-meta" role="status">{k.loading(l)}</p>;
  if (state.status === "error") {
    if (denied(state.error)) return <Denied l={l} id={`${base}-columns-denied`} target={k.title(l)} error={state.error} onRecheck={onRetry} headingLevel={4} />;
    return <div className="live-error" role="alert"><p>{k.failed(l)}</p><Button type="button" onClick={onRetry}>{b.tryAgain(l)}</Button></div>;
  }
  const targets = state.value;
  const target = targetFor(targets, picks.version);
  const select = (name: "version" | (typeof pickRoles)[number], label: string, options: string[], hint: string, required: boolean, text: (o: string) => string = (o) => o) => {
    const id = `${base}-col-${name}`;
    const err = error?.name === name ? error.text : "";
    return (
      <div className="service-field" key={name}>
        <label htmlFor={id}>{label}</label>
        {err && <p className="service-field-error" id={`${id}-error`}>{err}</p>}
        <select id={id} className="live-select live-mono" dir="ltr" value={name === "version" ? picks.version : picks[name]} aria-invalid={!!err || undefined} aria-required={required || undefined}
          aria-describedby={[hint ? `${id}-hint` : "", err ? `${id}-error` : ""].filter(Boolean).join(" ") || undefined} onChange={(e) => onPicks(choose(picks, name, e.target.value))}>
          <option value="">{required ? k.choose(l) : k.none(l)}</option>
          {options.map((o) => <option key={o} value={o}>{text(o)}</option>)}
        </select>
        {hint && <p className="service-hint" id={`${id}-hint`}>{hint}</p>}
      </div>
    );
  };
  return (
    <fieldset className="bs-columns">
      <legend>{k.title(l)}</legend>
      <p className="service-hint">{k.lead(l)}</p>
      {select("version", k.version(l), versionsOf(targets), k.versionHint(l), true, (o) => versionLabel(targets, o))}
      {target && (
        <>
          <div className="bs-column-grid">
            {pickRoles.map((r) => select(r, k.role(l, r), optionsFor(target, r), r === "quantity" && target.id === focusTarget ? k.quantityHint(l) : r === "class" ? k.classHint(l) : "", r === "class"))}
          </div>
          <Facts rows={[[k.costs(l), <>{costColumns(target).map(([n, c], i) => <span key={n}>{i > 0 && ", "}<Mono v={n} /> ({k.basis(l, c)})</span>)}{costColumns(target).length === 0 && "—"}</>], [k.currency(l), <Mono v={optionsFor(target, "currency").join(", ") || "—"} />]]} />
        </>
      )}
    </fieldset>
  );
}
