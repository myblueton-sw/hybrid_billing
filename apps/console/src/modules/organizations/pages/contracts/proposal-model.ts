import type { ContractActionKey, ContractDetail, ContractPolicyPage, ContractProposal, EligibilityRow, PolicyVersion } from "../../../../service/contracts";
import { actionOf, addDays, evidenceRight, horizonDays, lifecycles, offered, operateRight, permitted, validDay } from "./live-model";

export const approveRight = "approve_contract_changes";
export const proposalKinds = ["settle", "change", "policy", "terms", "start"] as const;
export type ProposalKind = (typeof proposalKinds)[number];
export type Decision = "approve" | "withdraw";

export function decisionCommand(kind: ProposalKind, decision: Decision): string {
  return "contract." + kind + "_" + decision;
}

function known(kind: string): kind is ProposalKind {
  return (proposalKinds as readonly string[]).includes(kind);
}

function complete(p: ContractProposal): boolean {
  if (p.state !== "proposed" || p.digest === "" || !known(p.kind)) return false;
  if (p.kind === "settle") return p.settle !== null;
  if (p.kind === "change") return p.change !== null;
  if (p.kind === "policy") return p.policy !== null;
  if (p.kind === "start") return p.start !== null;
  return true;
}

export function pendingProposals(detail: ContractDetail | null): ContractProposal[] {
  const rank = (p: ContractProposal) => proposalKinds.indexOf(p.kind as ProposalKind);
  return (detail?.proposals ?? []).filter(complete).sort((a, b) => rank(a) - rank(b));
}

export function unreadableProposals(detail: ContractDetail | null): number {
  return (detail?.proposals ?? []).filter((p) => p.state === "proposed" && !complete(p)).length;
}

export function pendingOf(detail: ContractDetail | null, kind: ProposalKind): ContractProposal | undefined {
  return pendingProposals(detail).find((p) => p.kind === kind);
}

export function decisionsFor(p: ContractProposal): Decision[] {
  const out: Decision[] = [];
  if (p.viewer_may_approve) out.push("approve");
  if (p.viewer_may_withdraw) out.push("withdraw");
  return out;
}

export function waitingOnViewer(detail: ContractDetail | null): ContractProposal[] {
  return pendingProposals(detail).filter((p) => p.viewer_may_approve);
}

export type EligibilityDiff = { gained: EligibilityRow[]; lost: EligibilityRow[]; unchanged: number };

export function eligibilityDiff(p: ContractProposal): EligibilityDiff {
  const rows = p.terms.components;
  return { gained: rows.filter((r) => r.change === "gained"), lost: rows.filter((r) => r.change === "lost"), unchanged: rows.filter((r) => r.change !== "gained" && r.change !== "lost").length };
}

export type ActionView = { usable: boolean; blocker: string; hint: string; grace: string };

export function actionView(detail: ContractDetail | null, key: ContractActionKey): ActionView {
  if (!permitted(detail, key)) return { usable: false, blocker: "no_right", hint: "", grace: "" };
  const a = actionOf(detail, key);
  return { usable: offered(a, lifecycles.includes(key)), blocker: a.blocked, hint: a.hint ?? "", grace: a.grace_until ?? "" };
}

export type ProposeKind = "change" | "policy";

export function proposeBlocker(detail: ContractDetail | null, kind: ProposeKind): string {
  if (!detail || detail.viewer_rights[operateRight] !== true) return "no_right";
  if (detail.contract.voided === true) return "voided";
  if (detail.contract.voided === null || !detail.revision) return "unknown";
  if (detail.contract.settlement === "settled") return "settled";
  if (pendingOf(detail, kind)) return "proposal_pending";
  return "";
}

export const suspendedRules = ["bill_suspended", "skip_suspended"];
export const remainders = ["credit_on_approval", "no_refund"];
export const cycles = ["monthly", "quarterly"];
export const maxGraceDays = 366;

export function periodStart(day: string, cycle: string): boolean {
  if (!validDay(day) || !day.endsWith("-01")) return false;
  return cycle === "monthly" || (cycle === "quarterly" && ["01", "04", "07", "10"].includes(day.slice(5, 7)));
}

export type ChangeValues = { from: string; revision: string; term_end: string; rationale: string };
export type PolicyValues = { from: string; suspended: string; remainder: string; grace_days: string; billing_cycle: string; rationale: string };

export function changeProblems(v: ChangeValues, today: string, revisions: number[]): Record<string, string> {
  const out: Record<string, string> = {};
  const horizon = validDay(today) ? addDays(today, horizonDays) : "";
  if (!validDay(v.from)) out.from = "format";
  else if (v.from < today) out.from = "past";
  else if (horizon && v.from > horizon) out.from = "horizon";
  if (v.revision && !revisions.includes(Number(v.revision))) out.revision = "unknown";
  if (!v.revision && !v.term_end) out.revision = "nothing";
  if (v.term_end) {
    if (!validDay(v.term_end)) out.term_end = "format";
    else if (validDay(v.from) && v.term_end <= v.from) out.term_end = "order";
    else if (horizon && v.term_end > horizon) out.term_end = "horizon";
  }
  return out;
}

export function policyProblems(v: PolicyValues, today: string): Record<string, string> {
  const out: Record<string, string> = {};
  const horizon = validDay(today) ? addDays(today, horizonDays) : "";
  if (!cycles.includes(v.billing_cycle)) out.billing_cycle = "choose";
  if (!validDay(v.from)) out.from = "format";
  else if (v.from <= today) out.from = "past";
  else if (horizon && v.from > horizon) out.from = "horizon";
  else if (!out.billing_cycle && !periodStart(v.from, v.billing_cycle)) out.from = v.billing_cycle === "quarterly" ? "quarter" : "month";
  if (!suspendedRules.includes(v.suspended)) out.suspended = "choose";
  if (!remainders.includes(v.remainder)) out.remainder = "choose";
  const n = Number(v.grace_days);
  if (!/^\d{1,3}$/.test(v.grace_days) || String(n) !== v.grace_days || n > maxGraceDays) out.grace_days = "range";
  return out;
}

export function changeBody(contract: string, v: ChangeValues): Record<string, string> {
  const out: Record<string, string> = { contract, from: v.from };
  if (v.revision) out.revision = v.revision;
  if (v.term_end) out.term_end = v.term_end;
  return out;
}

export function policyBody(contract: string, v: PolicyValues): Record<string, string> {
  return { contract, from: v.from, day_basis: "actual_days", suspended: v.suspended, remainder: v.remainder, grace_days: v.grace_days, billing_cycle: v.billing_cycle };
}

export function nextPeriodStart(today: string, cycle: string): string {
  if (!validDay(today)) return "";
  let day = today.slice(0, 8) + "01";
  for (let i = 0; i < 13; i++) {
    const d = new Date(day + "T00:00:00Z");
    d.setUTCMonth(d.getUTCMonth() + 1);
    day = d.toISOString().slice(0, 10);
    if (periodStart(day, cycle)) return day;
  }
  return "";
}

export function policyDefaults(current: PolicyVersion | null, today: string): PolicyValues {
  const cycle = current && cycles.includes(current.billing_cycle) ? current.billing_cycle : "monthly";
  return {
    from: nextPeriodStart(today, cycle),
    suspended: current && suspendedRules.includes(current.suspended) ? current.suspended : "bill_suspended",
    remainder: current && remainders.includes(current.remainder) ? current.remainder : "no_refund",
    grace_days: current && current.grace_days !== null ? String(current.grace_days) : "60",
    billing_cycle: cycle,
    rationale: "",
  };
}

export type PolicyList = { versions: PolicyVersion[]; next: string; count: number | null; inForce: PolicyVersion | null; revision: string };

export function policyMerge(list: PolicyList | null, page: ContractPolicyPage): PolicyList {
  if (!list) return { versions: page.versions, next: page.next, count: page.count, inForce: page.in_force, revision: page.revision };
  const seen = new Set(list.versions.map((v) => v.from));
  return { ...list, versions: [...list.versions, ...page.versions.filter((v) => !seen.has(v.from))], next: page.next, count: page.count, revision: page.revision };
}

export function restartsPaging(code: string, fields: string[]): boolean {
  return code === "revision_conflict" && fields.includes("after");
}

export function shownText(list: PolicyList): { n: number; end: boolean } {
  return { n: list.versions.length, end: list.next === "" };
}

export const contractRights = [operateRight, evidenceRight, approveRight] as const;

export function rightsHeld(detail: ContractDetail | null): { right: string; held: boolean }[] {
  return contractRights.map((right) => ({ right, held: detail?.viewer_rights[right] === true }));
}

export function viewOnly(detail: ContractDetail | null): boolean {
  return rightsHeld(detail).every((r) => !r.held);
}

export function proposeOffer(detail: ContractDetail | null, kind: ProposeKind): "hidden" | "blocked" | "offered" {
  const blocker = proposeBlocker(detail, kind);
  if (!blocker) return "offered";
  return viewOnly(detail) ? "hidden" : "blocked";
}

export function shortDigest(digest: string): string {
  return digest.length > 12 ? digest.slice(0, 12) + "…" : digest;
}

export function proposalSequence(p: ContractProposal): number | null {
  if (p.kind === "change") return p.change?.contract_sequence ?? null;
  if (p.kind === "policy") return p.policy?.contract_sequence ?? null;
  if (p.kind === "settle") return p.settle?.contract_sequence ?? null;
  return null;
}

export function outOfDate(p: ContractProposal, detail: ContractDetail | null): boolean {
  const pinned = proposalSequence(p);
  const now = detail?.contract.sequence ?? null;
  return pinned !== null && now !== null && pinned !== now;
}

export function withCycle(v: PolicyValues, cycle: string, today: string, fromTouched: boolean): PolicyValues {
  return { ...v, billing_cycle: cycle, from: fromTouched ? v.from : nextPeriodStart(today, cycle) };
}
