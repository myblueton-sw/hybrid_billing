import type { Locale } from "../../../../shared/types";
import { AdminError, type CommandId, type Outcome } from "../../../../service/admin";
import type { Drafted, Excluded } from "./api";
import { shiftDecimal } from "./format";
import { validDay } from "./interval-model";
import { sc, type SKey } from "./statement-copy";

export type Kind = Drafted["kind"];
export const sealCommandOf = (kind: Kind): CommandId => (kind === "energy" ? "vmhistory.statement_seal" : "vmhistory.quantity_seal");

const dayMs = 86_400_000;

function offsetAt(t: number, zone: string): number {
  const parts = new Intl.DateTimeFormat("en-US", { timeZone: zone, hourCycle: "h23", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit" })
    .formatToParts(new Date(t));
  const n = (type: string) => Number(parts.find((p) => p.type === type)?.value ?? "0");
  return Date.UTC(n("year"), n("month") - 1, n("day"), n("hour"), n("minute"), n("second")) - t;
}

export function zoneMidnight(day: string, zone: string): string {
  const wall = Date.parse(day + "T00:00:00Z");
  let t = wall - offsetAt(wall, zone);
  t = wall - offsetAt(t, zone);
  return new Date(t).toISOString().replace(/\.\d{3}Z$/, "Z");
}

export function periodOf(first: string, last: string, zone: string): { from: string; to: string } {
  const next = new Date(Date.parse(last + "T00:00:00Z") + dayMs).toISOString().slice(0, 10);
  return { from: zoneMidnight(first, zone), to: zoneMidnight(next, zone) };
}

export type PrepareProblem = { organization?: SKey; first?: SKey; last?: SKey };
export function prepareProblems(organization: string, first: string, last: string): PrepareProblem {
  const out: PrepareProblem = {};
  if (!/^[A-Za-z0-9._:@/-]{1,256}$/.test(organization)) out.organization = "orgError";
  if (!validDay(first)) out.first = "dayError";
  if (!validDay(last)) out.last = "dayError";
  else if (!out.first && last < first) out.last = "orderError";
  return out;
}

export function statementIdFor(kind: Kind, day: string, random: () => number = Math.random): string {
  return (kind === "energy" ? "stmt-" : "qst-") + day + "-" + Array.from({ length: 6 }, () => Math.floor(random() * 16).toString(16)).join("");
}

const temporaryReasons: Record<Kind, string[]> = { energy: ["use_pending", "energy_unavailable"], quantity: ["quantity_unavailable"] };
export const blocks = (kind: Kind, e: Excluded) => e.reasons.some((r) => temporaryReasons[kind].includes(r));

export type Readiness = { ready: boolean; why: SKey | null; usePending: boolean };
export function readinessOf(d: Drafted, canSeal: boolean): Readiness {
  if (!canSeal) return { ready: false, why: "needsRight", usePending: false };
  const blocking = d.excluded.filter((e) => blocks(d.kind, e));
  const usePending = blocking.some((e) => e.reasons.includes("use_pending"));
  if (blocking.length) return { ready: false, why: usePending ? "blockedPending" : d.kind === "energy" ? "blockedEnergy" : "blockedQuantity", usePending };
  return { ready: true, why: null, usePending: false };
}

const remainderShift: Record<string, [number, SKey]> = { "vm.vcpu_hour": [6, "unitCPUSeconds"], "vm.memory_gib_hour": [6, "unitByteSeconds"], "vm.disk_gib_hour": [6, "unitByteSeconds"] };
export function remainderText(l: Locale, sku: string, remainder: string, kind: Kind): string {
  if (!remainder) return "";
  if (kind === "energy") return shiftDecimal(remainder, 12) + " MJ";
  const [places, unit] = remainderShift[sku] ?? [6, "unitBase"];
  return shiftDecimal(remainder, places) + " " + sc(l, unit);
}

export function sealRefusalKey(err: unknown): SKey | null {
  if (!(err instanceof AdminError)) return null;
  switch (err.code) {
    case "evidence_stale": return "stale";
    case "invalid_stage": return "stage";
    case "prerequisite_failed": return "limit";
    case "permission_denied": return "denied";
    case "dependency_unavailable": return "busy";
    case "invalid_request": return "invalid";
    default: return null;
  }
}

export const sealFinal = (err: unknown) => { const k = sealRefusalKey(err); return k === "stale" || k === "stage" || k === "denied"; };

export function idTaken(l: Locale, err: unknown): [string, string] | null {
  return err instanceof AdminError && err.code === "revision_conflict" ? ["statement", sc(l, "idTaken")] : null;
}

export function sealedText(l: Locale, out: Outcome, statement: string, organization: string, period: string): string {
  const f = out.fields;
  if ((f.state || out.state) !== "sealed") return sc(l, "otherState", { state: f.state || out.state });
  return sc(l, "sealedDone", { statement: f.statement || statement, organisation: f.organization || organization, period });
}

export const sealFixed = (p: { organization: string; from: string; to: string }, d: Pick<Drafted, "digest">): Record<string, string> =>
  ({ organization: p.organization, from: p.from, to: p.to, digest: d.digest });
