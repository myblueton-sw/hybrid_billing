import type { Entry, Key, Posting, Snapshot } from "./api";

export type Problem = "signed_out" | "denied" | "not_found" | "invalid" | "stopped" | "authority" | "limited" | "unavailable";

export function problemOf(e: unknown): Problem {
  const code = e && typeof e === "object" && "code" in e ? String((e as { code: unknown }).code) : "";
  const failure = e && typeof e === "object" && "failure" in e ? String((e as { failure: unknown }).failure) : "";
  if (code === "unauthenticated" || code === "csrf_refused" || failure === "unauthenticated") return "signed_out";
  if (code === "permission_denied" || failure === "denied") return "denied";
  if (code === "unsupported_command") return "not_found";
  if (code === "invalid_request" || failure === "invalid") return "invalid";
  if (code === "dependency_unavailable" || failure === "busy") return "stopped";
  if (code === "authority_unavailable") return "authority";
  if (code === "rate_limited" || failure === "limited") return "limited";
  return "unavailable";
}

export const views = ["overview", "charges", "rates", "fetches", "policies", "snapshots", "calendars", "postings"] as const;
export type View = (typeof views)[number];
export const viewOf = (raw: string | null): View => ((views as readonly string[]).includes(raw ?? "") ? (raw as View) : "overview");

export const pair = (base: string, quote: string) => `${base}/${quote}`;
export const keyText = (k: Key) => `${k.source} · ${k.series}`;
export const rateText = (unit: number, base: string, value: string, quote: string) => (value ? `${unit || 1} ${base} = ${value} ${quote}` : "");
export const money = (currency: string, amount: string) => (amount ? `${currency} ${amount}`.trim() : "");

export type Applied = { state: "one"; entry: Entry } | { state: "several"; count: number } | { state: "none" };

export function appliedEntry(snapshot: Snapshot, source: string, target: string, customer: string): Applied {
  const found = snapshot.entries.filter((e) => e.kind === "rate" && e.need.purpose === "billing" && e.need.source === source && e.need.target === target && e.need.customer === customer);
  if (found.length === 1) return { state: "one", entry: found[0] };
  return found.length ? { state: "several", count: found.length } : { state: "none" };
}

export type LabelledAmount = { part: "source" | "billing" | "accounting"; currency: string; amount: string };

export function postingAmounts(p: Posting, line: { source: string; billing: string; accounting: string }): LabelledAmount[] {
  return [
    { part: "source", currency: p.sourceCurrency, amount: line.source },
    { part: "billing", currency: p.billingCurrency, amount: line.billing },
    { part: "accounting", currency: p.booksCurrency, amount: line.accounting },
  ];
}

export const converted = (p: Posting) => p.sourceCurrency !== "" && p.sourceCurrency !== p.billingCurrency;

export function quantumOf(quanta: string[]) {
  return quanta.map((q) => { const [currency, quantum = ""] = q.split(":"); return { currency, quantum }; });
}

export const offsetText = (minutes: number) => {
  const sign = minutes < 0 ? "-" : "+", m = Math.abs(minutes);
  return `UTC${sign}${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
};
