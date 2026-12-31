import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, type AdminClient, type CommandId, type Outcome } from "../../../../service/admin";
import { useRead } from "../../../../shared/preservation/parts";
import type { LiveRun, ReconcileReads, Rights } from "./api";
import { reasonText, stateText, verdictText } from "./copy";
import { causesOf, cc, unavailableKey } from "./command-copy";
import { actionItem, commandKind, commandRefusalOf, runActions, type RunAction, type RunActionKind } from "./model";
import { Code, Reason } from "./parts";
import { Button } from "../../../../shared/controls/Button";

export type CommandContext = {
  l: Locale; api: AdminClient; reads: ReconcileReads; onDone: (text: string, run: string, codes?: string[], addedLine?: string) => void; onClosed: () => void; onSignOut?: () => void; me?: string;
  onChanged?: (text: string, focus: string, codes?: string[]) => void;
};

export const reconcileTarget = "reconciliation";
export const runTarget = (run: string) => "reconciliation-run:" + run;
export const commandId = (kind: RunActionKind | "open"): CommandId => `reconciliation.${commandKind[kind]}`;

export function FreshRun({ l, reads, run }: { l: Locale; reads: ReconcileReads; run: string }) {
  const fresh = useRead(() => reads.run(run), "fresh:" + run);
  if (fresh.read.state === "loading") return <p className="rs-note" role="status">{cc(l, "freshLoading")}</p>;
  if (fresh.read.state === "error" || fresh.read.data.kind !== "live") return <p className="rs-note">{cc(l, "freshFailed")}</p>;
  const d = fresh.read.data;
  return (
    <div className="rs-fresh" data-fresh={d.run}>
      <h5>{cc(l, "freshTitle")}</h5>
      <p>{cc(l, "freshState")}: {stateText(l, d.state)}</p>
      <p>{cc(l, "freshReasons")}:</p>
      {d.readiness.reasons.length === 0 ? <p>{cc(l, "freshNone")}</p> : <ul className="rs-reasons">{d.readiness.reasons.map((c) => <Reason key={c} text={reasonText(l, c)} code={c} />)}</ul>}
      {d.lineStanding && <p>{cc(l, "freshLines")}: {reasonText(l, d.lineStanding)} <Code v={d.lineStanding} /></p>}
    </div>
  );
}

export function describeFor(ctx: Pick<CommandContext, "l" | "reads">, kind: RunActionKind | "open", run: string): (err: unknown) => ReactNode {
  const { l, reads } = ctx;
  return (err) => {
    const refusal = commandRefusalOf(kind, err);
    if (!refusal || !(err instanceof AdminError)) return "";
    const code = err.code || err.failure;
    const fresh = run ? <FreshRun l={l} reads={reads} run={run} /> : null;
    switch (refusal) {
      case "stage":
        return <><p>{cc(l, "stageLead", { code })}</p><ul className="rs-causes">{causesOf(l, kind).map((c) => <li key={c}>{c}</li>)}</ul>{fresh}</>;
      case "busy":
        return <><p>{cc(l, "busy", { code })}</p>{fresh}</>;
      case "limit":
        return cc(l, "limit", { code });
      case "lineExists":
        return cc(l, "lineExists", { code });
      case "openExists":
        return cc(l, "openExists", { code });
      case "checkConflict":
        return cc(l, "checkConflict", { code });
      case "invalid":
        return cc(l, "invalid", { code });
    }
  };
}

export function doneText(l: Locale, kind: RunActionKind | "open", out: Outcome, run: string, currency: string): string {
  const f = out.fields;
  const id = f.run || run;
  switch (kind) {
    case "open":
      return f.internal === "pending" ? cc(l, "openedPending", { run: id, reason: reasonText(l, f.internal_refusal ?? ""), code: f.internal_refusal ?? "" }) : cc(l, "opened", { run: id });
    case "lineAdd":
      return cc(l, "lineAdded", { line: f.line ?? "", run: id });
    case "lineCheck":
      return cc(l, "lineChecked", { line: f.line ?? "", run: id, amount: [f.checked_amount ?? "", currency].filter(Boolean).join(" ") });
    case "close":
      return cc(l, "closed", { run: id, verdict: verdictText(l, f.verdict ?? "") });
    case "reopen":
      return cc(l, "reopened", { run: id });
  }
}

export function runRevision(reads: Pick<ReconcileReads, "run">, run: string): () => Promise<string> {
  return async () => {
    const d = await reads.run(run);
    if (d.kind !== "live" || !d.serverRevision) throw new AdminError("invalid");
    return d.serverRevision;
  };
}

export function listRevision(reads: Pick<ReconcileReads, "runs">): () => Promise<string> {
  return async () => (await reads.runs(0, 1)).serverRevision;
}

function ActionRow({ l, a, state, id, open, onToggle, children }: { l: Locale; a: RunAction; state: string; id: string; open: boolean; onToggle: () => void; children?: ReactNode }) {
  return (
    <li className="rs-action" data-review-item={actionItem[a.kind]} data-offer={a.offer ? "yes" : "no"}>
      {a.offer ? (
        <Button className="rs-button" aria-expanded={open} aria-controls={open ? id : undefined} onClick={onToggle}>{cc(l, a.kind)}</Button>
      ) : (
        <p><span className="rs-action-name">{cc(l, a.kind)}</span>: {cc(l, unavailableKey[a.why], { state: l === "en" ? stateText(l, state).toLowerCase() : stateText(l, state) })}</p>
      )}
      {open && <div id={id}>{children}</div>}
    </li>
  );
}

export function ActionsSection({ l, d, rights, opened, onToggle, panel }: {
  l: Locale; d: LiveRun; rights: Rights | null; opened: RunActionKind | null; onToggle: (kind: RunActionKind) => void; panel: (kind: RunActionKind) => ReactNode;
}) {
  const actions = runActions(d, rights);
  return (
    <section className="rs-section" aria-labelledby="rs-actions-title">
      <h4 id="rs-actions-title">{cc(l, "actions")}</h4>
      {actions.every((a) => !a.offer && a.why === "voided") ? <p>{cc(l, "voided")}</p> : (
        <>
          <p className="rs-note">{cc(l, "actionsNote")}</p>
          <ul className="rs-actions">
            {actions.map((a) => (
              <ActionRow key={a.kind} l={l} a={a} state={d.state} id={"rs-panel-" + a.kind} open={opened === a.kind} onToggle={() => onToggle(a.kind)}>{opened === a.kind && panel(a.kind)}</ActionRow>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

export function NoOpenRight({ l }: { l: Locale }) {
  return <p className="rs-note" data-review-item="S06:recon:action:open">{cc(l, "open")}: {cc(l, "noRunRight")}</p>;
}
