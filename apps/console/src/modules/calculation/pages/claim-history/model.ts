import type { Locale } from "../../../../shared/types";
import { effectiveRevision } from "./api";
import type { ClaimApplication, ClaimComponent, ClaimHold, ClaimReversal, ClaimRevision, ClaimSource, ContractRef, ContractTrace, Trace } from "./contract";

export type Money = { text: string; exact: string; rounded: boolean };

const groupLocale = (l: Locale) => (l === "ar" ? "ar-AE-u-nu-latn" : l === "ko" ? "ko-KR" : "en-US");

export function currencyDigits(currency: string): number | null {
  try {
    return new Intl.NumberFormat("en-US", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? null;
  } catch {
    return null;
  }
}

function split(value: string): { negative: boolean; int: string; frac: string } {
  const negative = value.startsWith("-");
  const [int, frac = ""] = (negative ? value.slice(1) : value).split(".");
  return { negative, int, frac };
}

export function roundTo(value: string, digits: number): { value: string; rounded: boolean } {
  const { negative, int, frac } = split(value);
  const kept = frac.slice(0, digits).padEnd(digits, "0");
  const dropped = frac.slice(digits);
  let units = BigInt(int + kept);
  if (dropped && dropped[0] >= "5") units += 1n;
  const raw = units.toString().padStart(digits + 1, "0");
  const whole = digits ? raw.slice(0, -digits) : raw;
  const part = digits ? raw.slice(-digits) : "";
  const zero = units === 0n;
  return { value: `${negative && !zero ? "-" : ""}${whole}${part ? "." + part : ""}`, rounded: /[1-9]/.test(dropped) };
}

export function formatMoney(amount: string, currency: string, l: Locale): Money {
  const digits = currencyDigits(currency);
  const shown = digits === null ? { value: amount, rounded: false } : roundTo(amount, digits);
  const { negative, int, frac } = split(shown.value);
  const whole = new Intl.NumberFormat(groupLocale(l)).format(BigInt(int));
  return { text: `${negative ? "−" : ""}${currency} ${whole}${frac ? "." + frac : ""}`, exact: `${currency} ${amount}`, rounded: shown.rounded };
}

export function formatQuantity(value: string, l: Locale): string {
  const { negative, int, frac } = split(value);
  return `${negative ? "−" : ""}${new Intl.NumberFormat(groupLocale(l)).format(BigInt(int))}${frac ? "." + frac : ""}`;
}

export function sumDecimals(values: string[]): string {
  const scale = Math.max(0, ...values.map((v) => split(v).frac.length));
  let total = 0n;
  for (const v of values) {
    const { negative, int, frac } = split(v);
    const units = BigInt(int + frac.padEnd(scale, "0"));
    total += negative ? -units : units;
  }
  const negative = total < 0n;
  const raw = (negative ? -total : total).toString().padStart(scale + 1, "0");
  const whole = scale ? raw.slice(0, -scale) : raw;
  const frac = scale ? raw.slice(-scale).replace(/0+$/, "") : "";
  return `${negative ? "-" : ""}${whole}${frac ? "." + frac : ""}`;
}

export function totalsByCurrency(rows: { amount: string; currency: string }[]): { currency: string; amount: string }[] {
  const by = new Map<string, string[]>();
  for (const r of rows) by.set(r.currency, [...(by.get(r.currency) ?? []), r.amount]);
  return [...by.entries()].sort(([a], [b]) => (a < b ? -1 : 1)).map(([currency, amounts]) => ({ currency, amount: sumDecimals(amounts) }));
}

export type CoverageState = "applied" | "none" | "failed" | "not-applicable" | "no-scope" | "scope-failed";

export type ScopeRow = {
  key: string;
  contract: ContractRef;
  revision?: ClaimRevision;
  component?: ClaimComponent;
  instance: string;
  multiple: boolean;
  coverage: CoverageState;
  applications: ClaimApplication[];
  totals: { currency: string; amount: string }[];
  more: boolean;
};

export function scopeRows(contracts: ContractTrace[], today: string): ScopeRow[] {
  return contracts.flatMap((c): ScopeRow[] => {
    const base = { contract: c.contract, instance: "", multiple: false, applications: [], totals: [], more: false };
    if (c.revisions.kind === "none") return [{ ...base, key: c.contract.id, coverage: "no-scope" }];
    if (c.revisions.kind === "failed") return [{ ...base, key: c.contract.id, coverage: "scope-failed" }];
    const revision = effectiveRevision(c.revisions.value, today);
    if (!revision || revision.components.length === 0) return [{ ...base, key: c.contract.id, revision, coverage: "no-scope" }];
    return revision.components.flatMap((component) =>
      (component.instances.length ? component.instances : [""]).map((instance): ScopeRow => {
        const found = c.coverage.find((x) => x.scope.component === component.id && x.scope.instance === instance);
        const applications = found?.read.kind === "ok" ? found.read.value : [];
        const coverage: CoverageState = !found ? "not-applicable" : found.read.kind === "failed" ? "failed" : applications.length ? "applied" : "none";
        return {
          key: `${c.contract.id}/${component.id}/${instance}`,
          contract: c.contract,
          revision,
          component,
          instance,
          multiple: component.instances.length > 1,
          coverage,
          applications,
          totals: totalsByCurrency(applications),
          more: found?.more ?? false,
        };
      }),
    );
  });
}

export type AppliedRow = { application: ClaimApplication; contract: ContractRef | undefined };

export function contractIndex(trace: Trace): Map<string, ContractRef> {
  return new Map(trace.contracts.map((c) => [c.contract.id, c.contract]));
}

export function appliedRows(trace: Trace, contracts: ContractTrace[]): AppliedRow[] {
  const index = contractIndex(trace);
  const seen = new Map<string, AppliedRow>();
  const detail = new Map(trace.details.flatMap((d) => (d.read.kind === "ok" ? [[d.id, d.read.value] as const] : [])));
  for (const c of contracts) for (const cov of c.coverage) if (cov.read.kind === "ok") for (const a of cov.read.value) seen.set(a.id, { application: detail.get(a.id) ?? a, contract: index.get(a.scope.contract) });
  return [...seen.values()].sort((a, b) => (a.application.start < b.application.start ? -1 : a.application.start > b.application.start ? 1 : a.application.id < b.application.id ? -1 : 1));
}

export type Holder = { application: string; amount: string; customer: string; start: string; end: string };
export type SourceRow = { id: string; source: ClaimSource | null; failed: string; contracts: ContractRef[]; holders: Holder[] };

export function sourceRows(trace: Trace, contracts: ContractTrace[]): SourceRow[] {
  const visible = new Set(contracts.map((c) => c.contract.id));
  const index = contractIndex(trace);
  const owners = new Map<string, Set<string>>();
  const apps = new Map<string, ClaimApplication>();
  for (const c of contracts) for (const cov of c.coverage) if (cov.read.kind === "ok") for (const a of cov.read.value) {
    apps.set(a.id, a);
    if (a.source) owners.set(a.source, (owners.get(a.source) ?? new Set()).add(a.scope.contract));
  }
  const holder = (application: string, amount: string, contract: string): Holder => {
    const a = apps.get(application);
    const ref = index.get(a?.scope.contract ?? contract);
    return { application, amount, customer: ref ? ref.buyerName || ref.buyer : "", start: a?.start ?? "", end: a?.end ?? "" };
  };
  return trace.sources
    .filter((s) => owners.has(s.id))
    .map((s) => ({
      id: s.id,
      source: s.read.kind === "ok" ? s.read.value : null,
      failed: s.read.kind === "failed" ? s.read.code : "",
      contracts: [...(owners.get(s.id) ?? [])].filter((id) => visible.has(id)).map((id) => index.get(id)).filter((x): x is ContractRef => !!x),
      holders: s.read.kind === "ok" ? s.read.value.remaining.map((x) => holder(x.application, x.amount, x.scope.contract)) : [],
    }));
}

export type ReversalRow = { reversal: ClaimReversal; application: ClaimApplication; contract: ContractRef | undefined };

export function reversalRows(trace: Trace, contracts: ContractTrace[]): { rows: ReversalRow[]; failed: string[] } {
  const visible = new Set(contracts.map((c) => c.contract.id));
  const index = contractIndex(trace);
  const rows: ReversalRow[] = [];
  const failed: string[] = [];
  for (const d of trace.details) {
    if (d.read.kind === "failed") failed.push(d.id);
    if (d.read.kind !== "ok" || !visible.has(d.read.value.scope.contract)) continue;
    const application = d.read.value;
    for (const reversal of application.reversals ?? []) rows.push({ reversal, application, contract: index.get(application.scope.contract) });
  }
  return { rows, failed };
}

export type ExternalRow = { application: ClaimApplication; contract: ContractRef };
export type HoldRow = { hold: ClaimHold; contract: ContractRef };

export function referenceRows(contracts: ContractTrace[]) {
  const externals: ExternalRow[] = [];
  const holds: HoldRow[] = [];
  const failed: { contract: ContractRef; what: "externals" | "holds"; code: string }[] = [];
  let more = false;
  for (const c of contracts) {
    if (c.externals.kind === "ok") externals.push(...c.externals.value.map((application) => ({ application, contract: c.contract })));
    if (c.externals.kind === "failed") failed.push({ contract: c.contract, what: "externals", code: c.externals.code });
    if (c.holds.kind === "ok") holds.push(...c.holds.value.map((hold) => ({ hold, contract: c.contract })));
    if (c.holds.kind === "failed") failed.push({ contract: c.contract, what: "holds", code: c.holds.code });
    more ||= c.externalsMore || c.holdsMore;
  }
  return { externals, holds, failed, more };
}

export type Customer = { id: string; name: string };

export function customersOf(trace: Trace): Customer[] {
  const by = new Map<string, Customer>();
  for (const c of trace.contracts) if (c.contract.buyer) by.set(c.contract.buyer, { id: c.contract.buyer, name: c.contract.buyerName });
  return [...by.values()].sort((a, b) => ((a.name || a.id) < (b.name || b.id) ? -1 : 1));
}

export function visibleContracts(trace: Trace, customer: string): ContractTrace[] {
  return customer ? trace.contracts.filter((c) => c.contract.buyer === customer) : trace.contracts;
}

export type Summary = { contracts: number; withScope: number; withoutScope: number; billable: number; applied: number };

export function summaryOf(rows: ScopeRow[], contracts: ContractTrace[]): Summary {
  return {
    contracts: contracts.length,
    withScope: contracts.filter((c) => c.revisions.kind === "ok" && c.revisions.value.length > 0).length,
    withoutScope: contracts.filter((c) => c.revisions.kind === "none").length,
    billable: rows.filter((r) => r.coverage === "applied" || r.coverage === "none" || r.coverage === "failed").length,
    applied: rows.filter((r) => r.coverage === "applied").length,
  };
}
