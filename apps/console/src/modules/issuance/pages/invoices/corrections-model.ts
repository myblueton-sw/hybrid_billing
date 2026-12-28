import { operationsQuery } from "../../../../shared/scope-query";
import type { AmountInput } from "../../../../shared/amount/amount-model";
import { normalizeDisplay } from "../../../../shared/amount/amount-model";
import { currencyDigits, grouped, moneyIsRounded, roundHalfEven } from "../../../calculation/pages/billing-runs/runs-model";
import type { Line, Summary } from "./api";
import type { Chain, ChainDocument, Correction, CorrectionList, CorrectionRead } from "./corrections-api";
import { reviewOf, type RunLink } from "./model";
import { AdminError } from "../../../../service/admin";
import { refusalCode } from "../../../calculation/pages/billing-runs/runs-read";

export const correctionRefusal = (err: unknown) => (err instanceof AdminError && err.code === "prerequisite_failed" && !err.fields[0] ? "prerequisite_failed" : refusalCode(err));

export function correctionsHref(query: URLSearchParams, period: string): string {
  const next = operationsQuery(query);
  for (const k of ["lang", "service", "review"]) {
    const v = query.get(k);
    if (v !== null) next.set(k, v);
  }
  if (period) next.set("period", period);
  next.set("view", "corrections");
  return `#/invoices?${next.toString()}`;
}

const units = (v: string, scale: number): bigint => {
  const negative = v.startsWith("-");
  const [whole, fraction = ""] = (negative ? v.slice(1) : v).split(".");
  const n = BigInt(whole + fraction.padEnd(scale, "0").slice(0, scale));
  return negative ? -n : n;
};

export const scaleOf = (v: string) => (v.split(".")[1] ?? "").length;

export function decimalText(n: bigint, scale: number): string {
  const negative = n < 0n;
  let digits = (negative ? -n : n).toString().padStart(scale + 1, "0");
  const whole = digits.slice(0, digits.length - scale);
  const fraction = scale ? digits.slice(digits.length - scale).replace(/0+$/, "") : "";
  digits = fraction ? `${whole}.${fraction}` : whole;
  return negative && digits !== "0" ? `-${digits}` : digits;
}

export function compareDecimals(a: string, b: string): number {
  const scale = Math.max(scaleOf(a), scaleOf(b));
  const x = units(a, scale), y = units(b, scale);
  return x < y ? -1 : x > y ? 1 : 0;
}

export function addDecimals(values: readonly string[]): string {
  const scale = Math.max(0, ...values.map(scaleOf));
  return decimalText(values.reduce((s, v) => s + units(v, scale), 0n), scale);
}

export const subtractDecimals = (a: string, b: string) => addDecimals([a, b.startsWith("-") ? b.slice(1) : `-${b}`]);

export const isZeroDecimal = (v: string) => compareDecimals(v, "0") === 0;

export function amountInput(amount: string, currency: string, basis = ""): AmountInput {
  const digits = currencyDigits(currency);
  const display = grouped(roundHalfEven(amount, digits));
  const rounded = moneyIsRounded(amount, currency);
  const exact = rounded ? { exactPermitted: true as const, exact: amount } : { exactPermitted: false as const };
  const value = basis && isZeroDecimal(amount) ? { kind: "verified-zero" as const, display, basis } : { kind: "decimal" as const, display, rounded };
  return { currency, value, ...exact };
}

export type LineProblem = "" | "format" | "scale" | "zero" | "exceeds";

export function lineAmount(raw: string, scale: number, remaining: string): { value: string; problem: LineProblem } {
  const text = raw.trim();
  if (!text) return { value: "", problem: "" };
  const parts = normalizeDisplay(text);
  if (!parts || parts.negative) return { value: "", problem: "format" };
  const value = parts.frac ? `${parts.int}.${parts.frac}` : parts.int;
  if (parts.frac.length > scale) return { value, problem: "scale" };
  if (isZeroDecimal(value)) return { value, problem: "zero" };
  if (compareDecimals(value, remaining) > 0) return { value, problem: "exceeds" };
  return { value, problem: "" };
}

export type CreditDraft = { lines: { line: number; amount: string }[]; total: string; problems: Record<number, LineProblem> };

export function creditDraft(lines: readonly Line[], entered: Readonly<Record<number, string>>, scale: number, remaining: (index: number) => string): CreditDraft {
  const out: CreditDraft = { lines: [], total: "0", problems: {} };
  for (const line of lines) {
    const r = lineAmount(entered[line.index] ?? "", scale, remaining(line.index));
    if (r.problem) out.problems[line.index] = r.problem;
    else if (r.value) out.lines.push({ line: line.index, amount: r.value });
  }
  out.total = addDecimals(["0", ...out.lines.map((l) => l.amount)]);
  return out;
}

export const linesField = (lines: CreditDraft["lines"]) => JSON.stringify(lines.map((l) => ({ line: l.line, amount: l.amount })));

export const maxLinesBytes = 4096;

export const linesTooLong = (lines: CreditDraft["lines"]) => new TextEncoder().encode(linesField(lines)).length > maxLinesBytes;

export const creditFields = (draft: string, digest: string, lines: CreditDraft["lines"]) => ({ original: draft, original_digest: digest, kind: "credit", lines: linesField(lines) });

export const reissueFields = (draft: string, digest: string, replacement: Summary) => ({ original: draft, original_digest: digest, kind: "reissue", replacement: replacement.draft, replacement_digest: replacement.digest });

export const decisionFields = (approve: boolean, item: Correction): Record<string, string> => (approve ? { digest: item.digest } : {});

export const freshCorrectionId = (draft: string) => `cor-${draft.slice(0, 40)}-${crypto.randomUUID().slice(0, 13)}`.replace(/[^A-Za-z0-9._:-]/g, "-");

export type Place = { chain: Chain; doc: ChainDocument; index: number } | null;

export function placeOf(read: CorrectionList, draft: string): Place {
  for (const chain of read.chains) {
    const index = chain.documents.findIndex((d) => d.draft === draft);
    if (index >= 0) return { chain, doc: chain.documents[index], index };
  }
  return null;
}

export const mine = (read: CorrectionList, draft: string) => read.corrections.filter((c) => c.original === draft);

export type Blocker =
  | "loading" | "unread" | "not_issued" | "run_open" | "run_unknown" | "not_recorded" | "not_evidence" | "replaced" | "pending" | "credit_used" | "nothing_left"
  | "month_unread" | "replacement_unknown" | "no_replacement";

export type ActionGate = { allowed: true } | { allowed: false; reason: Blocker };

export function requestGate(kind: "credit" | "reissue", row: Summary, link: RunLink, read: CorrectionRead | null, draft: string, month: CorrectionRead | null, docs: readonly Summary[] = []): ActionGate {
  if (reviewOf(row) !== "issued") return { allowed: false, reason: "not_issued" };
  if (!read) return { allowed: false, reason: "loading" };
  if (read.kind !== "loaded") return { allowed: false, reason: "unread" };
  const place = placeOf(read.list, draft);
  const replacement = !!place && place.index > 0;
  if (!replacement) {
    if (link.kind === "loading") return { allowed: false, reason: "loading" };
    if (link.kind !== "item") return { allowed: false, reason: "run_unknown" };
    if (!link.closed) return { allowed: false, reason: "run_open" };
    if (link.issue !== "done") return { allowed: false, reason: "not_recorded" };
  }
  if (!month) return { allowed: false, reason: "loading" };
  if (month.kind !== "loaded") return { allowed: false, reason: "month_unread" };
  if (month.list.unlinked.includes(draft)) return { allowed: false, reason: "not_evidence" };
  if (place?.doc.replaced_by) return { allowed: false, reason: "replaced" };
  const own = mine(read.list, draft);
  if (own.some((c) => c.state === "requested")) return { allowed: false, reason: "pending" };
  if (kind === "credit") {
    if (own.some((c) => c.kind === "credit" && c.state === "applied")) return { allowed: false, reason: "credit_used" };
    if (place && isZeroDecimal(place.doc.effective)) return { allowed: false, reason: "nothing_left" };
    return { allowed: true };
  }
  if (month.list.partial) return { allowed: false, reason: "replacement_unknown" };
  if (replacementOptions(docs, row, month.list).length === 0) return { allowed: false, reason: "no_replacement" };
  return { allowed: true };
}

export type ApproveBlock = "" | "requester" | "original_approver" | "replacement_person";

export function approveBlock(c: Correction, user: string, originalApprover: string, docs: readonly Summary[]): ApproveBlock {
  if (c.requester === user) return "requester";
  if (originalApprover && originalApprover === user) return "original_approver";
  if (c.replacement) {
    const r = docs.find((d) => d.draft === c.replacement?.draft);
    if (r && (r.submitter === user || r.review_actor === user)) return "replacement_person";
  }
  return "";
}

export function replacementOptions(docs: readonly Summary[], row: Summary, read: CorrectionList): Summary[] {
  const unlinked = new Set(read.unlinked);
  return docs
    .filter((d) => d.draft !== row.draft && d.period === row.period && d.contract === row.contract && d.currency === row.currency && reviewOf(d) === "issued" && unlinked.has(d.draft))
    .sort((a, b) => (a.draft < b.draft ? -1 : 1));
}

export type Marker = "" | "pending" | "credited" | "replaced" | "replacement";

export function markerOf(read: CorrectionRead | null, draft: string): Marker {
  if (!read || read.kind !== "loaded") return "";
  if (read.list.unlinked.includes(draft)) return "";
  const place = placeOf(read.list, draft);
  if (!place) return "";
  if (place.chain.open && place.chain.head === draft) return "pending";
  if (place.doc.replaced_by) return "replaced";
  if (!isZeroDecimal(place.doc.credited)) return "credited";
  if (place.index > 0) return "replacement";
  return "";
}

export function remainingOf(lines: readonly Line[], read: CorrectionList, draft: string): (index: number) => string {
  const credited = new Map<number, string[]>();
  for (const c of mine(read, draft)) {
    if (c.state !== "applied" || !c.credit_note) continue;
    for (const l of c.credit_note.lines) credited.set(l.line, [...(credited.get(l.line) ?? []), l.amount]);
  }
  return (index) => {
    const line = lines.find((l) => l.index === index);
    if (!line) return "0";
    return subtractDecimals(line.amount, addDecimals(["0", ...(credited.get(index) ?? [])]));
  };
}

export const correctionOrder = (a: Correction, b: Correction) => (a.requested_at < b.requested_at ? 1 : a.requested_at > b.requested_at ? -1 : a.id < b.id ? -1 : 1);
