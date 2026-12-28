import { useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient, CommandId, Outcome } from "../../../../service/admin";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import type { PoolDetail } from "./api";
import { controlsOf, proposers, publishFields, refusalCode, rolesOf, type Gate } from "./model";
import { bearerLabel, c, gateText, purposeLabel, refusalText, withdrawReasonLabel } from "./copy";
import { Id, Ltr, Money } from "./Parts";

type Kind = "approve" | "review" | "publish" | "settle_approve" | "withdraw";
const commandOf = (k: Kind): CommandId => `shared_pool.${k}`;

export const readRevision = (api: AdminClient) => async () => (await api.retention()).revision;

export const storedRevision = (revision: string) => () => Promise.resolve(revision);

const conflicted = (err: unknown) => refusalCode(err) === "revision_conflict";

const describe = (l: Locale, onReload: () => void) => (err: unknown): ReactNode => {
  const code = refusalCode(err);
  if (code === "revision_conflict" || code === "review_stale") {
    return (
      <>
        <p>{refusalText(l, code)}</p>
        <RefreshButton id="b03-reload" variant="secondary" onClick={onReload}>{c.reload(l)}</RefreshButton>
      </>
    );
  }
  return code ? refusalText(l, code) : "";
};

const finalCodes = ["self_approval_denied", "invalid_stage", "run_unreviewed", "review_stale", "chargeback_overlap", "share_in_use", "purpose_not_served", "rejected", "not_found"];

type ActionButton = { kind: Kind; label: string; gate: Gate; variant: "primary" | "secondary" };

function Gated({ l, buttons, onOpen }: { l: Locale; buttons: ActionButton[]; onOpen: (k: Kind) => void }) {
  if (buttons.length === 0) return null;
  return (
    <div className="b03-gated">
      <div className="b03-buttons">
        {buttons.map((b) => (
          <Button key={b.kind} id={`b03-${b.kind}`} variant={b.variant} blocked={!b.gate.allowed} reasonId={b.gate.allowed ? undefined : `b03-${b.kind}-why`} onClick={() => onOpen(b.kind)}>{b.label}</Button>
        ))}
      </div>
      {buttons.filter((b) => !b.gate.allowed).map((b) => <p key={b.kind} id={`b03-${b.kind}-why`} className="b03-why">{gateText(l, (b.gate as { reason: string }).reason)}</p>)}
    </div>
  );
}

type Props = { l: Locale; api: AdminClient; detail: PoolDetail; revision: string; viewer: string; onChanged: (message: string) => void; onReload: () => void };

export function PoolActions({ l, api, detail, revision, viewer, onChanged, onReload }: Props) {
  const [open, setOpen] = useState<Kind | null>(null);
  const v = detail.version;
  const run = detail.run;
  const gates = controlsOf(v, run, viewer);
  const roles = rolesOf(v, run, viewer);
  const facts: [string, ReactNode][] = [[c.poolLabel(l), <Id v={detail.id} />], [c.facts.version(l), <Ltr v={"v" + v.version} />], [c.facts.total(l), <Money amount={v.total} currency={v.currency} />]];
  const runFacts: [string, ReactNode][] = run ? [...facts, [c.runLabel(l), <Id v={run.id} />], [c.facts.purpose(l), purposeLabel(l, run.purpose)]] : facts;
  if (run?.conservation) runFacts.push([c.allocated(l), <Money amount={run.conservation.allocated} currency={v.currency} />], [c.unallocated(l), <Money amount={run.conservation.unallocated} currency={v.currency} />]);
  const fixedRun: Record<string, string> = run ? { version: String(v.version), run: run.id } : {};
  const panel = (kind: Kind, action: string, note: string, done: (out: Outcome) => string, extra: Partial<Parameters<typeof CommandPanel>[0]> = {}) => (
    <CommandPanel l={l} api={api} command={commandOf(kind)} target={detail.id} expected={storedRevision(revision)} proposal={false} action={action} refusalTitle={c.refused(l)}
      fixed={kind === "approve" ? { version: String(v.version) } : fixedRun} facts={kind === "approve" ? facts : runFacts} note={<p>{note}</p>} describe={describe(l, onReload)}
      final={(err) => conflicted(err) || finalCodes.includes(refusalCode(err))} onClose={() => setOpen(null)} onDone={(out) => { setOpen(null); onChanged(done(out)); }} {...extra} />
  );
  const versionButtons: ActionButton[] = gates.approve ? [{ kind: "approve", label: c.approve(l), gate: gates.approve, variant: "primary" }] : [];
  const runButtons: ActionButton[] = [];
  if (gates.review) runButtons.push({ kind: "review", label: c.review(l), gate: gates.review, variant: "primary" });
  if (gates.publish) runButtons.push({ kind: "publish", label: c.publish(l), gate: gates.publish, variant: gates.review ? "secondary" : "primary" });
  if (gates.settle) runButtons.push({ kind: "settle_approve", label: c.settle(l), gate: gates.settle, variant: "primary" });
  if (gates.withdraw) runButtons.push({ kind: "withdraw", label: c.withdraw(l), gate: gates.withdraw, variant: "secondary" });
  const charged = run?.purpose === "chargeback" && (run.state === "sealed" || run.state === "staging" || run.state === "held");
  const publishExtra = run ? publishFields(v, run) : {};
  const publishFacts: [string, ReactNode][] = [...runFacts];
  if (publishExtra.digest) publishFacts.push([c.reviewDigest(l), <Id v={publishExtra.digest} />]);
  if (publishExtra.supersedes_run) publishFacts.push([c.facts.supersedes(l), c.refLine(l, Number(publishExtra.supersedes_version), publishExtra.supersedes_run)]);
  return (
    <section className="b03-panel b03-actions" aria-labelledby="b03-actions-title" data-b03-section="actions">
      <h3 id="b03-actions-title">{c.actionsTitle(l)}</h3>
      <div className="b03-action-group" data-b03-actions="version">
        {v.approval === "awaiting_approval" && <p className="b03-text" data-b03-four-eyes="version"><strong>{c.versionRule(l, c.person(l, v.opener, viewer))}</strong></p>}
        {v.approval === "awaiting_approval" && viewer && gates.approve?.allowed && <p className="b03-text" data-b03-viewer="eligible">{c.youMayVersion(l)}</p>}
        {v.approval === "approved" && <p className="b03-text">{c.approvedState(l, c.person(l, v.approver, viewer))}</p>}
        {v.approval === "simulation_only" && <p className="b03-text">{c.simulationOnly(l)}</p>}
        {open === "approve" ? panel("approve", c.approve(l), c.approveNote(l), () => c.approvedDone(l), { approving: true }) : <Gated l={l} buttons={versionButtons} onOpen={setOpen} />}
      </div>
      {run && (
        <div className="b03-action-group" data-b03-actions="run">
          {charged && <p className="b03-text" data-b03-four-eyes="run"><strong>{c.runRule(l, c.person(l, v.opener, viewer), c.person(l, run.starter, viewer), proposers(run).map((p) => c.person(l, p, viewer)).join(", "))}</strong></p>}
          {charged && <p className="b03-muted b03-text">{c.stagersUnseen(l)}</p>}
          {charged && run.state === "sealed" && viewer && roles.length === 0 && <p className="b03-text" data-b03-viewer="eligible">{c.youMayRun(l)}</p>}
          {run.pending && <p className="b03-text" data-b03-four-eyes="settlement"><strong>{c.settleRule(l, c.person(l, run.pending.proposer, viewer), !!viewer && run.pending.proposer === viewer)}</strong></p>}
          {run.state === "withdrawn" && <p className="b03-text">{c.runWithdrawnState(l)}</p>}
          {run.state === "published" && <p className="b03-text">{c.runPublishedState(l)}</p>}
          {(run.state === "staging" || (run.state === "held" && !run.pending)) && <p className="b03-muted b03-text">{c.runAuthoring(l)}</p>}
          {open === "review" ? panel("review", c.review(l), c.reviewNote(l), (out) => c.reviewedDone(l, out.fields?.digest ?? ""), { approving: true })
            : open === "publish" ? panel("publish", c.publish(l), c.publishNote(l), () => c.publishedDone(l), { fixed: publishExtra, facts: publishFacts, approving: run.purpose === "chargeback" })
            : open === "settle_approve" ? panel("settle_approve", c.settle(l), c.settleNote(l), () => c.settledDone(l), {
              approving: true, facts: [...runFacts, [c.colBearer(l), bearerLabel(l, run.pending?.bearer ?? "")], [c.colReference(l), <Id v={run.pending?.reference ?? ""} />], [c.colProposer(l), <Id v={run.pending?.proposer ?? ""} />]],
            })
            : open === "withdraw" ? panel("withdraw", c.withdraw(l), c.withdrawNote(l), () => c.withdrawnDone(l), {
              fields: [{ name: "reason", label: c.reason(l), kind: "select", options: ["entered_in_error", "operator"].map((value) => ({ value, label: withdrawReasonLabel(l, value) })) }],
            })
            : <Gated l={l} buttons={runButtons} onOpen={setOpen} />}
        </div>
      )}
    </section>
  );
}
