import type { Evidence } from "./vocabulary";
import type { Words } from "./copy";
import { titles } from "./copy";

export const previewScenarios = ["normal", "loading", "verified-zero", "empty", "not-received", "unsupported", "denied", "stale", "blocked", "outcome-unknown", "partial", "error", "revoked"] as const;

export type PreviewScenario = (typeof previewScenarios)[number];

export const previewLabel: Record<PreviewScenario, Words> = {
  normal: ["Normal", "정상", "عادي"],
  loading: titles.loading,
  "verified-zero": titles["verified-zero"],
  empty: titles.none,
  "not-received": titles["not-received"],
  unsupported: titles.unsupported,
  denied: titles.denied,
  stale: titles.stale,
  blocked: titles.blocked,
  "outcome-unknown": titles["outcome-unknown"],
  partial: titles.partial,
  error: titles.failure,
  revoked: ["Access revoked", "접근 철회", "تم إلغاء الوصول"],
};

export function previewEvidence(scenario: string): Evidence | null {
  switch (scenario) {
    case "loading":
      return { kind: "loading", scope: "PREVIEW-SCOPE", stage: "PREVIEW-STAGE", checkedAt: "PREVIEW-TIME" };
    case "verified-zero":
      return { kind: "verified-zero", value: "0 PREVIEW", basis: "PREVIEW-BASIS" };
    case "empty":
      return { kind: "none", object: "PREVIEW-OBJECT" };
    case "not-received":
      return { kind: "not-received", awaited: "PREVIEW-SOURCE", checkedAt: "PREVIEW-TIME" };
    case "unsupported":
      return { kind: "unsupported", limit: "PREVIEW-LIMIT" };
    case "denied":
      return { kind: "denied", action: "PREVIEW-ACTION", target: "PREVIEW-TARGET" };
    case "stale":
      return { kind: "stale", value: "PREVIEW-VALUE", asOf: "PREVIEW-TIME", refresh: "PREVIEW-REFRESH", impact: "PREVIEW-IMPACT" };
    case "blocked":
      return { kind: "blocked", code: "PREVIEW-CODE", basis: "PREVIEW-BASIS", owner: "PREVIEW-OWNER", condition: "PREVIEW-CONDITION" };
    case "outcome-unknown":
      return { kind: "outcome-unknown", requestId: "PREVIEW-REQUEST", lookedUp: "PREVIEW-TIME" };
    case "partial":
      return { kind: "partial" };
    case "error":
      return { kind: "failure", explanation: "PREVIEW-EXPLANATION", requestId: "PREVIEW-REQUEST" };
    default:
      return null;
  }
}
