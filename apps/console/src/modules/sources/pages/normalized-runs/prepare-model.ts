import { AdminError } from "../../../../service/admin";

export const prepareFields = ["document", "document_revision", "currency", "field", "total"] as const;
export type PrepareField = (typeof prepareFields)[number];

export type PrepareRefusal = "entry" | "stale" | "limit" | "denied" | "busy" | "conflict" | "unsupported" | "";

export type PrepareReceipt = { review: string; state: string; verdict: string; total: string; document: string };

const preferred = ["billed_cost", "billed"];

export function costChoices(sums: Record<string, Record<string, string>>): { fields: string[]; currencies: string[]; field: string; currency: string } {
  const fields = Object.keys(sums).sort();
  const field = preferred.find((f) => fields.includes(f)) ?? (fields.length === 1 ? fields[0] : "");
  const currencies = [...new Set(fields.flatMap((f) => Object.keys(sums[f] ?? {})))].sort();
  const own = field ? Object.keys(sums[field] ?? {}) : [];
  return { fields, currencies, field, currency: own.length === 1 ? own[0] : currencies.length === 1 ? currencies[0] : "" };
}

export function reviewIdFor(now: Date, random: () => number = Math.random): string {
  const stamp = now.toISOString().replace(/[-:T]/g, "").slice(0, 14);
  const tail = Array.from({ length: 4 }, () => Math.floor(random() * 36).toString(36)).join("");
  return `review-${stamp}-${tail}`;
}

export function totalProblem(v: string): boolean {
  return !/^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$/.test(v.trim());
}

export function documentRevisionProblem(v: string): boolean {
  return !/^[1-9][0-9]{0,5}$/.test(v.trim());
}

export function prepareRefusal(err: unknown): PrepareRefusal {
  if (!(err instanceof AdminError)) return "";
  switch (err.code) {
    case "invalid_request": return "entry";
    case "evidence_stale": return "stale";
    case "prerequisite_failed": return "limit";
    case "permission_denied": return "denied";
    case "dependency_unavailable": return "busy";
    case "revision_conflict": return "conflict";
    case "unsupported_capability": return "unsupported";
    default: return "";
  }
}

export function prepareFieldOf(err: unknown): PrepareField | "" {
  if (!(err instanceof AdminError) || err.code !== "invalid_request") return "";
  return prepareFields.find((f) => err.fields.includes(f)) ?? "";
}

export function receiptOf(fields: Record<string, string>, review: string): PrepareReceipt | null {
  if (fields.review !== review || !["awaiting_confirmation", "blocked"].includes(fields.recorded_state) || !["match", "difference"].includes(fields.recorded_verdict)) return null;
  return { review, state: fields.recorded_state, verdict: fields.recorded_verdict, total: fields.document_total ?? "", document: fields.document ?? "" };
}

export function reviewHref(review: string, lang: string): string {
  const q = new URLSearchParams();
  if (lang) q.set("lang", lang);
  const query = q.toString();
  return "#/reconciliation/" + encodeURIComponent(review) + (query ? "?" + query : "");
}
