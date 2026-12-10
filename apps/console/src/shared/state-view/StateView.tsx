import type { ReactNode } from "react";
import type { Locale } from "../types";
import { misc, pick } from "./copy";
import { stateText, type Evidence } from "./vocabulary";

export type StateAction = { label: string; onPress?: () => void; href?: string; primary?: boolean; cancel?: boolean };

export function StateView({ l, evidence, actions = [], axis, fromAction = false, headingLevel = 3, note, id, guidance, reference, factsInReference = false }: {
  l: Locale;
  evidence: Evidence;
  actions?: StateAction[];
  axis?: string;
  fromAction?: boolean;
  headingLevel?: 2 | 3 | 4;
  note?: ReactNode;
  id?: string;
  guidance?: string;
  reference?: string;
  factsInReference?: boolean;
}) {
  const text = stateText(evidence, l);
  const Heading = `h${headingLevel}` as "h3";
  const titleId = (id ?? "state-view") + "-title";
  const offered = offeredActions(evidence, actions);
  const factsList = text.facts.length > 0 && (
    <dl className="state-view-facts">
      {text.facts.map((f) => (
        <div key={f.label} className="state-view-fact" data-span={f.prose ? "full" : undefined}>
          <dt>{f.label}</dt>
          <dd className={f.missing ? "state-view-missing" : undefined}>{f.machine && !f.missing ? <bdi dir="ltr" className="state-view-mono">{f.text}</bdi> : f.text}</dd>
        </div>
      ))}
    </dl>
  );
  return (
    <section id={id} className="state-view" data-kind={evidence.kind} role={fromAction ? "alert" : "status"} aria-labelledby={titleId} tabIndex={fromAction ? -1 : undefined}>
      <div className="state-view-head">
        <Heading id={titleId} className="state-view-title">{text.title}</Heading>
        {axis && <span className="state-view-axis">{axis}</span>}
        {text.tag && <span className="state-view-tag" data-tag={text.tagKind}>{text.tagKind === "code" ? <bdi dir="ltr">{text.tag}</bdi> : text.tag}</span>}
      </div>
      {text.sentence && <p className="state-view-sentence">{text.sentence}</p>}
      {evidence.kind === "loading" && (
        <div className="state-view-skeleton" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
      )}
      {text.value && (
        <p className="state-view-value" aria-busy={evidence.kind === "loading" || undefined}>
          {evidence.kind === "loading" ? text.value : <bdi dir="ltr">{text.value}</bdi>}
        </p>
      )}
      {!factsInReference && factsList}
      {text.unbalanced && <p className="state-view-note state-view-unbalanced">{pick(l, misc.unbalanced)}</p>}
      {(offered.length === 0 || evidence.kind === "signed-out" || evidence.kind === "session-ended" || evidence.kind === "denied") && <p className="state-view-note">{guidance ?? text.guidance}</p>}
      {note && <p className="state-view-note">{note}</p>}
      {(reference || (factsInReference && factsList)) && (
        <details className="state-view-reference">
          <summary>{pick(l, misc.technical)}</summary>
          {factsInReference && factsList}
          {reference && <p><bdi dir="ltr" className="state-view-mono">{reference}</bdi></p>}
        </details>
      )}
      {offered.length > 0 && (
        <div className="state-view-actions">
          {offered.map((a) =>
            a.href ? (
              <a key={a.label} className="service-button-link" href={a.href}>{a.label}</a>
            ) : (
              <button key={a.label} type="button" className={a.primary ? "primary" : undefined} onClick={a.onPress}>{a.label}</button>
            ),
          )}
        </div>
      )}
    </section>
  );
}

export function offeredActions(evidence: Evidence, actions: StateAction[]): StateAction[] {
  return actions.filter((a) => !a.cancel || (evidence.kind === "loading" && evidence.cancellable === true));
}
