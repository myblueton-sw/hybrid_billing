import { AdminError } from "../../../../service/admin";

export type CaptureRefusal = { reasons: string[]; code: string };

export function captureRefusal(err: unknown): CaptureRefusal {
  if (!(err instanceof AdminError)) return { reasons: [], code: "" };
  const reasons = err.code === "prerequisite_failed" ? err.fields.filter((f) => /^[a-z][a-z0-9_]{0,63}$/.test(f)) : [];
  return { reasons, code: err.code };
}

export function previewRefusal(err: unknown): string {
  if (!(err instanceof AdminError)) return "";
  return err.fields.find((f) => /^[a-z][a-z0-9_]{0,63}$/.test(f)) ?? "";
}

export type ReadProblem = "denied" | "missing" | "failed" | "signed_out";

export function readProblem(err: unknown): ReadProblem {
  const code = err instanceof AdminError ? err.code : "";
  const failure = err instanceof AdminError ? err.failure : "";
  if (code === "unauthenticated" || failure === "unauthenticated") return "signed_out";
  if (code === "permission_denied" || failure === "denied") return "denied";
  if (code === "unsupported_command") return "missing";
  return "failed";
}

export type ReviewFacts = { digest: string; scopeRevision: string; state: string; usable: boolean };

export function reviewFacts(fields: Record<string, string>, id: string): ReviewFacts | null {
  if (fields.review !== id || !/^[a-f0-9]{64}$/.test(fields.digest ?? "")) return null;
  const scopeRevision = fields.recorded_scope_revision ?? "";
  const usable = fields.recorded_state === "eligible" && fields.current_eligibility === "eligible" && /^[1-9][0-9]*$/.test(scopeRevision);
  return { digest: fields.digest, scopeRevision, state: fields.recorded_state ?? "", usable };
}

export function captureValues(policy: { id: string; digest: string }, binding: string, review: string, facts: ReviewFacts): Record<string, string> {
  return { policy: policy.id, policy_digest: policy.digest, binding, input_review: review, input_digest: facts.digest, scope_revision: facts.scopeRevision };
}

export function newId(prefix: string, now: Date, random: () => number = Math.random): string {
  const stamp = now.toISOString().replace(/[-:T]/g, "").slice(0, 8);
  return `${prefix}-${stamp}-${Array.from({ length: 4 }, () => Math.floor(random() * 36).toString(36)).join("")}`;
}

export function inboxHref(request: string, lang: string): string {
  const q = new URLSearchParams({ view: "pending", "approval-q": request });
  if (lang) q.set("lang", lang);
  return "#/approvals?" + q.toString();
}

export function previewHref(request: string, lang: string): string {
  const q = new URLSearchParams({ view: "charges", request });
  if (lang) q.set("lang", lang);
  return "#/billing-runs?" + q.toString();
}

export function fxFacts(fx: Record<string, unknown> | null): [string, string][] {
  if (!fx) return [];
  const out: [string, string][] = [];
  const walk = (o: Record<string, unknown>, prefix: string) => {
    for (const [k, v] of Object.entries(o)) {
      if (typeof v === "string" || typeof v === "number") out.push([prefix + k, String(v)]);
      else if (v && typeof v === "object" && !Array.isArray(v) && !prefix) walk(v as Record<string, unknown>, k + ".");
    }
  };
  walk(fx, "");
  return out.sort(([a], [b]) => a.localeCompare(b));
}

export function requestParam(params: URLSearchParams): string {
  const v = params.get("request") ?? "";
  return /^[A-Za-z0-9._:-]{1,128}$/.test(v) ? v : "";
}

export type PickerState = "loading" | "denied" | "failed" | "empty" | "list";

export function pickerState(status: "idle" | "loading" | "ready" | "error", error: unknown, rows: number): PickerState {
  if (status === "idle" || status === "loading") return "loading";
  if (status === "error") return readProblem(error) === "denied" ? "denied" : "failed";
  return rows === 0 ? "empty" : "list";
}

export function reviewOption(row: { review: string; run: string; account: string; period: string; decidedBy: string; decidedAt: string }): string {
  return [row.period || "—", row.account || "—", row.run || "—", row.decidedBy || "—", row.decidedAt || "—", row.review].join(" · ");
}

export function bindingFacts(b: { binding: string; version: number; run: string; account: string; from: string; to: string } | null): { ref: string; period: string } | null {
  return b && { ref: `${b.binding} · v${b.version} · ${b.run || "—"} · ${b.account || "—"}`, period: `${b.from || "—"} → ${b.to || "—"}` };
}
