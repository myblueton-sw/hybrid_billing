import { AdminError } from "../../../../service/admin";
import { idForm, Malformed, type PoolDetail, type Registered, type Version } from "./api";

export const tabs = ["summary", "costs", "products", "approvals"] as const;
export type Tab = (typeof tabs)[number];
export const tabOf = (view: string): Tab => ((tabs as readonly string[]).includes(view) ? (view as Tab) : "summary");

export type Landing = { kind: "list" } | { kind: "pool"; id: string; version: number } | { kind: "unknown" };

export function landingOf(params: URLSearchParams): Landing {
  const id = params.get("pool");
  if (id === null) return { kind: "list" };
  if (!idForm.test(id)) return { kind: "unknown" };
  const text = params.get("version");
  if (text === null) return { kind: "pool", id, version: 0 };
  if (!/^[1-9]\d{0,5}$/.test(text)) return { kind: "unknown" };
  return { kind: "pool", id, version: Number(text) };
}

export function carriedQuery(params: URLSearchParams): URLSearchParams {
  const next = new URLSearchParams();
  for (const k of ["lang", "service", "review", "view"]) {
    const v = params.get(k);
    if (v !== null) next.set(k, v);
  }
  return next;
}

export function poolHref(query: URLSearchParams, id = "", version = 0): string {
  const next = new URLSearchParams(query);
  next.delete("pool");
  next.delete("version");
  if (id) next.set("pool", id);
  if (id && version > 0) next.set("version", String(version));
  const q = next.toString();
  return `#/cost-pools${q ? "?" + q : ""}`;
}

const whole = /^(\d{4})-(\d{2})-01T00:00:00Z$/;

export function periodText(start: string, end: string): { month: string } | { from: string; to: string } {
  const a = whole.exec(start), b = whole.exec(end);
  if (a && b) {
    const year = Number(a[1]), month = Number(a[2]);
    const nextYear = month === 12 ? year + 1 : year, nextMonth = month === 12 ? 1 : month + 1;
    if (Number(b[1]) === nextYear && Number(b[2]) === nextMonth) return { month: `${a[1]}-${a[2]}` };
  }
  return { from: stamp(start), to: stamp(end) };
}

export function stamp(iso: string): string {
  if (!iso) return "—";
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})(:\d{2})?(\.\d+)?Z$/.exec(iso);
  if (!m) return iso;
  return m[2] === "00:00" ? m[1] : `${m[1]} ${m[2]} UTC`;
}

export type Gate = { allowed: true } | { allowed: false; reason: string };

export type Controls = { approve: Gate | null; withdraw: Gate | null; involved: "opener" | "writer" | "" };

export function involvement(version: Version, viewer: string): "opener" | "writer" | "" {
  if (!viewer) return "";
  if (version.opener === viewer) return "opener";
  return version.writers.includes(viewer) ? "writer" : "";
}

export function controlsOf(version: Version, viewer: string): Controls {
  const involved = involvement(version, viewer);
  if (version.state === "withdrawn") return { approve: null, withdraw: null, involved };
  const withdraw: Gate = version.uses.length > 0 ? { allowed: false, reason: "share_in_use" } : { allowed: true };
  if (version.state === "approval_recorded") return { approve: null, withdraw, involved };
  const ready = version.calculation.reasons.length === 1 && version.calculation.reasons[0] === "approval_not_recorded";
  let approve: Gate = { allowed: true };
  if (!viewer) approve = { allowed: false, reason: "viewer_unknown" };
  else if (involved) approve = { allowed: false, reason: involved === "opener" ? "you_opened" : "you_wrote" };
  else if (!ready) approve = { allowed: false, reason: "not_ready" };
  return { approve, withdraw, involved };
}

export function assetGate(asset: Registered, viewer: string): Gate | null {
  if (!asset.pending) return null;
  if (!viewer) return { allowed: false, reason: "viewer_unknown" };
  if (asset.pending.author === viewer) return { allowed: false, reason: "you_registered" };
  return { allowed: true };
}

export function retentionEarliest(end: string, days: number): Date | null {
  const at = Date.parse(end);
  if (Number.isNaN(at) || !Number.isSafeInteger(days) || days < 1) return null;
  return new Date(at + days * 86400000);
}

export function retentionProblem(value: string, end: string, daysText: string): "" | "short" {
  if (!/^[1-9]\d{0,4}$/.test(daysText)) return "";
  const earliest = retentionEarliest(end, Number(daysText));
  const at = Date.parse(value);
  if (!earliest || Number.isNaN(at)) return "";
  return at < earliest.getTime() ? "short" : "";
}

const scaleOf = (v: string) => (v.split(".")[1] ?? "").length;

function scaled(v: string, scale: number): bigint {
  const negative = v.startsWith("-");
  const [whole, fraction = ""] = v.replace(/^-/, "").split(".");
  const n = BigInt(whole + fraction.padEnd(scale, "0"));
  return negative ? -n : n;
}

function unscaled(n: bigint, scale: number): string {
  const negative = n < 0n;
  const digits = (negative ? -n : n).toString().padStart(scale + 1, "0");
  const text = scale ? (digits.slice(0, -scale) + "." + digits.slice(-scale)).replace(/0+$/, "").replace(/\.$/, "") : digits;
  return (negative ? "-" : "") + text;
}

export function decimalSum(values: string[]): string {
  const scale = Math.max(0, ...values.map(scaleOf));
  return unscaled(values.reduce((sum, v) => sum + scaled(v, scale), 0n), scale);
}

export function isMultiple(amount: string, quantum: string): boolean {
  const scale = Math.max(scaleOf(amount), scaleOf(quantum));
  const unit = scaled(quantum, scale);
  return unit === 0n || scaled(amount, scale) % unit === 0n;
}

export const counted = (v: Version) => v.components.filter((item) => !item.includedIn && item.amount);

export const countedTotal = (v: Version) => decimalSum(counted(v).map((item) => item.amount));

export const offQuantum = (v: Version) => v.calculation.reasons.includes("total_not_multiple_of_quantum");

export function inclusions(detail: PoolDetail): { item: string; kind: string; amount: string; into: string; known: boolean }[] {
  const byId = new Map(detail.version.components.map((c) => [c.id, c]));
  return detail.version.components
    .filter((c) => c.includedIn)
    .map((c) => ({ item: c.id, kind: c.kind, amount: c.amount, into: c.includedIn, known: byId.has(c.includedIn) }));
}

export function bearerOrder(keys: string[]): string[] {
  const order = ["organization", "msp", "unattributed"];
  return [...keys].sort((a, b) => (order.indexOf(a) < 0 ? 99 : order.indexOf(a)) - (order.indexOf(b) < 0 ? 99 : order.indexOf(b)) || a.localeCompare(b));
}

export function kindOrder(keys: string[]): string[] {
  const order = ["depreciation", "lease", "power", "facility", "licence", "operations"];
  return [...keys].sort((a, b) => (order.indexOf(a) < 0 ? 99 : order.indexOf(a)) - (order.indexOf(b) < 0 ? 99 : order.indexOf(b)) || a.localeCompare(b));
}

export type Problem = { kind: "signed-out" } | { kind: "denied"; error: unknown } | { kind: "missing" } | { kind: "failed"; code: string };

export function problemOf(error: unknown): Problem {
  if (error instanceof AdminError) {
    if (error.failure === "unauthenticated") return { kind: "signed-out" };
    if (error.code === "permission_denied" || error.code === "scope_denied" || error.failure === "denied") return { kind: "denied", error };
    if (error.code === "unsupported_command") return { kind: "missing" };
    return { kind: "failed", code: [error.code || error.failure, error.request].filter(Boolean).join(" ") };
  }
  if (error instanceof Malformed) return { kind: "failed", code: error.message };
  return { kind: "failed", code: "unavailable" };
}

export function refusalCode(error: unknown): string {
  if (!(error instanceof AdminError)) return "";
  if (error.code === "prerequisite_failed") return error.fields[0] ?? error.code;
  return error.code;
}
