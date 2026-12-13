import type { ApprovalRecord } from "./contract";
import { decisionFamily } from "./decision-api";

export const visibleTabs = ["pending", "decisions", "history"] as const;
export type VisibleTab = (typeof visibleTabs)[number];

export function visibleTabOf(view: string): VisibleTab {
  if (view === "decisions") return "decisions";
  if (view === "history" || view === "results" || view === "delegation") return "history";
  return "pending";
}

export function legacyView(view: string): string {
  return (visibleTabs as readonly string[]).includes(view) ? "" : view;
}

export type CustomerShown = { kind: "name"; name: string; id: string } | { kind: "id"; id: string } | { kind: "none" };

export function customerOf(r: ApprovalRecord): CustomerShown {
  const id = r.target.customer;
  if (r.customer_name) return { kind: "name", name: r.customer_name, id: id ?? "" };
  if (id) return { kind: "id", id };
  return { kind: "none" };
}

export type Change =
  | { kind: "not_applicable" }
  | { kind: "no_previous" }
  | { kind: "other_currency"; amount: string; currency: string }
  | { kind: "change"; change: string; amount: string; currency: string };

export function changeOf(r: ApprovalRecord): Change {
  if (r.kind !== "billing_result") return { kind: "not_applicable" };
  const p = r.previous_approved;
  if (!p) return { kind: "no_previous" };
  if (p.change === null || r.amounts[0]?.currency !== p.currency) return { kind: "other_currency", amount: p.amount, currency: p.currency };
  return { kind: "change", change: p.change, amount: p.amount, currency: p.currency };
}

export type Refusal = "not_pending" | "author" | "requester" | "no_amount" | "not_supported" | "no_capability";
export type FourEyes = { can: true } | { can: false; reason: Refusal };

export function fourEyesOf(r: ApprovalRecord, actor: string, capability: boolean): FourEyes {
  if (r.status !== "pending") return { can: false, reason: "not_pending" };
  if (r.author?.id === actor) return { can: false, reason: "author" };
  if (r.requester?.id === actor) return { can: false, reason: "requester" };
  if (r.amounts.length === 0 || r.amounts.some((x) => x.candidate === null)) return { can: false, reason: "no_amount" };
  if (decisionFamily(r) !== "financial_charge") return { can: false, reason: "not_supported" };
  if (!capability) return { can: false, reason: "no_capability" };
  return { can: true };
}

export const bulkCandidate = (r: ApprovalRecord) => r.status === "pending" && decisionFamily(r) === "financial_charge";

export type Split = { ready: ApprovalRecord[]; excluded: { record: ApprovalRecord; reason: Refusal }[] };

export function bulkSplit(records: readonly ApprovalRecord[], picked: ReadonlySet<string>, actor: string, capability: boolean): Split {
  const out: Split = { ready: [], excluded: [] };
  for (const r of records) {
    if (!picked.has(r.id)) continue;
    const f = fourEyesOf(r, actor, capability);
    if (f.can) out.ready.push(r);
    else out.excluded.push({ record: r, reason: f.reason });
  }
  return out;
}

export function ownRows(records: readonly ApprovalRecord[], actor: string): ApprovalRecord[] {
  return records.filter((r) => bulkCandidate(r) && (r.author?.id === actor || r.requester?.id === actor));
}

const decimal = /^(-?)(\d+)(?:\.(\d+))?$/;

export function addExact(a: string, b: string): string {
  const x = decimal.exec(a), y = decimal.exec(b);
  if (!x || !y) throw new Error("invalid_decimal");
  const scale = Math.max((x[3] ?? "").length, (y[3] ?? "").length);
  const n = (m: RegExpExecArray) => (m[1] ? -1n : 1n) * BigInt(m[2] + (m[3] ?? "").padEnd(scale, "0"));
  const sum = n(x) + n(y);
  const negative = sum < 0n;
  const digits = (negative ? -sum : sum).toString().padStart(scale + 1, "0");
  const whole = digits.slice(0, digits.length - scale);
  const fraction = scale ? "." + digits.slice(digits.length - scale) : "";
  return (negative ? "-" : "") + whole + fraction;
}

export type CurrencyTotal = { currency: string; amount: string; count: number };

export function totalsByCurrency(records: readonly ApprovalRecord[]): CurrencyTotal[] {
  const totals = new Map<string, CurrencyTotal>();
  for (const r of records) {
    const a = r.amounts[0];
    if (!a || a.candidate === null) continue;
    const prior = totals.get(a.currency);
    totals.set(a.currency, prior ? { currency: a.currency, amount: addExact(prior.amount, a.candidate), count: prior.count + 1 } : { currency: a.currency, amount: a.candidate, count: 1 });
  }
  return [...totals.values()].sort((p, q) => (p.currency < q.currency ? -1 : p.currency > q.currency ? 1 : 0));
}

export function waitingSince(iso: string): string {
  return iso.replace("T", " ").replace(/:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/, " UTC");
}

export function liveOnly(params: URLSearchParams): boolean {
  return params.get("approval-origin") === "live";
}
