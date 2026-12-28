import { AdminError, attempt, type Attempt } from "../../../service/admin";
import { problemOf, setupIdPattern, type Commander, type Problem, type Reader } from "./api";

export const connectionsPath = "/onboarding/connections";
export const connectionIdPattern = /^conn-[1-9][0-9]{0,8}$/;
export const connectionPageSize = 100;
export const connectionPagesMost = 5;
export const checkCommand = "onboarding.connection_check" as const;

export const connectionStatuses = ["waiting_for_first_export", "receiving_data", "needs_attention"] as const;
export type ConnectionStatus = (typeof connectionStatuses)[number];
const checkStates = ["complete", "partial", "awaiting", "denied", "failed"] as const;
export type CheckState = (typeof checkStates)[number];
const outcomes = ["", "registered", "duplicate", "superseded", "held", "refused"] as const;
export type CheckOutcome = (typeof outcomes)[number];

export type LastCheck = { at: string; state: CheckState; outcome: CheckOutcome; reason: string };
export type Delivery = { at: string; period: string; revision: number; files?: number; rows: number; late: boolean };
export type Held = { period: string; held: number; active: number | null; outcome: "held" | "refused"; reason: string; at: string };

export type Connection = {
  id: string;
  setup: string;
  status: ConnectionStatus;
  stopped: boolean;
  readerConfigured: boolean;
  lastCheckedAt: string | null;
  nextCheckAt: string | null;
  lastCheck: LastCheck | null;
  latest: Delivery | null;
  held: Held[];
};

export type ConnectionPage = { revision: string; rows: Connection[]; next: number | null };

type Raw = Record<string, unknown>;

const invalid = (): never => {
  throw new AdminError("unavailable", [], 0, "", "response_invalid");
};
const record = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : invalid());
const instant = (v: unknown): string =>
  typeof v === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z$/.test(v) && Number.isFinite(Date.parse(v)) ? v : invalid();
const maybeInstant = (v: unknown): string | null => (v === null ? null : instant(v));
const count = (v: unknown, most = Number.MAX_SAFE_INTEGER): number => (Number.isSafeInteger(v) && (v as number) >= 0 && (v as number) <= most ? (v as number) : invalid());
const flag = (v: unknown): boolean => (typeof v === "boolean" ? v : invalid());
const reasonOf = (v: unknown): string => (v === undefined || v === "" ? "" : typeof v === "string" && /^[a-z][a-z0-9_]{0,63}$/.test(v) ? v : invalid());
const period = (v: unknown): string => (typeof v === "string" && /^\d{4}-(0[1-9]|1[0-2])$/.test(v) ? v : invalid());
function oneOf<T extends string>(list: readonly T[], v: unknown): T {
  return typeof v === "string" && (list as readonly string[]).includes(v) ? (v as T) : invalid();
}

function lastCheckOf(v: unknown): LastCheck | null {
  if (v === null) return null;
  const c = record(v);
  return { at: instant(c.at), state: oneOf(checkStates, c.state), outcome: oneOf(outcomes, c.outcome ?? ""), reason: reasonOf(c.reason) };
}

function deliveryOf(v: unknown): Delivery | null {
  if (v === null) return null;
  const d = record(v);
  return { at: instant(d.at), period: period(d.period), revision: count(d.revision), files: d.file_count === undefined ? 1 : count(d.file_count), rows: count(d.rows), late: d.late === undefined ? false : flag(d.late) };
}

function heldOf(v: unknown): Held {
  const h = record(v);
  const active = h.active_revision === null ? null : count(h.active_revision);
  const held = count(h.held_revision);
  if (held < 1 || (active !== null && active < 1)) invalid();
  return { period: period(h.period), held, active, outcome: oneOf(["held", "refused"] as const, h.outcome), reason: reasonOf(h.reason), at: instant(h.at) };
}

export function connectionOf(v: unknown): Connection {
  const r = record(v);
  const id = typeof r.id === "string" && connectionIdPattern.test(r.id) ? r.id : invalid();
  const setup = typeof r.setup === "string" && setupIdPattern.test(r.setup) ? r.setup : invalid();
  if (!Array.isArray(r.held_revisions) || r.held_revisions.length > 1000) invalid();
  return {
    id,
    setup,
    status: oneOf(connectionStatuses, r.status),
    stopped: flag(r.stopped),
    readerConfigured: flag(r.reader_configured),
    lastCheckedAt: maybeInstant(r.last_checked_at),
    nextCheckAt: maybeInstant(r.next_check_at),
    lastCheck: lastCheckOf(r.last_check),
    latest: deliveryOf(r.latest_delivery),
    held: (r.held_revisions as unknown[]).map(heldOf),
  };
}

export function connectionPageOf(v: unknown): ConnectionPage {
  const body = record(v);
  const page = record(body.page);
  if (typeof body.revision !== "string" || !body.revision || !Array.isArray(body.connections) || body.connections.length > connectionPageSize) invalid();
  const next = page.next === undefined ? null : count(page.next);
  const rows = (body.connections as unknown[]).map(connectionOf);
  if (new Set(rows.map((c) => c.id)).size !== rows.length) invalid();
  return { revision: body.revision as string, rows, next };
}

export function connectionsListPath(after: number): string {
  const q = new URLSearchParams({ limit: String(connectionPageSize) });
  if (after > 0) q.set("after", String(after));
  return `${connectionsPath}?${q}`;
}

export type Connections = { revision: string; bySetup: Map<string, Connection> };

export async function readConnections(api: Reader): Promise<Connections> {
  const rows: Connection[] = [];
  let revision = "";
  let after = 0;
  for (let pages = 0; pages < connectionPagesMost; pages++) {
    const page = connectionPageOf(await api.read(connectionsListPath(after)));
    revision ||= page.revision;
    rows.push(...page.rows);
    if (page.next === null) {
      const bySetup = new Map<string, Connection>();
      for (const row of rows) {
        if (bySetup.has(row.setup) || rows.filter((r) => r.id === row.id).length > 1) invalid();
        bySetup.set(row.setup, row);
      }
      return { revision, bySetup };
    }
    if (page.next <= after) invalid();
    after = page.next;
  }
  return invalid();
}

export function connectionClient(api: Commander) {
  const tries = new Map<string, Attempt>();
  return {
    read: () => readConnections(api),
    async check(id: string, revision: string): Promise<string> {
      if (!connectionIdPattern.test(id)) throw new AdminError("invalid", ["id"], 0, "", "invalid_request");
      const key = JSON.stringify([id, revision]);
      const tried = tries.get(key) ?? attempt();
      tries.set(key, tried);
      const outcome = await api.command(checkCommand, id, revision, "", {}, tried);
      tries.delete(key);
      return outcome.state;
    },
  };
}

export type ConnectionClient = ReturnType<typeof connectionClient>;

export type CheckProblem = Problem | "noReader";

export function checkProblemOf(e: unknown): CheckProblem {
  if (e instanceof AdminError && e.code === "prerequisite_failed" && e.fields.includes("reader_not_configured")) return "noReader";
  return problemOf(e);
}

export type ConnState = "waitingAccess" | "waitingExport" | "receiving" | "attention";

export function connStateOf(c: Connection): ConnState {
  if (c.status === "needs_attention") return "attention";
  if (c.status === "receiving_data") return "receiving";
  return c.lastCheck && ["complete", "partial", "awaiting"].includes(c.lastCheck.state) ? "waitingExport" : "waitingAccess";
}

export function accessConfirmed(before: ConnState | null, now: ConnState | null): boolean {
  return before === "waitingAccess" && (now === "waitingExport" || now === "receiving");
}

export type Attention = { kind: "stopped" } | { kind: "denied" } | { kind: "reason"; reason: string } | { kind: "unknown" };

export function attentionOf(c: Connection): Attention | null {
  if (c.status !== "needs_attention") return null;
  if (c.stopped) return { kind: "stopped" };
  const last = c.lastCheck;
  if (!last) return { kind: "unknown" };
  if (last.state === "denied") return { kind: "denied" };
  return last.reason ? { kind: "reason", reason: last.reason } : { kind: "unknown" };
}

export function utcTime(value: string, seconds = false): string {
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? new Date(ms).toISOString().slice(0, seconds ? 19 : 16).replace("T", " ") + " UTC" : "";
}
