import { operationsQuery } from "../../../../shared/scope-query";
import { AdminError } from "../../../../service/admin";
import { decimalForm, idForm, Malformed, type Conservation, type Run, type Version } from "./api";

export const tabs = ["policies", "pools", "simulation", "comparison"] as const;
export type Tab = (typeof tabs)[number];
export const tabOf = (view: string): Tab => ((tabs as readonly string[]).includes(view) ? (view as Tab) : "policies");

export type Landing = { kind: "list" } | { kind: "pool"; id: string; version: number; run: string } | { kind: "unknown" };

export function landingOf(params: URLSearchParams): Landing {
  const id = params.get("pool");
  if (id === null) return { kind: "list" };
  if (!idForm.test(id)) return { kind: "unknown" };
  const text = params.get("version");
  if (text !== null && !/^[1-9]\d{0,5}$/.test(text)) return { kind: "unknown" };
  const run = params.get("run") ?? "";
  if (run && (!idForm.test(run) || text === null)) return { kind: "unknown" };
  return { kind: "pool", id, version: text === null ? 0 : Number(text), run };
}

export function carriedQuery(params: URLSearchParams): URLSearchParams {
  const next = operationsQuery(params);
  for (const k of ["lang", "service", "review", "view"]) {
    const v = params.get(k);
    if (v !== null) next.set(k, v);
  }
  return next;
}

export function poolHref(query: URLSearchParams, id = "", version = 0, run = ""): string {
  const next = new URLSearchParams(query);
  for (const k of ["pool", "version", "run"]) next.delete(k);
  if (id) next.set("pool", id);
  if (id && version > 0) next.set("version", String(version));
  if (id && version > 0 && run) next.set("run", run);
  const q = next.toString();
  return `#/allocations${q ? "?" + q : ""}`;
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

const scaleOf = (v: string) => (v.split(".")[1] ?? "").length;

function scaled(v: string, scale: number): bigint {
  const negative = v.startsWith("-");
  const [int, fraction = ""] = v.replace(/^-/, "").split(".");
  const n = BigInt(int + fraction.padEnd(scale, "0"));
  return negative ? -n : n;
}

function unscaled(n: bigint, scale: number): string {
  const negative = n < 0n;
  const digits = (negative ? -n : n).toString().padStart(scale + 1, "0");
  const out = scale ? digits.slice(0, -scale) + "." + digits.slice(-scale) : digits;
  return (negative ? "-" : "") + out;
}

export function decimalSum(values: string[]): string {
  const scale = Math.max(0, ...values.map(scaleOf));
  return unscaled(values.reduce((sum, v) => sum + scaled(v, scale), 0n), scale);
}

export function decimalEqual(a: string, b: string): boolean {
  if (!decimalForm.test(a) || !decimalForm.test(b)) return false;
  const scale = Math.max(scaleOf(a), scaleOf(b));
  return scaled(a, scale) === scaled(b, scale);
}

export type Cause = { kind: "parts"; gap: string } | { kind: "bearers"; sum: string } | { kind: "flag"; agree: boolean };

export type Balance = { kind: "balanced" } | { kind: "unbalanced"; causes: Cause[]; serverSaid: boolean };

export function balanceOf(c: Conservation): Balance {
  const parts = decimalSum([c.allocated, c.unallocated]);
  const bearers = decimalSum(Object.values(c.byBearer));
  const causes: Cause[] = [];
  if (!decimalEqual(parts, c.total)) causes.push({ kind: "parts", gap: decimalDiff(parts, c.total) });
  if (!decimalEqual(bearers, c.total)) causes.push({ kind: "bearers", sum: bearers });
  if (!c.balanced) causes.push({ kind: "flag", agree: causes.length === 0 });
  return causes.length === 0 ? { kind: "balanced" } : { kind: "unbalanced", causes, serverSaid: c.balanced };
}

export function decimalDiff(a: string, b: string): string {
  const scale = Math.max(scaleOf(a), scaleOf(b));
  return unscaled(scaled(a, scale) - scaled(b, scale), scale);
}

export function bearerOrder(keys: string[]): string[] {
  const order = ["organization", "msp", "unattributed"];
  return [...keys].sort((a, b) => (order.indexOf(a) < 0 ? 99 : order.indexOf(a)) - (order.indexOf(b) < 0 ? 99 : order.indexOf(b)) || a.localeCompare(b));
}

export type Gate = { allowed: true } | { allowed: false; reason: string };

export type Role = "opener" | "starter" | "proposer";

export function rolesOf(version: Version, run: Run | null, viewer: string): Role[] {
  if (!viewer) return [];
  const roles: Role[] = [];
  if (version.opener === viewer) roles.push("opener");
  if (run && run.starter === viewer) roles.push("starter");
  if (run && run.settled.some((s) => s.proposer === viewer)) roles.push("proposer");
  return roles;
}

const roleReason: Record<Role, string> = { opener: "you_opened", starter: "you_started", proposer: "you_proposed" };

export function proposers(run: Run): string[] {
  return [...new Set(run.settled.map((s) => s.proposer))];
}

export const reviewed = (run: Run) => !!run.review && run.review.reviewer !== "";

export type Controls = { approve: Gate | null; review: Gate | null; publish: Gate | null; settle: Gate | null; withdraw: Gate | null };

export function controlsOf(version: Version, run: Run | null, viewer: string): Controls {
  const out: Controls = { approve: null, review: null, publish: null, settle: null, withdraw: null };
  if (version.approval === "awaiting_approval") {
    out.approve = !viewer ? { allowed: false, reason: "viewer_unknown" } : version.opener === viewer ? { allowed: false, reason: "you_opened" } : { allowed: true };
  }
  if (!run) return out;
  const roles = rolesOf(version, run, viewer);
  const separated = (): Gate => (!viewer ? { allowed: false, reason: "viewer_unknown" } : roles.length ? { allowed: false, reason: roleReason[roles[0]] } : { allowed: true });
  const charged = run.purpose === "chargeback";
  if (run.state === "sealed" && charged && !reviewed(run)) out.review = separated();
  if (run.state === "sealed") {
    if (charged) {
      const gate = separated();
      out.publish = !gate.allowed ? gate : !reviewed(run) ? { allowed: false, reason: "not_reviewed" } : { allowed: true };
    } else {
      out.publish = !viewer ? { allowed: false, reason: "viewer_unknown" } : run.purpose === "showback" && version.approval !== "approved" ? { allowed: false, reason: "purpose_not_served" } : { allowed: true };
    }
  }
  if (run.pending) out.settle = !viewer ? { allowed: false, reason: "viewer_unknown" } : run.pending.proposer === viewer ? { allowed: false, reason: "you_proposed_pending" } : { allowed: true };
  if (run.state !== "withdrawn") out.withdraw = run.uses.length > 0 ? { allowed: false, reason: "share_in_use" } : { allowed: true };
  return out;
}

export function publishFields(version: Version, run: Run): Record<string, string> {
  const out: Record<string, string> = { version: String(version.version), run: run.id };
  if (run.purpose !== "chargeback" || !run.review) return out;
  out.digest = run.review.digest;
  if (run.review.current) {
    out.supersedes_version = String(run.review.current.version);
    out.supersedes_run = run.review.current.run;
  }
  return out;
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
