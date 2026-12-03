import { AdminError, type CommandId, type Outcome } from "../../../../service/admin";
import type { DocumentRevisions, LiveRun, Profile, Rights } from "./api";

export const approvalKinds = [
  "voidPropose", "voidApprove", "voidWithdraw", "correctionPropose", "correctionApprove", "correctionWithdraw", "profilePropose", "profileApprove", "profileWithdraw",
] as const;
export type ApprovalKind = (typeof approvalKinds)[number];
export type Flow = "void" | "correction" | "profile";

export const flowOf = (kind: ApprovalKind): Flow => (kind.startsWith("void") ? "void" : kind.startsWith("correction") ? "correction" : "profile");
export const stepOf = (kind: ApprovalKind): "propose" | "approve" | "withdraw" => (kind.endsWith("Propose") ? "propose" : kind.endsWith("Approve") ? "approve" : "withdraw");

export const approvalCommand = {
  voidPropose: "reconciliation_void_propose", voidApprove: "reconciliation_void_approve", voidWithdraw: "reconciliation_void_withdraw",
  correctionPropose: "document_revision_correct_propose", correctionApprove: "document_revision_correct_approve", correctionWithdraw: "document_revision_correct_withdraw",
  profilePropose: "reconcile_profile_propose", profileApprove: "reconcile_profile_approve", profileWithdraw: "reconcile_profile_withdraw",
} as const satisfies Record<ApprovalKind, string>;

export const approvalId = (kind: ApprovalKind): CommandId => `reconciliation.${approvalCommand[kind]}`;

export const approvalItem: Record<ApprovalKind, string> = {
  voidPropose: "S06:recon:action:void-propose", voidApprove: "S06:recon:action:void-approve", voidWithdraw: "S06:recon:action:void-withdraw",
  correctionPropose: "S06:recon:action:correction-propose", correctionApprove: "S06:recon:action:correction-approve", correctionWithdraw: "S06:recon:action:correction-withdraw",
  profilePropose: "S06:recon:action:profile-propose", profileApprove: "S06:recon:action:profile-approve", profileWithdraw: "S06:recon:action:profile-withdraw",
};

export const voidReason = "operator";

export type ApprovalWhy = "noApproveRight" | "proposedByYou" | "notProposer" | "runVoided" | "firstRevision" | "noActiveProfile";
export type ApprovalOffer =
  | { kind: ApprovalKind; state: "offer" }
  | { kind: ApprovalKind; state: "blocked"; code: string; revision: number; run: string }
  | { kind: ApprovalKind; state: "text"; why: ApprovalWhy; who: string };

const offer = (kind: ApprovalKind): ApprovalOffer => ({ kind, state: "offer" });
const text = (kind: ApprovalKind, why: ApprovalWhy, who = ""): ApprovalOffer => ({ kind, state: "text", why, who });

function decisions(approve: ApprovalKind, withdraw: ApprovalKind, proposer: string, me: string, rights: Rights | null): ApprovalOffer[] {
  if (rights && !rights.approve) return [text(approve, "noApproveRight"), text(withdraw, "noApproveRight")];
  return [me && me === proposer ? text(approve, "proposedByYou") : offer(approve), me && me !== proposer ? text(withdraw, "notProposer", proposer) : offer(withdraw)];
}

export function voidOffers(d: LiveRun, rights: Rights | null, me: string): ApprovalOffer[] {
  const pending = d.pendingVoid;
  if (!pending) {
    if (rights && !rights.approve) return [text("voidPropose", "noApproveRight")];
    const first = d.refusals.void[0];
    return [first ? { kind: "voidPropose", state: "blocked", code: first, revision: d.revision, run: d.run } : offer("voidPropose")];
  }
  const [approve, withdraw] = decisions("voidApprove", "voidWithdraw", pending.proposer, me, rights);
  return [approve.state === "offer" && d.state === "voided" ? text("voidApprove", "runVoided") : approve, withdraw];
}

export type CorrectionRange = { from: number; to: number[]; blocking: { code: string; revision: number; run: string } | null; incomplete: boolean };

export function correctionRange(doc: DocumentRevisions): CorrectionRange {
  const from = doc.currentRevision;
  const incomplete = doc.blockers.total > doc.blockers.runs.length;
  const top = doc.blockers.runs.filter((b) => b.revision >= from && b.reasons.length > 0).sort((a, b) => b.revision - a.revision || a.run.localeCompare(b.run))[0];
  if (top) return { from, to: [], blocking: { code: top.reasons[0], revision: top.revision, run: top.run }, incomplete };
  const floor = Math.max(1, ...doc.blockers.runs.map((b) => b.revision));
  const to: number[] = [];
  for (let n = from - 1; n >= floor; n--) to.push(n);
  return { from, to, blocking: null, incomplete };
}

export function correctionOffers(doc: DocumentRevisions, rights: Rights | null, me: string): ApprovalOffer[] {
  const pending = doc.pending;
  if (!pending) {
    if (rights && !rights.approve) return [text("correctionPropose", "noApproveRight")];
    if (doc.currentRevision < 2) return [text("correctionPropose", "firstRevision")];
    const range = correctionRange(doc);
    return [range.blocking ? { kind: "correctionPropose", state: "blocked", ...range.blocking } : offer("correctionPropose")];
  }
  return decisions("correctionApprove", "correctionWithdraw", pending.proposer, me, rights);
}

export function profileOffers(profile: Profile, rights: Rights | null, me: string): ApprovalOffer[] {
  if (!profile.pending) {
    if (rights && !rights.approve) return [text("profilePropose", "noApproveRight")];
    return [profile.active ? offer("profilePropose") : text("profilePropose", "noActiveProfile")];
  }
  return decisions("profileApprove", "profileWithdraw", profile.pending.proposer, me, rights);
}

export const knownBases = ["provider_document", "independent_price", "internal_cost"];

export function baseChoices(active: string[]): string[][] {
  const out: string[][] = [];
  for (let mask = 1; mask < 1 << knownBases.length; mask++) {
    const set = knownBases.filter((_, n) => mask & (1 << n));
    if (set.join(",") !== knownBases.filter((b) => active.includes(b)).join(",")) out.push(set);
  }
  return out.sort((a, b) => b.length - a.length || knownBases.indexOf(a[0]) - knownBases.indexOf(b[0]));
}

export type ApprovalRefusal = "stage" | "stale" | "self" | "conflict" | "limit" | "busy" | "invalid" | "";

export function approvalRefusalOf(e: unknown): ApprovalRefusal {
  if (!(e instanceof AdminError)) return "";
  switch (e.failure) {
    case "stage": return "stage";
    case "approval_stale": return "stale";
    case "self": return "self";
    case "conflict": return "conflict";
    case "refused": return "limit";
    case "busy": return "busy";
    case "invalid": return e.fields.length === 0 ? "invalid" : "";
    default: return "";
  }
}

export const finalRefusal = (e: unknown, kind?: ApprovalKind): boolean => ["stale", "self"].includes(approvalRefusalOf(e)) || (kind === "profileWithdraw" && approvalRefusalOf(e) === "conflict");

export type ApprovalResult = "lostRight" | "proposed" | "voided" | "approved" | "active" | "withdrawn" | "other";

export function approvalResultOf(kind: ApprovalKind, out: Outcome): ApprovalResult {
  const state = out.fields.state ?? "";
  if (state === "closed" && out.fields.reason === "requester_lost_right") return "lostRight";
  const step = stepOf(kind);
  if (step === "propose") return state === "proposed" ? "proposed" : "other";
  if (step === "withdraw") return state === "withdrawn" ? "withdrawn" : "other";
  const flow = flowOf(kind);
  if (flow === "void") return state === "voided" ? "voided" : "other";
  if (flow === "correction") return state === "approved" ? "approved" : "other";
  return state === "active" ? "active" : "other";
}

export const profileDecisionFields = (pending: { version: number; bases: string[] } | null): Record<string, string> =>
  ({ version: String(pending?.version ?? 0), bases: (pending?.bases ?? []).join(",") });

export type PendingShape = { proposer: string; proposed: string; reason?: string; from?: number; to?: number; version?: number; bases?: string[] } | null;

export const pendingSignature = (p: PendingShape): string =>
  p ? JSON.stringify([p.proposer, p.proposed, p.reason ?? "", p.from ?? 0, p.to ?? 0, p.version ?? 0, (p.bases ?? []).join(",")]) : "";

export class ProposalChanged extends Error {}

export function boundRevision<T>(read: () => Promise<T>, pendingOf: (data: T) => PendingShape, revisionOf: (data: T) => string, shown: PendingShape, onChanged: () => void): () => Promise<string> {
  return async () => {
    const data = await read();
    if (pendingSignature(pendingOf(data)) !== pendingSignature(shown)) {
      onChanged();
      throw new ProposalChanged();
    }
    return revisionOf(data);
  };
}
