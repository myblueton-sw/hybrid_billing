import { operationsQuery } from "../../../../shared/scope-query";
import type { Close, Margin, Money, Row, RowStatus, Run, RunStatus } from "./runs-api";
import { validPeriod } from "./runs-api";

export const detailSections = ["inputs", "trace", "comparison", "validation", "recognition"] as const;
export type DetailSection = (typeof detailSections)[number];
export const isDetailSection = (v: string): v is DetailSection => (detailSections as readonly string[]).includes(v);

export const flow = ["open", "calculated", "in_review", "approved", "closed"] as const satisfies readonly RunStatus[];
export function stepOf(status: RunStatus): number {
  return (flow as readonly string[]).indexOf(status);
}

export const readyStatuses: readonly RowStatus[] = ["approved", "waived", "invoiced"];
export function readyCount(run: Run): number {
  return readyStatuses.reduce((n, s) => n + run.counts[s], 0);
}

export type Standing =
  | { kind: "ready" }
  | { kind: "held" }
  | { kind: "blocker"; code: string; more: number }
  | { kind: "waiting" }
  | { kind: "request" }
  | { kind: "not_calculated" };

export function standingOf(row: Row): Standing {
  if (row.held || row.status === "held") return { kind: "held" };
  if (row.blockers.length) return { kind: "blocker", code: row.blockers[0], more: row.blockers.length - 1 };
  if (row.status === "in_review") return { kind: "waiting" };
  if (row.status === "calculated") return { kind: "request" };
  if (row.status === "not_calculated") return { kind: "not_calculated" };
  return { kind: "ready" };
}

export const rowReady = (row: Row) => standingOf(row).kind === "ready";

export type Landing =
  | { kind: "list"; section: DetailSection | null }
  | { kind: "month"; period: string; section: DetailSection | null }
  | { kind: "unknown-object"; section: DetailSection | null };

export function landingOf(objectId: string | undefined, view: string): Landing {
  const section = isDetailSection(view) ? view : null;
  if (!objectId) return { kind: "list", section };
  return validPeriod(objectId) ? { kind: "month", period: objectId, section } : { kind: "unknown-object", section };
}

export type NextAction =
  | { kind: "record_approval"; approval: string }
  | { kind: "request_again" }
  | { kind: "review_rejection" }
  | { kind: "recalculate" }
  | { kind: "correct_after_close" }
  | { kind: "release_hold" }
  | { kind: "decide_approval" }
  | { kind: "calculate" }
  | { kind: "request_approval" }
  | { kind: "none" };

export function blockerAction(row: Row, code: string): NextAction {
  switch (code) {
    case "closing_approval_not_recorded": {
      const approval = row.candidates.find((c) => c.approvalState === "approved" && c.approval)?.approval ?? "";
      return approval ? { kind: "record_approval", approval } : { kind: "none" };
    }
    case "approval_stale":
      return { kind: "request_again" };
    case "approval_rejected":
      return { kind: "review_rejection" };
    case "changed_after_calculation":
      return { kind: "recalculate" };
    case "changed_after_close":
      return { kind: "correct_after_close" };
  }
  return { kind: "none" };
}

export function nextAction(row: Row, closed: boolean): NextAction {
  if (closed) return row.blockers.includes("changed_after_close") ? { kind: "correct_after_close" } : { kind: "none" };
  if (row.status === "held") return { kind: "release_hold" };
  for (const code of row.blockers) {
    const action = blockerAction(row, code);
    if (action.kind !== "none") return action;
  }
  switch (row.status) {
    case "not_calculated":
      return { kind: "calculate" };
    case "calculated":
      return { kind: "request_approval" };
    case "in_review":
      return { kind: "decide_approval" };
  }
  return { kind: "none" };
}

export type Gate = { allowed: true } | { allowed: false; reason: string };
export type CloseControls = { phase: "none" | "pending" | "closed"; propose: Gate; approve: Gate; withdraw: Gate; ownProposal: boolean };

export function closeControls(run: Run, viewer: string): CloseControls {
  const close: Close | null = run.close;
  const own = !!close && !!viewer && close.proposer === viewer;
  if (close?.state === "closed" || run.status === "closed") {
    const shut: Gate = { allowed: false, reason: "run_closed" };
    return { phase: "closed", propose: shut, approve: shut, withdraw: shut, ownProposal: own };
  }
  if (close?.state === "pending") {
    return {
      phase: "pending",
      propose: { allowed: false, reason: "close_pending" },
      approve: own ? { allowed: false, reason: "self_approval_denied" } : { allowed: true },
      withdraw: own ? { allowed: true } : { allowed: false, reason: "not_requester" },
      ownProposal: own,
    };
  }
  return {
    phase: "none",
    propose: run.closeReady ? { allowed: true } : { allowed: false, reason: run.closeRefusal || "not_ready" },
    approve: { allowed: false, reason: "not_pending" },
    withdraw: { allowed: false, reason: "not_pending" },
    ownProposal: false,
  };
}

const decimal = /^(-?)(\d+)(?:\.(\d+))?$/;

export function roundHalfEven(amount: string, digits: number): string {
  const m = decimal.exec(amount);
  if (!m) return amount;
  const [, sign, whole, fraction = ""] = m;
  if (fraction.length <= digits) return `${sign}${whole}${digits > 0 ? "." + fraction.padEnd(digits, "0") : ""}`;
  const kept = BigInt(whole + fraction.slice(0, digits));
  const rest = fraction.slice(digits);
  const half = "5".padEnd(rest.length, "0");
  const up = rest > half || (rest === half && kept % 2n === 1n);
  const value = (kept + (up ? 1n : 0n)).toString().padStart(digits + 1, "0");
  const intPart = value.slice(0, value.length - digits) || "0";
  const out = digits > 0 ? `${intPart}.${value.slice(value.length - digits)}` : intPart;
  return /^0(\.0+)?$/.test(out) ? out : sign + out;
}

export function grouped(amount: string): string {
  const m = decimal.exec(amount);
  if (!m) return amount;
  const [, sign, whole, fraction] = m;
  return sign + whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (fraction !== undefined ? "." + fraction : "");
}

export function currencyDigits(currency: string): number {
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

export function padMinor(amount: string, currency: string): string {
  const m = decimal.exec(amount);
  if (!m) return amount;
  const digits = currencyDigits(currency);
  const fraction = m[3] ?? "";
  if (fraction.length >= digits) return amount;
  return `${m[1]}${m[2]}.${fraction.padEnd(digits, "0")}`;
}

export function moneyText(amount: string, currency: string, exact: boolean): string {
  const shown = exact ? amount : roundHalfEven(amount, currencyDigits(currency));
  return `${grouped(shown)} ${currency}`;
}

export function moneyIsRounded(amount: string, currency: string): boolean {
  const fraction = decimal.exec(amount)?.[3] ?? "";
  return fraction.replace(/0+$/, "").length > currencyDigits(currency);
}

export function percentText(percent: string): string {
  return `${roundHalfEven(percent, 2)}%`;
}

export function anyRounded(money: readonly Money[], margins: readonly Margin[]): boolean {
  return money.some((m) => moneyIsRounded(m.amount, m.currency)) || margins.some((m) => [m.charge, m.cost, m.margin].some((a) => a && moneyIsRounded(a, m.currency)));
}

export type RowGroup = { status: RowStatus; count: number };
export function statusCounts(run: Run): RowGroup[] {
  return (["not_calculated", "held", "calculated", "in_review", "approved", "waived", "invoiced"] as const).map((status) => ({ status, count: run.counts[status] }));
}

export function dueOf(run: Run, stage: string): string {
  return run.dues.find((d) => d.stage === stage)?.current ?? "";
}

export function monthHref(period: string, query: URLSearchParams, changes: Record<string, string | null> = {}): string {
  const next = new URLSearchParams(query);
  for (const [k, v] of Object.entries(changes)) {
    if (v === null) next.delete(k);
    else next.set(k, v);
  }
  const q = next.toString();
  return `#/billing-runs${period ? "/" + encodeURIComponent(period) : ""}${q ? "?" + q : ""}`;
}

export function carriedQuery(params: URLSearchParams): URLSearchParams {
  const next = operationsQuery(params);
  for (const k of ["lang", "service", "review"]) {
    const v = params.get(k);
    if (v !== null) next.set(k, v);
  }
  return next;
}

export function mergeRows(prior: readonly Row[], page: readonly Row[]): Row[] {
  const seen = new Set(prior.map((r) => r.contract));
  return [...prior, ...page.filter((r) => !seen.has(r.contract))];
}
