import { snapshotOf, postingOf, type Snapshot, type Posting } from "./api";

export const hash = "b".repeat(64);
export const entry = (over: Record<string, unknown> = {}, need: Record<string, unknown> = {}) => ({
  need: { id: "n1", purpose: "billing", source: "USD", target: "KRW", customer: "acme", contract: "c1", date: "2026-11-30", ...need },
  kind: "rate", reason: "", level: "customer", policy: "usd-krw", version: 3, method: "dated", construction: "direct", date_used: "2026-11-28",
  quoted_rate: "1350.50", unit: 1, spread: "0.0100", sales_rate: "1364.0050", fee: "0.001", quantum: "1", amount_mode: "half_up", quote_mode: "half_up", ...over,
});
export const rawSnapshot = (entries: unknown[] = [entry()]) => ({
  id: "snap-1", preparer: "alice", prepared_at: "2026-12-01T00:00:00Z", entries, held: 0, content_digest: hash, digest: hash, state: "released",
  release: { releaser: "bob", reference: "r", at: "2026-12-01T01:00:00Z" }, withdrawal: null, mark: 0, changed: [],
  bound_candidates: [{ id: "cand-1", digest: hash, state: "current" }],
});
export const snapshot = (entries?: unknown[]): Snapshot => snapshotOf(rawSnapshot(entries));
export const rawPosting = () => ({
  label: "fx_posting_intent_v1", workspace: "ws", document: "final-1", final_digest: hash, issuance_source_digest: hash, candidate: "cand-1", candidate_digest: hash,
  snapshot: "acct-1", snapshot_digest: hash, content_digest: hash, need: "need-a", source_currency: "USD", billing_currency: "KRW", books_currency: "EUR", erp_scale: 0,
  billing_total: "1215000", accounting_total: "840.12", accounting_once: "840.13", accounting_difference: "-0.01", state: "recorded_not_sent",
  lines: [{ line: "erp-1", source: "900.00", billing: "1215000", accounting: "840.12" }],
});
export const posting = (): Posting => postingOf(rawPosting());
export const rawCandidate = (over: Record<string, unknown> = {}) => ({
  id: "cand-1", digest: hash, customer: "acme", legal_entity: "acme-kr", from: "2026-11-01", to: "2026-12-01", rating_total: "900.00", currency: "USD", cost_basis: "billed",
  lines: 2, excluded: 0, has_held_rule: false, converted_total: "1215045", converted_currency: "KRW", fx_snapshot: "snap-1", ...over,
});
export const rawFx = (over: Record<string, unknown> = {}) => ({
  snapshot: "snap-1", snapshot_digest: hash, content_digest: hash, use: "billing", source_currency: "USD", source_total: "900.00", currency: "KRW",
  amounts: "1215000", amount_once: "1214999", amount_difference: "1", fees: "45", fee_once: "45", fee_difference: "0", total: "1215045",
  rate: { level: "customer", policy: "usd-krw", version: 3, method: "dated", date: "2026-11-30", date_used: "2026-11-28", month: "", quoted_rate: "1350.50", unit: 1, sales_rate: "1364.0050", fee: "0.001", quantum: "1", amount_mode: "half_up" },
  ...over,
});
