import { AdminError, type CommandId } from "../../../../service/admin";
import { commandPrefix, type Kind, type Summary } from "./api";

export const specBytes = 4096;

export type SpecProblem = { kind: "" | "missing" | "long" | "json" | "from"; line: number; column: number };

const ok: SpecProblem = { kind: "", line: 0, column: 0 };

export function jsonPosition(message: string, text: string): { line: number; column: number } {
  const lc = /line (\d+) column (\d+)/.exec(message);
  if (lc) return { line: Number(lc[1]), column: Number(lc[2]) };
  const at = /position (\d+)/.exec(message);
  if (!at) return { line: 0, column: 0 };
  const before = text.slice(0, Number(at[1])).split("\n");
  return { line: before.length, column: before[before.length - 1].length + 1 };
}

export function specProblem(text: string, kind?: Kind): SpecProblem {
  const trimmed = text.trim();
  if (!trimmed) return { ...ok, kind: "missing" };
  if (new TextEncoder().encode(trimmed).length > specBytes) return { ...ok, kind: "long" };
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch (e) {
    return { kind: "json", ...jsonPosition(e instanceof Error ? e.message : "", text) };
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return { ...ok, kind: "json" };
  if (kind === "policy" && !specFrom(trimmed)) return { ...ok, kind: "from" };
  return ok;
}

export function commandOf(kind: Kind, action: "prepare" | "propose" | "approve" | "inspect"): CommandId {
  return `${commandPrefix[kind]}.${action}` as CommandId;
}

export const specField: Record<Kind, "spec" | "binding"> = { template: "spec", policy: "spec", binding: "binding" };

export type Prepared = { kind: Kind; id: string; spec: string; digest: string; target: Record<string, string>; from: string };

export function specFrom(spec: string): string {
  try {
    const parsed: unknown = JSON.parse(spec);
    const from = parsed && typeof parsed === "object" ? (parsed as Record<string, unknown>).From : undefined;
    return typeof from === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/.test(from) && !dayProblem(from.slice(0, 10)) ? from.slice(0, 10) : "";
  } catch {
    return "";
  }
}

const targetNames = ["contract_revision", "billing_revision", "target_fingerprint"];

export function preparedOf(kind: Kind, id: string, spec: string, fields: Record<string, string>): Prepared | null {
  const name = kind === "template" ? "template" : kind === "binding" ? "binding" : "policy";
  if (fields[name] !== id || !/^[a-f0-9]{64}$/.test(fields.preparation_digest ?? "")) return null;
  const target: Record<string, string> = {};
  const from = kind === "policy" ? specFrom(spec) : "";
  if (kind === "policy") {
    if (!from) return null;
    for (const n of targetNames) {
      if (!fields[n]) return null;
      target[n] = fields[n];
    }
  }
  return { kind, id, spec, digest: fields.preparation_digest, target, from };
}

export type Lineage = { supersedes: Summary | null; template: Summary | null };

export function proposeValues(p: Prepared, lineage: Lineage): Record<string, string> {
  const values: Record<string, string> = { [specField[p.kind]]: p.spec, preparation_digest: p.digest, ...p.target };
  if (lineage.supersedes) { values.supersedes = lineage.supersedes.id; values.supersedes_digest = lineage.supersedes.digest; }
  if (p.kind === "policy") values.from = p.from;
  if (p.kind === "policy" && lineage.template) { values.template = lineage.template.id; values.template_digest = lineage.template.digest; }
  return values;
}

export function canApprove(r: Summary, me: string): "offer" | "self" | "decided" {
  if (r.state !== "pending") return "decided";
  return r.proposedBy === me ? "self" : "offer";
}

export function suggestedId(kind: Kind, now: Date, random: () => number = Math.random): string {
  const stamp = now.toISOString().replace(/[-:T]/g, "").slice(0, 8);
  const tail = Array.from({ length: 4 }, () => Math.floor(random() * 36).toString(36)).join("");
  return `${kind}-${stamp}-${tail}`;
}

export type Refusal = "invalid" | "overlap" | "stale" | "denied" | "self" | "mixed" | "prerequisite" | "busy" | "conflict" | "unsupported" | "";

export function refusalOf(err: unknown): Refusal {
  if (!(err instanceof AdminError)) return "";
  if (err.code === "invalid_request") return err.fields.includes("inclusion_overlap") ? "overlap" : "invalid";
  switch (err.code) {
    case "evidence_stale": return "stale";
    case "permission_denied": return "denied";
    case "self_approval_denied": return "self";
    case "prerequisite_failed": return err.fields.includes("source_currency_mixed") ? "mixed" : "prerequisite";
    case "dependency_unavailable": return "busy";
    case "revision_conflict": return "conflict";
    case "unsupported_capability": return "unsupported";
    default: return "";
  }
}

export function dayProblem(v: string): boolean {
  const t = v.trim();
  if (!/^\d{4}-\d{2}-\d{2}$/.test(t)) return true;
  const at = new Date(t + "T00:00:00Z");
  return Number.isNaN(at.getTime()) || at.toISOString().slice(0, 10) !== t;
}

export type RunRow = { run: string; provider: string; source_version: string; period: string; scope: string; counted: boolean; evicted: boolean };

export function linkableRuns<T extends RunRow>(rows: T[], provider: string, sourceVersion: string): T[] {
  return rows.filter((r) => r.counted && !r.evicted && r.provider === provider && r.source_version === sourceVersion);
}

export function periodStartOf(period: string): string {
  return /^\d{4}-(0[1-9]|1[0-2])$/.test(period) ? period + "-01" : "";
}

export function pretty(text: string): string {
  try { return JSON.stringify(JSON.parse(text), null, 2); } catch { return text; }
}
