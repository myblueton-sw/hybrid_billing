import { operationsQuery } from "../../../../shared/scope-query";
import type { DocumentState, ExportRow, ExportState } from "./api";

export type Scope = { period: string; customer: string };

const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const idForm = /^[A-Za-z0-9._:-]{1,128}$/;

export function scopeOf(query: URLSearchParams): Scope {
  const period = query.get("period") ?? "";
  const customer = query.get("customer") ?? "";
  return { period: periodForm.test(period) ? period : "", customer: idForm.test(customer) ? customer : "" };
}

export function carried(query: URLSearchParams): URLSearchParams {
  const next = operationsQuery(query);
  for (const k of ["lang", "service", "review"]) {
    const v = query.get(k);
    if (v !== null) next.set(k, v);
  }
  return next;
}

function withQuery(path: string, query: URLSearchParams): string {
  const q = query.toString();
  return `#${path}${q ? "?" + q : ""}`;
}

function scoped(query: URLSearchParams, changes: Partial<Record<keyof Scope, string | null>> = {}): URLSearchParams {
  const next = carried(query);
  const scope = { ...scopeOf(query), ...changes };
  if (scope.period) next.set("period", scope.period);
  if (scope.customer) next.set("customer", scope.customer);
  return next;
}

export const listHref = (query: URLSearchParams, changes: Partial<Record<keyof Scope, string | null>> = {}) => withQuery("/handoffs", scoped(query, changes));

export type FileTab = "files" | "reconciliation";

export const fileHref = (id: string, query: URLSearchParams, tab: FileTab = "files") => withQuery(`/handoffs/${encodeURIComponent(id)}/${tab}`, scoped(query));

export const invoicesHref = (query: URLSearchParams) => withQuery("/invoices", scoped(query));

export function chosenPeriod(scope: Scope, periods: readonly string[]): string {
  if (!scope.period) return periods[0] ?? "";
  return periods.includes(scope.period) ? scope.period : "";
}

export type FileRole = "xlsx" | "detail" | "machine";

export function fileRole(id: string, name: string): FileRole | null {
  if (name === id + ".xlsx") return "xlsx";
  if (name === id + ".detail.csv") return "detail";
  if (name === id + ".machine.csv") return "machine";
  return null;
}

export const roleOrder: readonly FileRole[] = ["xlsx", "detail", "machine"];

export type ConfirmGate = { allowed: true } | { allowed: false; reason: "confirmed" | "self" | "not_current" | "unavailable" };

export function confirmGate(row: Pick<ExportRow, "state" | "generated_by" | "document_state">, user: string): ConfirmGate {
  if (row.state === "confirmed") return { allowed: false, reason: "confirmed" };
  if (row.generated_by === user) return { allowed: false, reason: "self" };
  if (row.document_state === "not_current") return { allowed: false, reason: "not_current" };
  if (row.document_state === "unavailable") return { allowed: false, reason: "unavailable" };
  return { allowed: true };
}

export type DownloadGate = { allowed: true; replaced: boolean } | { allowed: false };

export function downloadGate(row: Pick<ExportRow, "state" | "document_state">): DownloadGate {
  return row.state === "confirmed" ? { allowed: true, replaced: row.document_state === "not_current" } : { allowed: false };
}

export function shownExports(rows: readonly ExportRow[], showOrphaned: boolean): ExportRow[] {
  return rows.filter((r) => showOrphaned || !r.orphaned);
}

export const orphanCount = (rows: readonly ExportRow[]) => rows.filter((r) => r.orphaned).length;

export type Tone = "success" | "warning" | "danger" | "info" | "neutral";

export const stateTone: Record<ExportState, Tone> = { awaiting_confirmation: "info", confirmed: "success" };

export const documentTone: Record<DocumentState, Tone | null> = { issued: null, not_current: "warning", unavailable: "neutral" };

export const refusalCodes = [
  "document_not_issued", "document_mismatch", "issue_not_recorded", "document_not_current", "document_unavailable", "export_confirmed", "limit",
  "evidence_stale", "self_approval_denied", "permission_denied", "unsupported_capability", "dependency_unavailable", "revision_conflict",
] as const;

export type RefusalCode = (typeof refusalCodes)[number];

export const knownRefusal = (code: string): code is RefusalCode => (refusalCodes as readonly string[]).includes(code);

export function generatedOutcome(fields: Record<string, string>): { export: string; existing: boolean } {
  return { export: fields.export ?? "", existing: fields.outcome === "existing" };
}

export function shortTime(at: string): string {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/.exec(at);
  return m ? `${m[1]} ${m[2]} UTC` : at;
}

export function customerOptions(names: ReadonlyMap<string, string>, chosen: string): { id: string; name: string }[] {
  const out = [...names].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
  return chosen && !names.has(chosen) ? [{ id: chosen, name: chosen }, ...out] : out;
}
