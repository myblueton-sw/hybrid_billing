import { operationsQuery } from "../../../../shared/scope-query";
import { sumDecimals, totalsByCurrency } from "../../../calculation/pages/claim-history/model";
import type { Row, RunRead, Summary } from "./api";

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

export function listHref(query: URLSearchParams, changes: Partial<Record<keyof Scope, string | null>> = {}): string {
  const next = carried(query);
  const scope = { ...scopeOf(query), ...changes };
  if (scope.period) next.set("period", scope.period);
  if (scope.customer) next.set("customer", scope.customer);
  return withQuery("/invoices", next);
}

export function detailHref(draft: string, query: URLSearchParams): string {
  const next = carried(query);
  const scope = scopeOf(query);
  if (scope.period) next.set("period", scope.period);
  if (scope.customer) next.set("customer", scope.customer);
  return withQuery(`/invoices/${encodeURIComponent(draft)}`, next);
}

export function draftsHref(query: URLSearchParams): string {
  const next = carried(query);
  next.set("view", "drafts");
  return withQuery("/approvals", next);
}

export function chargeHref(period: string, contract: string, query: URLSearchParams): string {
  return withQuery(`/billing-runs/${encodeURIComponent(period)}/${encodeURIComponent(contract)}`, carried(query));
}

export function monthHref(period: string, query: URLSearchParams): string {
  return withQuery(`/billing-runs/${encodeURIComponent(period)}`, carried(query));
}

export function periodsOf(rows: readonly Summary[]): string[] {
  return [...new Set(rows.map((r) => r.period))].sort((a, b) => (a < b ? 1 : a > b ? -1 : 0));
}

export function chosenPeriod(scope: Scope, rows: readonly Summary[]): string {
  const periods = periodsOf(rows);
  return scope.period && (scope.customer || periods.includes(scope.period)) ? scope.period : (periods[0] ?? "");
}

export type Customer = { id: string; name: string };

export const customerName = (r: Pick<Summary, "customer_id" | "customer_name">) => r.customer_name ?? r.customer_id;

export function withName(r: Summary, names: ReadonlyMap<string, string>): Summary {
  const name = r.customer_name ?? names.get(r.customer_id);
  return name && name !== r.customer_name ? { ...r, customer_name: name } : r;
}

const negated = (v: string) => (v.startsWith("-") ? v.slice(1) : `-${v}`);

export function lineSums(lines: readonly { amount: string; tax: boolean }[], total: string): { net: string; tax: string; total: string; matches: boolean } {
  const net = sumDecimals(lines.filter((x) => !x.tax).map((x) => x.amount));
  const tax = sumDecimals(lines.filter((x) => x.tax).map((x) => x.amount));
  return { net, tax, total, matches: sumDecimals([net, tax, negated(total)]) === "0" };
}

export function customersOf(rows: readonly Summary[], period: string): Customer[] {
  const seen = new Map<string, string>();
  for (const r of rows) if (r.period === period && !seen.has(r.customer_id)) seen.set(r.customer_id, customerName(r));
  return [...seen.entries()].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name) || (a.id < b.id ? -1 : 1));
}

export function shownRows(rows: readonly Summary[], period: string, customer: string): Summary[] {
  return rows
    .filter((r) => r.period === period && (!customer || r.customer_id === customer))
    .sort((a, b) => customerName(a).localeCompare(customerName(b)) || (a.draft < b.draft ? -1 : 1));
}

export type Review = "submission_unknown" | "submission_refused" | "waiting" | "in_review" | "approval_unknown" | "issued" | "approved_unmatched" | "refused";

export function reviewOf(r: Pick<Summary, "submission_state" | "review_state" | "module_observation">): Review {
  if (r.submission_state === "submission_unknown") return "submission_unknown";
  if (r.submission_state === "submission_refused") return "submission_refused";
  switch (r.review_state) {
    case "prepared": return "in_review";
    case "approval_unknown": return "approval_unknown";
    case "refused": return "refused";
    case "approved": return r.module_observation === "matching_approved" ? "issued" : "approved_unmatched";
    default: return "waiting";
  }
}

export function approvedTotals(rows: readonly Summary[]): { totals: { currency: string; amount: string }[]; left: number } {
  const approved = rows.filter((r) => reviewOf(r) === "issued");
  return { totals: totalsByCurrency(approved.map((r) => ({ currency: r.currency, amount: r.total }))), left: rows.length - approved.length };
}

export type RunLink =
  | { kind: "loading" }
  | { kind: "no_run" }
  | { kind: "unread" }
  | { kind: "no_contract" }
  | { kind: "not_in_run"; partial: boolean }
  | { kind: "item"; cycle: string; closed: boolean; issue: string; approve: string; row: Row };

export function runLinkOf(read: RunRead | null, contract: string | undefined): RunLink {
  if (!read) return { kind: "loading" };
  if (read.kind === "missing") return { kind: "no_run" };
  if (read.kind !== "loaded") return { kind: "unread" };
  if (!contract) return { kind: "no_contract" };
  const row = read.rows.find((r) => r.contract === contract);
  if (!row) return { kind: "not_in_run", partial: read.partial };
  const state = (stage: string) => row.items.find((i) => i.stage === stage)?.state ?? "";
  return { kind: "item", cycle: read.run.cycle, closed: read.run.status === "closed", issue: state("issue"), approve: state("approve"), row };
}

export type RunState = "loading" | "no_run" | "unread" | "no_contract" | "not_in_run" | "recorded" | "open" | "held" | "waived" | "unknown";

export function runStateOf(link: RunLink): RunState {
  if (link.kind !== "item") return link.kind;
  if (link.issue === "done") return "recorded";
  if (link.issue === "open") return "open";
  if (link.issue === "held") return "held";
  if (link.issue === "waived" || link.row.status === "waived") return "waived";
  return "unknown";
}

export type Gate = { allowed: true; replace: boolean } | { allowed: false; reason: string };

export function recordGate(review: Review, link: RunLink): Gate {
  if (review !== "issued") return { allowed: false, reason: review === "approved_unmatched" ? "approved_unmatched" : "not_approved" };
  const state = runStateOf(link);
  if (state === "loading") return { allowed: false, reason: "loading" };
  if (link.kind !== "item") return { allowed: false, reason: state };
  if (state === "recorded") return { allowed: true, replace: true };
  if (state !== "open") return { allowed: false, reason: state };
  if (!link.closed && link.approve !== "done") return { allowed: false, reason: "approve_first" };
  return { allowed: true, replace: false };
}

export const refusalCodes = ["document_mismatch", "document_not_issued", "evidence_stale", "invalid_stage", "issue_evidence_stale", "limit", "revision_conflict", "permission_denied"] as const;
