import { AdminError, type FxCommandId } from "../../../../service/admin";
import type { ApprovalRequest, Calendar, Key, Revision, Snapshot, Version } from "./api";

export type Group = "rate" | "calendar" | "policy" | "snapshot" | "feed" | "settings";
export type Right = "maintain_fx_rates" | "approve_fx_rates" | "author_fx_policies" | "approve_fx_changes" | "activate_fx" | "administer_installation";
export type Refusal = "self" | "stale" | "conflict" | "prerequisite" | "stage" | "invalid" | "denied" | "capability" | "limit" | "missing" | "busy" | "limited" | "unknown";
export type Blocked = "" | "self" | "unapproved" | "requested";
export type Gate = { command: FxCommandId; blocked: Blocked };

const short = (c: FxCommandId) => c.slice(3);

export function groupOf(c: FxCommandId): Group {
  const s = short(c);
  if (s.startsWith("observation") || s === "void_approve") return "rate";
  if (s.startsWith("calendar")) return "calendar";
  if (s.startsWith("policy")) return "policy";
  if (s.startsWith("snapshot") || s === "posting_record") return "snapshot";
  if (s.startsWith("feed")) return "feed";
  return "settings";
}

export function rightOf(c: FxCommandId): Right {
  const s = short(c);
  if (s === "quanta_set" || s === "offset_set") return "administer_installation";
  if (s === "observation_approve" || s === "void_approve" || s === "calendar_approve") return "approve_fx_rates";
  if (/^(policy|snapshot)_(approve|reject)$/.test(s)) return "approve_fx_changes";
  if (s === "policy_activate" || s === "snapshot_release" || s === "snapshot_withdraw" || s === "posting_record") return "activate_fx";
  if (s.startsWith("policy") || s.startsWith("snapshot")) return "author_fx_policies";
  return "maintain_fx_rates";
}

const byCode: Record<string, Refusal> = {
  self_approval_denied: "self", evidence_stale: "stale", revision_conflict: "conflict", prerequisite_failed: "prerequisite", invalid_stage: "stage", invalid_request: "invalid",
  permission_denied: "denied", unsupported_capability: "capability", limit_exceeded: "limit", not_found: "missing", unsupported_command: "missing", dependency_unavailable: "busy",
  authority_unavailable: "busy", rate_limited: "limited",
};
const byFailure: Record<string, Refusal> = { self: "self", evidence_stale: "stale", conflict: "conflict", refused: "prerequisite", stage: "stage", invalid: "invalid", denied: "denied", busy: "busy", limited: "limited" };

export function refusalOf(err: unknown): Refusal {
  if (!(err instanceof AdminError)) return "unknown";
  return byCode[err.code] ?? byFailure[err.failure] ?? "unknown";
}

const open = (state: string) => state === "awaiting_approval";
const by = (me: string, ...who: (string | undefined)[]): Blocked => (me && who.includes(me) ? "self" : "");

type Steps = { request: FxCommandId; approve: FxCommandId; reject: FxCommandId; act: FxCommandId };

export function approvalGates(a: ApprovalRequest | null, author: string, me: string, steps: Steps): Gate[] {
  const open = !!a && (a.state === "pending" || a.state === "approved");
  if (!open) return [{ command: steps.request, blocked: "" }];
  if (!a.current) return [{ command: steps.request, blocked: me && me === a.requester ? "" : "requested" }];
  const self = by(me, author, a.requester);
  if (a.state === "approved") return [{ command: steps.act, blocked: self }];
  return [{ command: steps.approve, blocked: self }, { command: steps.reject, blocked: self }, { command: steps.act, blocked: self || "unapproved" }];
}

export function versionGates(v: Version, me: string): Gate[] {
  if (v.withdrawal) return [];
  const steps = { request: "fx.policy_request_approval", approve: "fx.policy_approve", reject: "fx.policy_reject", act: "fx.policy_activate" } as const;
  return [...(open(v.state) ? approvalGates(v.approvalRequest, v.author, me, steps) : []), { command: "fx.policy_withdraw", blocked: "" }];
}

export function snapshotGates(s: Snapshot, me: string): Gate[] {
  if (s.state === "withdrawn") return [];
  const steps = { request: "fx.snapshot_request_approval", approve: "fx.snapshot_approve", reject: "fx.snapshot_reject", act: "fx.snapshot_release" } as const;
  return [{ command: "fx.snapshot_check", blocked: "" }, ...(s.state === "prepared" ? approvalGates(s.approvalRequest, s.preparer, me, steps) : []), { command: "fx.snapshot_withdraw", blocked: "" }];
}

export function revisionGates(r: Revision | undefined, me: string): Gate[] {
  const out: Gate[] = [{ command: "fx.observation_record", blocked: "" }];
  if (!r) return out;
  if (r.state === "awaiting_approval") out.push({ command: "fx.observation_approve", blocked: by(me, r.recorder) });
  if (r.state === "void_awaiting_approval") out.push({ command: "fx.void_approve", blocked: by(me, r.voided?.voider) });
  if (r.state === "approval_recorded" || r.state === "awaiting_approval") out.push({ command: "fx.observation_void", blocked: "" });
  return out;
}

export function calendarGates(c: Calendar | null, me: string): Gate[] {
  const out: Gate[] = [{ command: "fx.calendar_record", blocked: "" }];
  const last = c?.revisions[c.revisions.length - 1];
  if (last && open(last.state)) out.push({ command: "fx.calendar_approve", blocked: by(me, last.author) });
  return out;
}

export const keyFields = (k: Key) => ({ source: k.source, series: k.series, base: k.base, quote: k.quote, date: k.date });

export const methods = ["dated", "monthly_average", "fixed", "default_allowed", "ended"] as const;
export type Method = (typeof methods)[number];

export const methodFields: Record<Method, string[]> = {
  fixed: ["unit", "value", "evidence", "construction"],
  dated: ["rate_source", "series", "construction", "pivot", "rule", "max_days", "calendar"],
  monthly_average: ["rate_source", "series", "construction", "pivot", "month", "averaging", "calendar"],
  default_allowed: [],
  ended: [],
};
export const pricingFields = ["spread", "fee", "quote_scale", "quote_mode", "tolerance", "quantum", "amount_mode"];
export const policyFieldsOf = (m: Method) => (m === "ended" || m === "default_allowed" ? [] : [...methodFields[m], ...pricingFields]);

export const units = ["1", "10", "100", "1000", "10000"];
export const quanta = ["1", "0.1", "0.01", "0.001", "0.0001"];
export const modes = ["half_even", "half_up", "toward_zero", "away_from_zero", "floor", "ceiling"];

const date = /^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/;
const currency = /^[A-Z]{3}$/;
const positive = /^(0|[1-9]\d*)(\.\d+)?$/;

export type Rule = "date" | "currency" | "positive" | "share" | "unit" | "quantum" | "whole" | "scale" | "weekend" | "holidays" | "needs" | "pairs" | "quanta" | "offset";
export type Problem = "" | Rule | "accounting" | "same";

const zero = /^0(\.0+)?$/;

export function ruleProblem(rule: Rule, v: string, other = "", accounting = false): Problem {
  const s = v.trim();
  if (!s) return "";
  switch (rule) {
    case "date": return date.test(s) ? "" : rule;
    case "currency": return !currency.test(s) ? rule : s === other ? "same" : "";
    case "positive": return positive.test(s) && !zero.test(s) ? "" : rule;
    case "share": return !positive.test(s) ? rule : accounting && !zero.test(s) ? "accounting" : "";
    case "unit": return units.includes(s) ? "" : rule;
    case "quantum": return quanta.includes(s) ? "" : rule;
    case "whole": return /^[1-9]\d*$/.test(s) ? "" : rule;
    case "scale": return /^[0-8]$/.test(s) ? "" : rule;
    case "weekend": return s.split(",").every((d) => /^[0-6]$/.test(d)) ? "" : rule;
    case "holidays": return s.split(",").every((d) => date.test(d)) ? "" : rule;
    case "needs": return needsProblem(s) ? rule : "";
    case "pairs": return s.split(",").every((p) => /^[A-Z]{3}\/[A-Z]{3}$/.test(p) && p.slice(0, 3) !== p.slice(4)) ? "" : rule;
    case "quanta": return quantaProblem(s) ? rule : "";
    case "offset": return /^-?\d+$/.test(s) && Number(s) >= -720 && Number(s) <= 840 ? "" : rule;
  }
}

export function needsProblem(text: string): boolean {
  return !text.split(";").every((item) => {
    const p = item.split(",");
    return p.length === 6 && ["billing", "accounting", "display"].includes(p[0]) && currency.test(p[1]) && currency.test(p[2]) && p[1] !== p[2] && date.test(p[5]);
  });
}

export function quantaProblem(text: string): boolean {
  const seen = new Set<string>();
  const entries = text.split(",");
  return entries.length > 50 || !entries.every((e) => {
    const [code, q, extra] = e.split(":");
    if (extra !== undefined || !code || !currency.test(code) || !quanta.includes(q ?? "") || seen.has(code)) return false;
    seen.add(code);
    return true;
  });
}

export const examples = {
  rate: { source: "bank", series: "deal", base: "USD", quote: "KRW", date: "2026-11-17", revision: "1", unit: "1", value: "1350", origin: "manual", evidence: "doc-1" },
  calendar: { calendar: "kr", revision: "1", from: "2026-01-01", to: "2026-12-31", weekend: "0,6", holidays: "2026-11-09,2026-12-25", evidence: "gazette-1" },
  policy: { policy: "usd", level: "contract", key: "con-1", purpose: "billing", source: "USD", target: "KRW", version: "1", effective: "2026-11-20", rate_source: "bank", series: "deal",
    construction: "direct", rule: "hold", spread: "0", fee: "0", quote_scale: "2", quote_mode: "half_even", tolerance: "0.0001", quantum: "1", amount_mode: "half_even" },
  needs: { snapshot: "snap-2026-11", needs: "billing,USD,KRW,cust-1,con-1,2026-11-17" },
  feed: { source: "fxsim", series: "close", calendar: "kr", pairs: "USD/KRW,JPY/KRW" },
  quanta: { currency_quanta: "USD:0.01,KRW:1" },
  offset: { offset_minutes: "540" },
};

export const nextNumber = (n: number) => String(n + 1);
