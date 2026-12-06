import type { BundleDetail, BundleRow, Instance, ItemRow, Paging } from "./api";

export const pageSize = 25;
export const maxRationaleBytes = 256;
export const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;
export const recordableGapReasons = ["capture_failed", "emergency_revocation", "received_after_end"] as const;
export const releaseReasons = ["matter_closed", "placed_in_error", "operator"] as const;
export const purgeReasons = ["retention_ended", "operator"] as const;
export const deleteReasons = ["retention_ended", "wrong_registration", "operator"] as const;
export const evidenceRoles = [
  "source_original", "input_manifest", "mapping", "attribution", "policy", "fx", "engine", "module", "result", "document", "source_extraction", "extraction_verification",
] as const;
export const restrictKinds = ["engine", "module"] as const;
export const declaredAssurance = "declared, not enforced";

export type PreservationCommand =
  | "preservation.place_hold" | "preservation.propose_release" | "preservation.approve" | "preservation.withdraw" | "preservation.extend" | "preservation.propose_shorten"
  | "preservation.purge" | "preservation.delete_artifact" | "preservation.restrict" | "preservation.record_gap" | "preservation.close_gap" | "preservation.reproduce";

export const twoPerson: ReadonlySet<string> = new Set<PreservationCommand>(["preservation.propose_release", "preservation.purge", "preservation.delete_artifact", "preservation.propose_shorten"]);

export const destructive: ReadonlySet<string> = new Set(["fx.policy_withdraw", "fx.snapshot_withdraw", "preservation.purge", "preservation.delete_artifact", "intake.source_abandon", "normalization.normalization_abandon", "normalization.normalization_discard"]);

export function mutating(command: string): boolean {
  return command !== "preservation.reproduce";
}

export const target = {
  bundle: (id: string) => "bundle:" + id,
  artifact: (id: string) => "artifact:" + id,
  hold: (id: string) => "hold:" + id,
  gap: (id: string) => "gap:" + id,
  proposal: (id: string) => "proposal:" + id,
  scope: "evidence-scope",
  gaps: "evidence-gaps",
  versions: "evidence-versions",
};

export function validTarget(t: string): boolean {
  return t.length <= 128 && idPattern.test(t);
}

export type Verification = "product_copy" | "declared" | "unverified" | "unknown";

export function verificationOf(i: Instance): Verification {
  if (i.verification === "product_copy" && i.custody === "product") return "product_copy";
  if (i.verification === declaredAssurance || (i.store_kind === "local_fs" && i.verification !== "unverified")) return "declared";
  if (i.verification === "unverified") return "unverified";
  return "unknown";
}

export function storeVerification(s: { kind: string; verification: string }, assurance: string): Verification {
  if (s.kind === "product" && s.verification === "product_copy") return "product_copy";
  if (s.verification === "unverified") return "unverified";
  if (s.kind === "local_fs" || (assurance !== "" && s.verification === assurance) || s.verification === declaredAssurance) return "declared";
  return "unknown";
}

export const knownLossReasons = ["expired", "deleted", "access_revoked", "corrupted", "verification_withdrawn"] as const;

export function lossReasonOf(code: string): string {
  return (knownLossReasons as readonly string[]).includes(code) ? code : code ? "other" : "";
}

export type BlockReason = "evidence_hold" | "retention_hold" | "retention_hold_unknown" | "retention_period";

export function blockReasons(row: BundleRow, detail: Pick<BundleDetail, "retention_holds"> | null): BlockReason[] | null {
  if (row.state !== "confirmed" || !row.protected) return [];
  const out: BlockReason[] = [];
  if (row.holds > 0) out.push("evidence_hold");
  if (detail === null) return out.length > 0 ? out : null;
  if (detail.retention_holds === "held") out.push("retention_hold");
  if (detail.retention_holds === "unknown") out.push("retention_hold_unknown");
  if (out.length === 0) out.push("retention_period");
  return out;
}

export type BundleActions = { hold: boolean; extend: boolean; purge: boolean; shorten: boolean; reproduce: boolean };

export function bundleActions(b: BundleRow & Partial<Pick<BundleDetail, "superseded_reason">>): BundleActions {
  const confirmed = b.state === "confirmed";
  return {
    hold: confirmed,
    extend: confirmed,
    purge: confirmed && !b.protected,
    shorten: confirmed && b.holds === 0 && b.superseded_reason === "confirmed_in_error",
    reproduce: confirmed,
  };
}

export function downloadable(item: ItemRow): boolean {
  return item.state === "registered" && item.instances.some((i) => !i.lost && (i.custody === "product" || i.verified_until !== ""));
}

export function nextAfter(p: Paging): number | null {
  return p.next !== null && p.next > p.after ? p.next : null;
}

export function previousAfter(p: Paging, limit = pageSize): number | null {
  return p.after > 0 ? Math.max(0, p.after - limit) : null;
}

export function utf8Bytes(s: string): number {
  return new TextEncoder().encode(s).length;
}

export type RationaleProblem = "" | "missing" | "long";

export function rationaleProblem(v: string): RationaleProblem {
  const t = v.trim();
  return !t ? "missing" : utf8Bytes(t) > maxRationaleBytes ? "long" : "";
}

export function idProblem(v: string, required = true): "" | "missing" | "invalid" {
  const t = v.trim();
  if (!t) return required ? "missing" : "";
  return idPattern.test(t) ? "" : "invalid";
}

export function untilProblem(v: string, now: Date): "" | "missing" | "invalid" | "past" {
  if (!v) return "missing";
  const at = Date.parse(v);
  if (Number.isNaN(at)) return "invalid";
  return at <= now.getTime() ? "past" : "";
}

export function untilValue(local: string): string {
  const at = new Date(local);
  return Number.isNaN(at.getTime()) ? "" : at.toISOString().replace(/\.\d{3}Z$/, "Z");
}

export type Refusal = "self" | "stale" | "refused" | "stage" | "invalid" | "denied" | "conflict" | "busy" | "unauthenticated" | "limited" | "other";

export function refusalOf(failure: string): Refusal {
  switch (failure) {
    case "self": case "refused": case "stage": case "invalid": case "denied": case "conflict": case "busy": case "unauthenticated": case "limited":
      return failure;
    case "approval_stale":
      return "stale";
    default:
      return "other";
  }
}

export function canDecide(p: { state: string; proposer: string }, me: string): { approve: boolean; withdraw: boolean } {
  const pending = p.state === "pending";
  return { approve: pending && p.proposer !== me, withdraw: pending && p.proposer === me };
}

export function holdScope(h: { customer: string; period: string; bundles: string[] }): "scope" | "bundles" {
  return h.customer && h.period ? "scope" : "bundles";
}

export type NoticeEvent = { kind: "open" } | { kind: "refused" } | { kind: "done"; text: string };

export function noticeAfter(current: string, event: NoticeEvent): string {
  return event.kind === "done" ? event.text : event.kind === "open" || event.kind === "refused" ? "" : current;
}

export function sectionOf(view: string): "bundles" | "originals" | "gaps" | "stores" {
  return view === "documents" ? "originals" : view === "validation" ? "gaps" : view === "retention" ? "stores" : "bundles";
}

export function withoutRefusedPrefix(text: string): string {
  const rest = text.replace(/^(Refused|거부됨|مرفوض)\s*:\s*/u, "");
  return rest === text ? text : rest.charAt(0).toLocaleUpperCase("en-US") + rest.slice(1);
}
