import type { RunDetail, RunRow } from "./api";

export const normalizeSections = ["rows", "fields", "usage", "history"] as const;
export type NormalizeSection = (typeof normalizeSections)[number];

export function normalizeSectionOf(view: string): NormalizeSection {
  return (normalizeSections as readonly string[]).includes(view) ? (view as NormalizeSection) : "rows";
}

export const declarableSourceVersion = "synthetic-cloud";
export const discardReasons = ["superseded", "wrong_input", "operator"] as const;
export const roleNames = ["setup", "export_writer", "collector_reader"] as const;

export type RunActions = { close: boolean; abandon: boolean; discard: boolean; replace: boolean };

export function runActions(r: Pick<RunRow, "state" | "standing" | "evicted">): RunActions {
  if (r.evicted) return { close: false, abandon: false, discard: false, replace: false };
  const open = r.state === "open";
  const closed = r.state === "closed" || r.state === "inconsistent";
  return { close: open, abandon: open, discard: closed && r.standing !== "counted", replace: r.state === "closed" && r.standing === "candidate" };
}

export function countsAddUp(r: Pick<RunDetail, "checked" | "normal" | "errors" | "quarantined">): boolean {
  return r.checked === r.normal + r.errors + r.quarantined;
}

export function sumsByModel(model: string, sums: Record<string, Record<string, string>>): { cost: [string, string, string][]; sale: [string, string, string][] } {
  const rows: [string, string, string][] = [];
  for (const field of Object.keys(sums).sort()) for (const currency of Object.keys(sums[field]).sort()) rows.push([field, currency, sums[field][currency]]);
  return model === "sale" ? { cost: [], sale: rows } : { cost: rows, sale: [] };
}

export type Failure = { failure: string; fields: string[] };

export function refusalKey(command: string, e: Failure): string {
  const kind = command.replace(/^normalization\./, "");
  if (e.failure === "self") {
    if (kind === "normalized_run_replace_approve") return "self_replace";
    return "self_approve";
  }
  if (e.failure === "approval_stale") return kind.endsWith("_approve") ? "stale_proposal" : kind === "mapping_declare" ? "declare_stale" : "stale";
  if (e.failure === "invalid" && e.fields.includes("source_version")) return "declare_blocked";
  if (e.failure === "invalid" && e.fields.includes("holder_kind")) return "holder_assistant";
  if (e.failure === "busy" && kind.startsWith("source_role")) return "roles_stopped";
  if (e.failure === "refused") return "limit";
  if (e.failure === "stage") {
    const stage: Record<string, string> = {
      normalization_run: "run_stage", normalization_close: "close_stage", normalization_abandon: "abandon_stage", normalization_discard: "discard_stage",
      normalized_run_replace_propose: "replace_stage", normalized_run_replace_approve: "approve_stage", normalized_run_replace_withdraw: "approve_stage",
      mapping_adopt_propose: "adopt_stage", mapping_adopt_approve: "approve_stage", mapping_adopt_withdraw: "approve_stage", source_role_grant: "grant_stage", source_role_withdraw: "role_withdraw_stage",
    };
    return stage[kind] ?? "";
  }
  return "";
}

export const runStageCodes = [
  "run_too_large_for_sync", "manifest_not_latest", "originals_unavailable", "record_mismatch", "collection_not_countable", "subject_mismatch", "mapping_not_adopted", "no_rows",
  "original_refused", "inputs_unavailable",
] as const;

export const closeStageCodes = ["records_not_covered", "rows_differ", "chunks_missing", "manifest_not_latest", "originals_unavailable", "record_mismatch", "collection_not_countable"] as const;

export function runIdProblem(id: string): boolean {
  return !/^[A-Za-z0-9._:-]{1,128}$/.test(id);
}

export function sumsText(text: string): boolean {
  if (!text.trim()) return true;
  const seen = new Set<string>();
  for (const part of text.split(";")) {
    const [currency, amount, extra] = part.split("=");
    if (extra !== undefined || !/^[A-Z]{3}$/.test(currency ?? "") || !/^-?\d{1,30}(\.\d{1,30})?$/.test(amount ?? "") || seen.has(currency)) return false;
    seen.add(currency);
  }
  return true;
}
