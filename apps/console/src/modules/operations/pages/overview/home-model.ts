import { operationsQuery } from "../../../../shared/scope-query";
import type { Action, Summary, Target } from "./summary-api";
import { validPeriod } from "./summary-api";

export const anchors = ["money", "bill-run", "actions", "due-dates", "changes"] as const;
export type Anchor = (typeof anchors)[number];

const legacyKeys: Record<string, Anchor> = {
  settlement: "money",
  tasks: "actions",
  "payment-terms": "due-dates",
  changes: "changes",
};
const anchorKeys: Record<Anchor, string> = {
  money: "settlement",
  "bill-run": "bill-run",
  actions: "tasks",
  "due-dates": "payment-terms",
  changes: "changes",
};

export function anchorOfView(view: string | null): Anchor | null {
  if (!view) return null;
  if (Object.hasOwn(legacyKeys, view)) return legacyKeys[view];
  return (anchors as readonly string[]).includes(view) ? (view as Anchor) : null;
}

export const anchorId = (a: Anchor) => `u01-${a}`;

export function anchorHref(a: Anchor, query: URLSearchParams): string {
  const next = new URLSearchParams(query);
  next.set("view", anchorKeys[a]);
  return `#/home?${next}`;
}

export function homeQuery(hash: string): URLSearchParams {
  return new URLSearchParams(hash.split("?")[1] ?? "");
}

export function askedPeriod(query: URLSearchParams): string {
  const p = query.get("period") ?? "";
  return validPeriod(p) ? p : "";
}

export function periodHref(query: URLSearchParams, period: string): string {
  const next = new URLSearchParams(query);
  next.delete("view");
  if (period) next.set("period", period);
  else next.delete("period");
  const q = next.toString();
  return `#/home${q ? "?" + q : ""}`;
}

export function carried(query: URLSearchParams): URLSearchParams {
  const next = operationsQuery(query);
  for (const k of ["lang", "service", "review"]) {
    const v = query.get(k);
    if (v !== null) next.set(k, v);
  }
  return next;
}

const routes: Record<string, string> = {
  B08: "/billing-runs",
  B09: "/approvals",
  B11: "/credits-cases",
  I01: "/invoices",
  S03: "/imports",
  S06: "/reconciliation",
  U02: "/closing",
  U04: "/billing-findings",
  R02: "/history",
  S04: "/source-data",
};

export const droppedFilters: Record<string, readonly string[]> = { B09: ["assignee"] };
const renamedFilters: Record<string, Record<string, string>> = { B09: { kind: "approval-kind" } };

export function targetHref(target: Target, query: URLSearchParams): string {
  const base = routes[target.screen];
  if (!base) return "";
  const next = carried(query);
  let path = base;
  for (const [k, v] of Object.entries(target.filters)) {
    if (!v || droppedFilters[target.screen]?.includes(k)) continue;
    if (target.screen === "B08" && k === "period") {
      if (validPeriod(v)) path = `${base}/${encodeURIComponent(v)}`;
      continue;
    }
    next.set(renamedFilters[target.screen]?.[k] ?? k, v);
  }
  const q = next.toString();
  return `#${path}${q ? "?" + q : ""}`;
}

export function screenHref(screen: string, query: URLSearchParams, values: Record<string, string> = {}): string {
  return targetHref({ screen, filters: values }, query);
}

export type ActionLine =
  | { kind: "count"; n: number }
  | { kind: "none" }
  | { kind: "deadline"; days: number; at: string; past: boolean }
  | { kind: "unavailable"; reason: string }
  | { kind: "not_applicable"; reason: string };

export function lineOf(a: Action): ActionLine {
  if (a.state === "unavailable") return { kind: "unavailable", reason: a.reason };
  if (a.state === "not_applicable") return { kind: "not_applicable", reason: a.reason };
  const n = a.count ?? 0;
  if (a.kind === "close_deadline") return { kind: "deadline", days: n, at: a.dueAt, past: a.pastDue || n <= 0 };
  return n > 0 ? { kind: "count", n } : { kind: "none" };
}

export function positive(amount: string): boolean {
  return !/^-/.test(amount) && !/^0(\.0+)?$/.test(amount);
}

export function periodOptions(summary: Summary | null, listed: readonly string[]): string[] {
  const all = new Set(listed.filter(validPeriod));
  if (summary) all.add(summary.period);
  return [...all].sort().reverse();
}

export function rankActions(actions: readonly Action[]): { counted: Action[]; uncounted: Action[] } {
  const rank = (a: Action) => {
    const line = lineOf(a);
    return line.kind === "count" ? 0 : line.kind === "deadline" ? 1 : line.kind === "none" || line.kind === "not_applicable" ? 2 : 3;
  };
  const ordered = actions.map((a, i) => ({ a, i, r: rank(a) })).sort((x, y) => x.r - y.r || x.i - y.i);
  return { counted: ordered.filter((x) => x.r < 3).map((x) => x.a), uncounted: ordered.filter((x) => x.r === 3).map((x) => x.a) };
}
