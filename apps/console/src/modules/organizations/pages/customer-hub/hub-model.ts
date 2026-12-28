import { operationsQuery } from "../../../../shared/scope-query";
import type { AccountCounts, ListPage, NextAction } from "./hub-api";
import { validId, validPeriod } from "./hub-api";

export const tabs = ["summary", "accounts", "charges", "approvals", "invoices", "inquiries"] as const;
export type Tab = (typeof tabs)[number];
export const panels = ["contract", "pricing"] as const;
export type Panel = (typeof panels)[number];

export const typeFilters = ["", "all", "external_customer", "group_entity", "internal_unit"] as const;

export type Landing = { tab: Tab; panel: Panel | null };

export function landingOf(view: string | null): Landing {
  if (view && (panels as readonly string[]).includes(view)) return { tab: "summary", panel: view as Panel };
  if (view && (tabs as readonly string[]).includes(view)) return { tab: view as Tab, panel: null };
  return { tab: "summary", panel: null };
}

export function carried(query: URLSearchParams): URLSearchParams {
  const next = operationsQuery(query);
  for (const k of ["lang", "service", "review"]) {
    const v = query.get(k);
    if (v !== null) next.set(k, v);
  }
  return next;
}

export function listScope(query: URLSearchParams): { period: string; q: string; type: string } {
  const period = query.get("period") ?? "";
  const type = query.get("type") ?? "";
  return {
    period: validPeriod(period) ? period : "",
    q: (query.get("q") ?? "").trim().slice(0, 128),
    type: (typeFilters as readonly string[]).includes(type) ? type : "",
  };
}

function withQuery(path: string, query: URLSearchParams): string {
  const q = query.toString();
  return `#${path}${q ? "?" + q : ""}`;
}

export function listHref(query: URLSearchParams, changes: Record<string, string | null> = {}): string {
  const next = carried(query);
  const scope = listScope(query);
  for (const [k, v] of Object.entries({ period: scope.period, q: scope.q, type: scope.type, row: query.get("row") ?? "" })) if (v) next.set(k, v);
  for (const [k, v] of Object.entries(changes)) {
    if (v === null || v === "") next.delete(k);
    else next.set(k, v);
  }
  return withQuery("/customers", next);
}

export function detailHref(id: string, query: URLSearchParams, view: Tab | Panel | "" = ""): string {
  const next = carried(query);
  const scope = listScope(query);
  for (const [k, v] of Object.entries(scope)) if (v) next.set(k, v);
  if (view && view !== "summary") next.set("view", view);
  return withQuery(`/customers/${encodeURIComponent(id)}`, next);
}

export function screenHref(path: string, query: URLSearchParams, values: Record<string, string> = {}): string {
  const next = carried(query);
  for (const [k, v] of Object.entries(values)) if (v) next.set(k, v);
  return withQuery(path, next);
}

export function chargeHref(period: string, contract: string, query: URLSearchParams): string {
  return withQuery(`/billing-runs/${encodeURIComponent(period)}/${encodeURIComponent(contract)}`, carried(query));
}

export function monthHref(period: string, query: URLSearchParams, row = ""): string {
  const next = carried(query);
  if (row) next.set("row", row);
  return withQuery(`/billing-runs/${encodeURIComponent(period)}`, next);
}

export function approvalHref(id: string, status: string, query: URLSearchParams): string {
  return screenHref("/approvals", query, { view: status === "pending" ? "pending" : "decisions", "approval-q": id });
}

export function contractHref(id: string, query: URLSearchParams): string {
  return screenHref("/contracts", query, { contract: id });
}

export function pricingHref(query: URLSearchParams): string {
  return screenHref("/rates", query, { view: "rates" });
}

export function addCustomerHref(query: URLSearchParams): string {
  return screenHref("/organizations", query, { view: "customer-setup" });
}

export function nextHref(next: NextAction, customer: string, query: URLSearchParams): string {
  const period = validPeriod(next.period) ? next.period : "";
  switch (next.code) {
    case "start_contract":
      return screenHref("/contracts", query, { buyer: customer });
    case "add_to_bill_run":
      return screenHref("/closing", query);
    case "decide_approval":
      return next.kind === "approval" && validId(next.id) ? approvalHref(next.id, "pending", query) : screenHref("/approvals", query, { view: "pending" });
    case "release_hold":
    case "calculate_charge":
    case "record_closing_approval":
      return period ? monthHref(period, query, next.kind === "contract" ? next.id : "") : screenHref("/billing-runs", query);
    case "request_approval":
      return period ? monthHref(period, query) : screenHref("/billing-runs", query);
  }
  return "";
}

export function showType(page: Pick<ListPage, "types" | "rows">): boolean {
  return page.types.length > 1 || new Set(page.rows.map((r) => r.type)).size > 1;
}

export type AccountsLine = { kind: "none" } | { kind: "counted"; charged: number; total: number; unknown: number; truncated: boolean } | { kind: "withheld" };

export function accountsLine(accounts: AccountCounts | null): AccountsLine {
  if (!accounts) return { kind: "withheld" };
  if (accounts.total === 0 && !accounts.truncated) return { kind: "none" };
  return { kind: "counted", ...accounts };
}

export function positive(amount: string): boolean {
  return !/^-/.test(amount) && !/^-?0(\.0+)?$/.test(amount);
}

export function signed(amount: string): string {
  return positive(amount) ? "+" + amount : amount;
}

export function periodOptions(current: string, listed: readonly string[]): string[] {
  const all = new Set(listed.filter(validPeriod));
  if (validPeriod(current)) all.add(current);
  return [...all].sort().reverse();
}

export function mergeRows<R extends { id: string }>(old: readonly R[], more: readonly R[]): R[] {
  const seen = new Set(old.map((r) => r.id));
  return [...old, ...more.filter((r) => !seen.has(r.id))];
}

const actionRank: Record<string, number> = {
  release_hold: 0, calculate_charge: 1, decide_approval: 2, request_approval: 3, record_closing_approval: 4, add_to_bill_run: 5, start_contract: 6,
};

export function needsActionOrder<R extends { id: string; name: string; next: NextAction | null }>(rows: readonly R[]): R[] {
  const rank = (r: R) => (r.next ? actionRank[r.next.code] ?? 7 : 8);
  const key = (r: R) => (r.name || r.id).toLowerCase();
  return [...rows].sort((a, b) => rank(a) - rank(b) || (key(a) < key(b) ? -1 : key(a) > key(b) ? 1 : 0) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

export type ListWidth = "wide" | "mid" | "narrow";

export function listColumns(width: ListWidth, paneOpen: boolean, typed: boolean): string[] {
  const all = ["name", ...(typed ? ["type"] : []), "status", "charge", "accounts", "change", "next"];
  return width === "mid" || paneOpen ? all.filter((k) => k !== "change") : all;
}

export const columnRem: Record<string, number> = { name: 12, type: 9, status: 10, next: 12, charge: 12, accounts: 10, change: 11 };

export const listMinRem = (keys: readonly string[]) => keys.reduce((n, k) => n + (columnRem[k] ?? 0), 0);

export const statusShown = (chargeAbsent: string) => chargeAbsent === "not_in_run" || chargeAbsent === "no_bill_run";
