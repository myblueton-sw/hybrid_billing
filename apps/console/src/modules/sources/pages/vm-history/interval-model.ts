import type { Locale } from "../../../../shared/types";
import { AdminError, type CommandId, type Outcome } from "../../../../service/admin";
import type { Pending, Rights } from "./api";
import { ic, type IKey } from "./interval-copy";

export type Step = "propose" | "approve" | "withdraw";
export const commandOf = (step: Step): CommandId => `vmhistory.aggregate_${step}`;
export const sourceTarget = (source: string) => "vm-source:" + source;

const assetPattern = /^[A-Za-z0-9._:@/-]{1,256}$/;
export const validAsset = (v: string) => assetPattern.test(v);

export function validDay(v: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(v)) return false;
  const at = new Date(v + "T00:00:00Z");
  return !Number.isNaN(at.getTime()) && at.toISOString().slice(0, 10) === v;
}

export function proposalIdFor(day: string, random: () => number = Math.random): string {
  const hex = Array.from({ length: 6 }, () => Math.floor(random() * 16).toString(16)).join("");
  return "agg-" + day + "-" + hex;
}

export const shortDigest = (digest: string) => (digest.length > 12 ? digest.slice(0, 12) + "…" : digest);

export type Offer = { step: "approve" | "withdraw" | null; own: boolean; why: IKey | null };

export function offerFor(p: Pick<Pending, "proposer">, me: string, rights: Rights): Offer {
  const own = !!me && p.proposer === me;
  if (!rights.approve) return { step: null, own, why: own ? "withdrawNeeds" : "approveNeeds" };
  return { step: own ? "withdraw" : "approve", own, why: null };
}

export function refusalKey(step: Step, err: unknown): IKey | null {
  if (!(err instanceof AdminError)) return null;
  switch (err.code) {
    case "approval_stale": return "stale";
    case "self_approval_denied": return "self";
    case "invalid_stage": return step === "approve" ? "stageApprove" : step === "withdraw" ? "stageWithdraw" : "stagePropose";
    case "prerequisite_failed": return "limit";
    case "revision_conflict": return "conflict";
    case "permission_denied": return "denied";
    case "dependency_unavailable": return "busy";
    case "invalid_request": return "invalid";
    default: return null;
  }
}

export function finalRefusal(step: Step, err: unknown): boolean {
  const key = refusalKey(step, err);
  return key === "stale" || key === "self" || key === "stageApprove" || key === "stageWithdraw" || key === "denied";
}

export function doneText(l: Locale, step: Step, out: Outcome, subject: { proposal: string; asset: string; day: string }): string {
  const f = out.fields;
  const state = f.state || out.state;
  const id = f.proposal || subject.proposal;
  if (step === "propose" && state === "proposed") return ic(l, "proposed", { id });
  if (step === "approve" && state === "approved") return ic(l, "approved", { asset: subject.asset, day: subject.day });
  if (step === "approve" && state === "closed") return ic(l, "closed");
  if (step === "withdraw" && state === "withdrawn") return ic(l, "withdrawn", { id });
  return ic(l, "otherState", { state });
}
