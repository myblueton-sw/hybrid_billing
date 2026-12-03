import { forwardRef, type ReactNode, type Ref } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, type Outcome } from "../../../../service/admin";
import { useRead } from "../../../../shared/preservation/parts";
import type { DocumentKey, ReconcileReads } from "./api";
import { refusalText } from "./copy";
import { cc } from "./command-copy";
import { ac, approvalCauses, conflictKey, doneWord, whyKey } from "./approval-copy";
import { approvalItem, approvalRefusalOf, approvalResultOf, flowOf, stepOf, type ApprovalKind, type ApprovalOffer } from "./approval-model";
import { CodeLine, Marked } from "./parts";

export type Subject = { run?: string; document?: string; from?: number; to?: number; version?: number };

export function approvalDone(l: Locale, kind: ApprovalKind, out: Outcome, s: Subject): string {
  const f = out.fields;
  const flow = flowOf(kind);
  const values = { run: f.run || s.run || "", document: f.document || s.document || "", from: f.from || String(s.from ?? ""), to: f.to || String(s.to ?? ""), version: f.version || String(s.version ?? "") };
  switch (approvalResultOf(kind, out)) {
    case "lostRight":
      return ac(l, "lostRight", { done: ac(l, doneWord[flow]) });
    case "proposed":
      return ac(l, flow === "void" ? "voidProposed" : flow === "correction" ? "correctionProposed" : "profileProposed", values);
    case "withdrawn":
      return ac(l, flow === "void" ? "voidWithdrawn" : flow === "correction" ? "correctionWithdrawn" : "profileWithdrawn", values);
    case "voided":
      return ac(l, "voided", values);
    case "approved": {
      const voided = (f.voided ?? "").split(",").filter(Boolean);
      return voided.length ? ac(l, "correctionApproved", { ...values, voided: voided.join(", ") }) : ac(l, "correctionApprovedNone", values);
    }
    case "active":
      return ac(l, "profileActive", values);
    case "other":
      return ac(l, "otherState", { state: f.state || out.state || "" });
  }
}

export function approvalCodes(out: Outcome, s: Subject): string[] {
  const f = out.fields;
  const r = (v: string | number | undefined) => (v === undefined || v === "" ? "" : "r" + v);
  return [f.run || s.run || "", f.document || s.document || "", r(f.from || s.from), r(f.to || s.to), f.version || s.version ? "v" + (f.version || s.version) : "", ...(f.voided ?? "").split(","), out.fields.reason ?? ""];
}

export type Pending = { proposer: string; detail?: string[] } | null;

export function FreshProposal({ l, load, name }: { l: Locale; load: () => Promise<Pending>; name: string }) {
  const fresh = useRead(load, "fresh-proposal:" + name);
  if (fresh.read.state === "loading") return <p className="rs-note" role="status">{cc(l, "freshLoading")}</p>;
  const body = fresh.read.state === "error" ? ac(l, "freshFailed") : fresh.read.data ? <Marked text={ac(l, "freshPending", { who: fresh.read.data.proposer })} codes={[fresh.read.data.proposer]} /> : ac(l, "freshNone");
  return (
    <div className="rs-fresh" data-fresh-proposal={name}>
      <h5>{ac(l, "freshProposal")}</h5>
      <p>{body}</p>
      {fresh.read.state === "ready" && fresh.read.data?.detail && <p>{ac(l, "freshProfile")}<CodeLine v={fresh.read.data.detail[0]} /><CodeLine v={fresh.read.data.detail[1]} /></p>}
    </div>
  );
}

export const pendingOf = {
  void: (reads: Pick<ReconcileReads, "run">, run: string) => async (): Promise<Pending> => { const d = await reads.run(run); return d.kind === "live" ? d.pendingVoid : null; },
  correction: (reads: Pick<ReconcileReads, "document">, k: DocumentKey) => async (): Promise<Pending> => (await reads.document(k)).pending,
  profile: (reads: Pick<ReconcileReads, "profile">) => async (): Promise<Pending> => {
    const p = (await reads.profile()).pending;
    return p && { proposer: p.proposer, detail: ["v" + p.version, p.bases.join(",")] };
  },
};

export function describeApproval(l: Locale, kind: ApprovalKind, fresh: ReactNode, values: Record<string, string | number> = {}): (err: unknown) => ReactNode {
  return (err) => {
    const refusal = approvalRefusalOf(err);
    if (!refusal || !(err instanceof AdminError)) return "";
    const code = err.code || err.failure;
    switch (refusal) {
      case "stage":
        return <><p>{cc(l, "stageLead", { code })}</p><ul className="rs-causes">{approvalCauses(l, kind).map((c) => <li key={c}>{c}</li>)}</ul>{fresh}</>;
      case "stale":
        return <><p>{ac(l, kind === "profileApprove" ? "staleProfile" : "stale", { code })}</p>{fresh}</>;
      case "self":
        return ac(l, "self", { code });
      case "conflict": {
        const key = conflictKey[kind];
        if (kind === "profileWithdraw") return <><p>{ac(l, "profileWithdrawConflict", { code })}</p>{fresh}</>;
        return key ? ac(l, key, { code, ...values }) : "";
      }
      case "busy":
        return <><p>{cc(l, "busy", { code })}</p>{fresh}</>;
      case "limit":
        return cc(l, "limit", { code });
      case "invalid":
        return cc(l, "invalid", { code });
    }
  };
}

export function blockedText(l: Locale, offer: Extract<ApprovalOffer, { state: "blocked" }>): ReactNode {
  const flow = flowOf(offer.kind) === "void" ? "void" : "correction";
  const text = ac(l, flow === "void" ? "voidBlocked" : "correctionBlocked", { run: offer.run, revision: offer.revision, code: offer.code, reason: refusalText(l, flow, offer.code, offer.revision) });
  return <Marked text={text} codes={[offer.run, "r" + offer.revision, offer.code]} />;
}

export function FlowLead({ l, offers }: { l: Locale; offers: ApprovalOffer[] }) {
  return offers.some((o) => o.state === "offer") ? <p className="rs-note">{ac(l, "twoPersonLead")}</p> : null;
}

export const panelId = (kind: ApprovalKind) => "rs-panel-" + kind;

type RowProps = { l: Locale; offer: ApprovalOffer; open: boolean; onToggle: () => void; children?: ReactNode };

export const ApprovalRow = forwardRef(function ApprovalRow({ l, offer, open, onToggle, children }: RowProps, ref: Ref<HTMLButtonElement>) {
  const kind = offer.kind;
  const reasonId = "rs-why-" + kind;
  const label = ac(l, kind);
  return (
    <li className="rs-action" data-review-item={approvalItem[kind]} data-offer={offer.state === "offer" ? "yes" : offer.state === "blocked" ? "blocked" : "no"} data-step={stepOf(kind)}>
      {offer.state === "offer" ? (
        <button ref={ref} type="button" className="live-secondary rs-button" aria-expanded={open} aria-controls={open ? panelId(kind) : undefined} onClick={onToggle}>{label}</button>
      ) : offer.state === "blocked" ? (
        <>
          <button type="button" className="live-secondary rs-button" aria-disabled="true" aria-describedby={reasonId}>{label}</button>
          <p id={reasonId} className="rs-blocked">{blockedText(l, offer)}</p>
        </>
      ) : (
        <p><span className="rs-action-name">{label}</span>: {ac(l, whyKey[offer.why], { who: offer.who })}</p>
      )}
      {open && offer.state === "offer" && <div id={panelId(kind)}>{children}</div>}
    </li>
  );
});

export function ApprovalList({ l, offers, opened, onToggle, panel, buttons }: {
  l: Locale; offers: ApprovalOffer[]; opened: ApprovalKind | null; onToggle: (kind: ApprovalKind) => void; panel: (kind: ApprovalKind) => ReactNode;
  buttons?: Partial<Record<ApprovalKind, Ref<HTMLButtonElement>>>;
}) {
  return (
    <ul className="rs-actions rs-approvals">
      {offers.map((o) => (
        <ApprovalRow key={o.kind} ref={buttons?.[o.kind]} l={l} offer={o} open={opened === o.kind} onToggle={() => onToggle(o.kind)}>{opened === o.kind && panel(o.kind)}</ApprovalRow>
      ))}
    </ul>
  );
}
