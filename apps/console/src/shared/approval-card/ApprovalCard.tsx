import { useId } from "react";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { Amount } from "../amount/Amount";
import { totalsView, type TotalLine } from "../totals/totals-model";
import { EvidenceLink, type Evidence } from "../evidence-link/EvidenceLink";
import { localReasons, reasons, words } from "./copy";

export type Reason = keyof typeof reasons;
type LocalReason = keyof typeof localReasons;
export type Decision = { allowed: true } | { allowed: false; reason: Reason };
export type DecisionKind = "approve" | "reject" | "handoff";

export type ApprovalRequest = Readonly<{
  target: { label: string; reference: string };
  revision: string;
  action: string;
  period: { from: string; until: string } | null;
  amounts: readonly TotalLine[];
  amountsNone?: boolean;
  inputDigest: string;
  resultDigest: string;
  author: string;
  differences: readonly string[];
  warnings: readonly string[];
  evidence: readonly (Evidence & { id: string })[];
  decisions: Readonly<Record<DecisionKind, Decision>>;
}>;

const fill = (text: string, values: Record<string, string>) => text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");

export function amountsWithheld(r: ApprovalRequest): boolean {
  return totalsView([{ range: "selection", state: "ready", revision: "", audience: "", rows: 0, lines: r.amounts }]).ranges[0].problems.length > 0;
}

export function ApprovalCard({ l, request: r, busy = false, onDecide, onViewEvidence, onDownloadEvidence, level = 3 }: {
  l: Locale; request: ApprovalRequest; busy?: boolean; onDecide: (kind: DecisionKind, revision: string) => void;
  onViewEvidence: (id: string) => void; onDownloadEvidence?: (id: string) => void; level?: 2 | 3 | 4;
}) {
  const Heading = `h${level}` as const;
  const Sub = `h${level + 1}` as "h3" | "h4" | "h5";
  const missing = pick(l, words.missing);
  const titleId = useId();
  const withheld = amountsWithheld(r);
  const local: LocalReason | null = withheld ? "amounts-unshown" : r.amounts.length === 0 && !r.amountsNone ? "amounts-unstated" : !(r.resultDigest ?? "").trim() ? "result-unstated" : !(r.revision ?? "").trim() ? "revision-unstated" : null;
  const reasonText = (d: Decision) => (d.allowed ? "" : pick(l, Object.hasOwn(reasons, d.reason) ? reasons[d.reason] : reasons.unknown));
  const decision = (kind: DecisionKind): { allowed: true } | { allowed: false; text: string } => {
    if (kind === "approve" && local) return { allowed: false, text: pick(l, localReasons[local]) };
    const d = Object.hasOwn(r.decisions, kind) ? r.decisions[kind] : undefined;
    return d?.allowed === true ? { allowed: true } : { allowed: false, text: d ? reasonText(d) : pick(l, reasons.unknown) };
  };
  const list = (items: readonly string[]) => (items.length ? <ul>{items.map((x, i) => <li key={i}><bdi>{x}</bdi></li>)}</ul> : <p>{pick(l, words.none)}</p>);
  const machine = (v: string | undefined) => ((v ?? "").trim() ? <bdi dir="ltr" className="live-mono">{v}</bdi> : missing);
  return (
    <article className="approval-card" aria-labelledby={titleId}>
      <Heading className="approval-card-title" id={titleId}><bdi>{r.target.label || r.target.reference}</bdi></Heading>
      <dl className="approval-card-facts">
        <div><dt>{pick(l, words.target)}</dt><dd>{machine(r.target.reference)}</dd></div>
        <div><dt>{pick(l, words.revision)}</dt><dd>{machine(r.revision)}</dd></div>
        <div><dt>{pick(l, words.action)}</dt><dd>{r.action || missing}</dd></div>
        <div><dt>{pick(l, words.period)}</dt><dd>{r.period ? <bdi dir="ltr">{r.period.from} – {r.period.until}</bdi> : missing}</dd></div>
        <div><dt>{pick(l, words.author)}</dt><dd>{r.author ? <bdi>{r.author}</bdi> : missing}</dd></div>
        <div><dt>{pick(l, words.inputDigest)}</dt><dd>{machine(r.inputDigest)}</dd></div>
        <div><dt>{pick(l, words.resultDigest)}</dt><dd>{machine(r.resultDigest)}</dd></div>
      </dl>
      <section className="approval-card-part"><Sub>{pick(l, words.amounts)}</Sub>
        {withheld ? <p className="approval-card-problem" role="status">{pick(l, words.amountsWithheld)}</p>
          : r.amounts.length ? <ul className="approval-card-amounts">{r.amounts.map((a) => <li key={a.currency}><Amount l={l} input={{ ...a.amount, currency: a.currency }} /></li>)}</ul>
          : <p>{pick(l, r.amountsNone ? words.amountsNone : words.amountsNotReceived)}</p>}
      </section>
      <section className="approval-card-part"><Sub>{pick(l, words.differences)}</Sub>{list(r.differences)}</section>
      <section className="approval-card-part"><Sub>{pick(l, words.warnings)}</Sub>{list(r.warnings)}</section>
      <section className="approval-card-part"><Sub>{pick(l, words.evidence)}</Sub>
        {r.evidence.length ? <ul className="approval-card-evidence">{r.evidence.map((e) => <li key={e.id}><EvidenceLink l={l} evidence={e} busy={busy} onView={() => onViewEvidence(e.id)} onDownload={onDownloadEvidence ? () => onDownloadEvidence(e.id) : undefined} /></li>)}</ul> : <p>{pick(l, words.none)}</p>}
      </section>
      <p className="approval-card-recheck">{pick(l, words.recheck)}</p>
      <div className="approval-card-actions">
        {(["approve", "reject", "handoff"] as const).map((kind) => {
          const d = decision(kind);
          return d.allowed
            ? <button key={kind} type="button" className={kind === "approve" ? "live-primary" : "live-secondary"} disabled={busy} data-decision={kind} onClick={() => onDecide(kind, r.revision)}>{pick(l, words[kind])}</button>
            : <p key={kind} className="approval-card-unavailable" data-decision={kind}>{fill(pick(l, words.unavailable), { action: pick(l, words[kind]), reason: d.text })}</p>;
        })}
      </div>
    </article>
  );
}
