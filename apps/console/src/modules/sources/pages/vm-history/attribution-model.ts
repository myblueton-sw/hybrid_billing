import type { Locale } from "../../../../shared/types";
import { AdminError, type CommandId, type Outcome } from "../../../../service/admin";
import type { AttributionDay, EnergyUse, HeldRecord, Rights, Uses } from "./api";
import { ac, type AKey } from "./attribution-copy";
import { validDay } from "./interval-model";

export type BillStep = "record" | "take" | "release";
const commandIds: Record<BillStep, CommandId> = { record: "vmhistory.attribution_record", take: "vmhistory.energy_take", release: "vmhistory.energy_release" };
export const billCommandOf = (step: BillStep): CommandId => commandIds[step];

const dayMs = 86_400_000;
export const maxDays = 31;

export type RangeProblem = { host?: AKey; first?: AKey; last?: AKey };
export function rangeProblems(host: string, first: string, last: string, validHost: (v: string) => boolean): RangeProblem {
  const out: RangeProblem = {};
  if (!validHost(host)) out.host = "hostError";
  if (!validDay(first)) out.first = "dayError";
  if (!validDay(last)) out.last = "dayError";
  else if (!out.first) {
    const span = (Date.parse(last + "T00:00:00Z") - Date.parse(first + "T00:00:00Z")) / dayMs;
    if (span < 0 || span >= maxDays) out.last = "rangeError";
  }
  return out;
}

export function recordIdFor(day: string, random: () => number = Math.random): string {
  return "attr-" + day + "-" + Array.from({ length: 6 }, () => Math.floor(random() * 16).toString(16)).join("");
}

export type UseCell =
  | { kind: "notRecorded" } | { kind: "none" } | { kind: "waiting" } | { kind: "taken"; use: string } | { kind: "takenElsewhere" } | { kind: "stale"; use: string } | { kind: "unknown" };

export type RowAction = { step: BillStep; again?: boolean; use?: string; why: AKey | null } | null;

export type Row = { held: HeldRecord | null; current: boolean; use: UseCell; action: RowAction };

const temporary = new Set(["collection_running", "dependency_unavailable"]);

export function useCellOf(held: HeldRecord, source: string, uses: Uses | null): UseCell {
  if (!held.useExpected) return { kind: "none" };
  if (!uses) return { kind: "unknown" };
  const mine = uses.unreconciled.filter((u) => u.source === source && u.record === held.id);
  const stale = mine.find((u) => u.standing === "energy_stale");
  if (stale) return { kind: "stale", use: stale.use };
  if (mine.some((u) => u.standing === "use_pending")) return { kind: "waiting" };
  const active = uses.uses.find((u) => u.state === "active" && u.source === source && u.record === held.id);
  if (active) return { kind: "taken", use: active.id };
  return uses.total > uses.unreconciled.length ? { kind: "unknown" } : { kind: "takenElsewhere" };
}

export function rowOf(day: AttributionDay, source: string, uses: Uses | null, rights: Rights): Row {
  const held = day.record ?? day.frozen;
  const right = rights.record ? null : "whyRight";
  if (!held) return { held, current: false, use: { kind: "notRecorded" }, action: { step: "record", why: right ?? (day.blockers.length ? "whyBlocked" : null) } };
  const use = useCellOf(held, source, uses);
  if (day.frozen) {
    const standing = day.frozen.standing || day.standing;
    if (standing === "superseded_pending") return { held, current: false, use, action: { step: "record", again: true, why: right } };
    if (temporary.has(standing)) return { held, current: false, use, action: { step: "record", again: true, why: right ?? "whyWait" } };
    return { held, current: false, use, action: use.kind === "stale" ? { step: "release", use: use.use, why: right } : null };
  }
  if (use.kind === "waiting") return { held, current: true, use, action: { step: "take", why: right } };
  if (use.kind === "taken" || use.kind === "stale") return { held, current: true, use, action: { step: "release", use: use.use, why: right } };
  return { held, current: true, use, action: null };
}

export const releasable = (u: EnergyUse) => u.state === "active";

export function billRefusalKey(step: BillStep, err: unknown): AKey | null {
  if (!(err instanceof AdminError)) return null;
  const by = (record: AKey, take: AKey, release: AKey) => (step === "record" ? record : step === "take" ? take : release);
  switch (err.code) {
    case "evidence_stale": return "stale";
    case "invalid_stage": return by("stageRecord", "stageTake", "stageRelease");
    case "prerequisite_failed": return "limit";
    case "revision_conflict": return "conflict";
    case "permission_denied": return "denied";
    case "dependency_unavailable": return by("busyRecord", "busyTake", "busyRelease");
    case "invalid_request": return "invalid";
    default: return null;
  }
}

export function billFinal(step: BillStep, err: unknown): boolean {
  const key = billRefusalKey(step, err);
  return key === "stale" || key === "denied" || key === "stageRecord" || key === "stageTake" || key === "stageRelease";
}

export function billDoneText(l: Locale, step: BillStep, out: Outcome, subject: { record: string; use: string }): string {
  const f = out.fields;
  const state = f.state || out.state;
  const record = f.record || subject.record, use = f.use || subject.use;
  if (step === "record" && state === "use_pending") return ac(l, "recordedPending", { record, code: f.use_refused || "dependency_unavailable" });
  if (step === "record" && state === "recorded") return f.use_expected === "false" ? ac(l, "recordedOff", { record }) : ac(l, "recordedTaken", { record });
  if (step === "take" && state === "taken") return ac(l, "taken", { use });
  if (step === "release" && state === "released") return ac(l, "released", { use });
  return ac(l, "otherState", { state });
}
