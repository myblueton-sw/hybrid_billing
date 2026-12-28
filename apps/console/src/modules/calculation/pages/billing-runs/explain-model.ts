import type { Layer, Line } from "./explain-api";
import { padMinor } from "./runs-model";

const decimal = /^(-?)(\d+)(?:\.(\d+))?$/;
const rational = /^(-?\d+)\/(\d+)$/;
const contractForm = /^[A-Za-z0-9._:-]{1,128}$/;

type Scaled = { n: bigint; scale: number };

function scaled(v: string): Scaled | null {
  const m = decimal.exec(v);
  if (!m) return null;
  const fraction = m[3] ?? "";
  const n = BigInt(m[2] + fraction);
  return { n: m[1] ? -n : n, scale: fraction.length };
}

function divide(num: bigint, den: bigint, digits: number): { text: string; exact: boolean } {
  const negative = num < 0n !== den < 0n && num !== 0n;
  const a = num < 0n ? -num : num, b = den < 0n ? -den : den;
  const factor = 10n ** BigInt(digits);
  const whole = (a * factor) / b;
  const rest = (a * factor) % b;
  const twice = rest * 2n;
  const up = twice > b || (twice === b && whole % 2n === 1n);
  const q = whole + (up ? 1n : 0n);
  const s = q.toString().padStart(digits + 1, "0");
  const intPart = s.slice(0, s.length - digits);
  const frac = s.slice(s.length - digits).replace(/0+$/, "");
  const text = (negative && q !== 0n ? "-" : "") + intPart + (frac ? "." + frac : "");
  return { text, exact: rest === 0n };
}

export function unitCostOf(cost: string, quantity: string, digits = 6): { text: string; exact: boolean } | null {
  const c = scaled(cost), q = scaled(quantity);
  if (!c || !q || q.n === 0n) return null;
  const num = c.n * 10n ** BigInt(q.scale), den = q.n * 10n ** BigInt(c.scale);
  return divide(num, den, digits);
}

export function unitCost(cost: string, quantity: string, digits = 6): string {
  return unitCostOf(cost, quantity, digits)?.text ?? "";
}

export function groupDigits(v: string): string {
  const m = decimal.exec(v);
  if (!m) return v;
  return m[1] + m[2].replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (m[3] !== undefined ? "." + m[3] : "");
}

const nonMoneySteps = new Set(["quantity", "included", "above_included"]);
const rateSteps = new Set(["base", "discount"]);
const unitSteps = new Set(["base_amount", "passed_amount"]);

export type StepValue = { text: string; exact: boolean; raw: string };

export function stepValue(v: string, step: string, currency: string): StepValue {
  const n = numberText(v);
  const money = !nonMoneySteps.has(step) && currency;
  return { text: money ? `${groupDigits(padMinor(n.text, currency))} ${currency}` : groupDigits(n.text), exact: n.exact, raw: v };
}

export function recordedMoney(v: string, currency: string): string {
  return `${groupDigits(padMinor(v, currency))} ${currency}`;
}

export type ParamKind = "rate" | "unit" | "value";

export function paramOf(step: string, parameter: string): { kind: ParamKind; text: string } | null {
  if (!parameter) return null;
  if (rateSteps.has(step)) return { kind: "rate", text: percentOf(parameter) };
  if (unitSteps.has(step)) return { kind: "unit", text: groupDigits(parameter) };
  return { kind: "value", text: groupDigits(numberText(parameter).text) };
}

export function numberText(v: string, digits = 6): { text: string; exact: boolean } {
  const r = rational.exec(v);
  if (r) {
    const den = BigInt(r[2]);
    if (den === 0n) return { text: v, exact: true };
    return divide(BigInt(r[1]), den, digits);
  }
  return { text: v, exact: true };
}

export function percentOf(rate: string): string {
  const s = scaled(rate);
  if (!s) return rate;
  return divide(s.n * 100n, 10n ** BigInt(s.scale), 4).text + "%";
}

export function rateOf(layers: readonly Layer[], candidate: string, rule: string): string {
  const layer = layers.find((x) => x.candidate === candidate);
  const trace = layer?.traces.find((t) => t.rule === rule);
  return trace?.steps.find((s) => s.name === "base" && s.parameter !== "")?.parameter ?? "";
}

export function chargeOf(params: URLSearchParams): string {
  const v = params.get("charge") ?? "";
  return contractForm.test(v) ? v : "";
}

export function chargeHref(period: string, contract: string, query: URLSearchParams): string {
  const next = new URLSearchParams(query);
  for (const k of ["charge", "row", "view"]) next.delete(k);
  const q = next.toString();
  return `#/billing-runs/${encodeURIComponent(period)}/${encodeURIComponent(contract)}${q ? "?" + q : ""}`;
}

export function sourceHref(line: Line, period: string, lang: string): string {
  const q = new URLSearchParams({ lang: lang || "en", view: "rows", source: "collected", "focus-period": period });
  if (line.provider) q.set("focus-provider", line.provider);
  if (line.account) q.set("focus-account", line.account);
  return `#/source-data?${q}`;
}

const hintPaths: Record<string, { path: string; view?: string }> = {
  "charge_binding.propose": { path: "/rates", view: "setup" },
  "charge_binding.approve": { path: "/rates", view: "setup" },
  "charge_link.record": { path: "/rates", view: "setup" },
  "pricing_policy.propose": { path: "/rates", view: "setup" },
  "pricing_policy.capture": { path: "/billing-runs", view: "charges" },
  "normalization.normalization_run": { path: "/source-data", view: "rows" },
  "normalization.normalized_run_replace_propose": { path: "/source-data", view: "rows" },
};

export function hintHref(command: string, lang: string): string {
  const at = hintPaths[command];
  if (!at) return "";
  const q = new URLSearchParams();
  if (lang) q.set("lang", lang);
  if (at.view) q.set("view", at.view);
  const s = q.toString();
  return `#${at.path}${s ? "?" + s : ""}`;
}

export function appendLines(prior: readonly Line[], page: readonly Line[]): Line[] {
  const seen = new Set(prior.map((l) => `${l.candidate}|${l.id}`));
  return [...prior, ...page.filter((l) => !seen.has(`${l.candidate}|${l.id}`))];
}

export function chargeDifference(value: string, basis: string, add = false) {
  if (!/^-?(0|[1-9]\d{0,37})(\.\d{1,38})?$/.test(value)) return null;
  const a = scaled(value), b = scaled(basis);
  if (!a || !b) return null;
  const digits = Math.max(a.scale, b.scale, 1);
  const n = a.n * 10n ** BigInt(digits - a.scale);
  const base = b.n * 10n ** BigInt(digits - b.scale);
  return divide(add ? base + n : n - base, 10n ** BigInt(digits), digits).text;
}
