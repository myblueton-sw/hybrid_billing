import { canonicalScope } from "./scope-query";

export const alwaysScoped = ["scope", "le", "customer", "contract", "period", "ccy", "asof"] as const;

export const ownSelection: Record<string, readonly string[]> = { O03: ["contract"] };

export function scopeSignature(screen: string, declared: readonly string[], query: URLSearchParams): string {
  const canonical = canonicalScope(query, screen);
  const own = ownSelection[screen] ?? [];
  const keys = [...new Set([...alwaysScoped, ...declared])].filter((k) => k !== "lang" && !own.includes(k)).sort();
  return keys.map((k) => `${k}=${canonical.get(k) ?? ""}`).join("&");
}
