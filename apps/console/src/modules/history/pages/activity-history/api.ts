export const groups = ["contract", "pricing", "charge", "closing", "organization", "access", "sources", "other"] as const;
export type Group = (typeof groups)[number];

export type Entry = {
  sequence: number;
  at: string;
  actor: string;
  actorName: string;
  path: string;
  command: string;
  group: Group;
  target: string;
  targetName: string;
  outcome: string;
  replay: boolean;
};

export type Person = { id: string; name: string };

export type HistoryPage = {
  now: string;
  retentionHours: number;
  retainedFrom: string;
  entries: Entry[];
  next: string;
  scanStopped: boolean;
  scanBudget: number;
  actors: Person[];
};

export type Filters = { group: string; actor: string; from: string; to: string };

export type Reader = { read(path: string): Promise<Record<string, unknown>> };

export class ReadRefused extends Error {
  constructor(readonly failure: "unauthenticated" | "denied", readonly code: string) {
    super(failure);
  }
}

class Malformed extends Error {
  constructor(where: string) {
    super("invalid_response:" + where);
  }
}

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);
const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;
const instant = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;
const dayPattern = /^\d{4}-\d{2}-\d{2}$/;

function need(ok: boolean, where: string) {
  if (!ok) throw new Malformed(where);
}
function str(o: Obj, k: string, where: string): string {
  const v = o[k];
  need(typeof v === "string" && v.length <= 4096 && !/[\u0000-\u001f\u007f]/.test(v), `${where}.${k}`);
  return v as string;
}
function ident(o: Obj, k: string, where: string): string {
  const v = str(o, k, where);
  need(v === "" || idPattern.test(v), `${where}.${k}`);
  return v;
}
function stamp(o: Obj, k: string, where: string, optional: boolean): string {
  const v = str(o, k, where);
  need(v === "" ? optional : instant.test(v), `${where}.${k}`);
  return v;
}
function count(o: Obj, k: string, where: string): number {
  const v = o[k];
  need(typeof v === "number" && Number.isSafeInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}

export function entryOf(raw: unknown, index: number): Entry {
  const where = `entries[${index}]`;
  need(isObj(raw), where);
  const o = raw as Obj;
  const group = str(o, "group", where);
  need((groups as readonly string[]).includes(group), `${where}.group`);
  need(typeof o.replay === "boolean", `${where}.replay`);
  const sequence = count(o, "sequence", where);
  need(sequence > 0, `${where}.sequence`);
  return {
    sequence,
    at: stamp(o, "at", where, true),
    actor: ident(o, "actor", where),
    actorName: str(o, "actor_name", where),
    path: ident(o, "path", where),
    command: ident(o, "command", where),
    group: group as Group,
    target: ident(o, "target", where),
    targetName: str(o, "target_name", where),
    outcome: ident(o, "outcome", where),
    replay: o.replay as boolean,
  };
}

export function pageOf(raw: unknown): HistoryPage {
  need(isObj(raw), "page");
  const o = raw as Obj;
  need(Array.isArray(o.entries) && Array.isArray(o.actors), "page.lists");
  need(typeof o.scan_stopped === "boolean", "page.scan_stopped");
  const next = str(o, "next", "page");
  need(next === "" || /^[1-9]\d{0,19}$/.test(next), "page.next");
  return {
    now: stamp(o, "now", "page", false),
    retentionHours: count(o, "retention_hours", "page"),
    retainedFrom: stamp(o, "retained_from", "page", true),
    entries: (o.entries as unknown[]).map(entryOf),
    next,
    scanStopped: o.scan_stopped as boolean,
    scanBudget: count(o, "scan_budget", "page"),
    actors: (o.actors as unknown[]).map((a, i) => {
      need(isObj(a), `actors[${i}]`);
      return { id: ident(a as Obj, "id", `actors[${i}]`), name: str(a as Obj, "name", `actors[${i}]`) };
    }),
  };
}

export function localDayStart(day: string): string {
  if (!dayPattern.test(day)) return "";
  const [y, m, d] = day.split("-").map(Number);
  const at = new Date(y, m - 1, d);
  return at.getFullYear() === y && at.getMonth() === m - 1 && at.getDate() === d ? at.toISOString().replace(/\.\d{3}Z$/, "Z") : "";
}

export function localDayEnd(day: string): string {
  const start = localDayStart(day);
  if (!start) return "";
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y, m - 1, d + 1).toISOString().replace(/\.\d{3}Z$/, "Z");
}

export function periodProblem(f: Filters): "" | "from" | "to" | "order" {
  if (f.from && !localDayStart(f.from)) return "from";
  if (f.to && !localDayStart(f.to)) return "to";
  if (f.from && f.to && f.from > f.to) return "order";
  return "";
}

export function historyPath(f: Filters, before = "", limit = 0): string {
  const q = new URLSearchParams();
  if ((groups as readonly string[]).includes(f.group)) q.set("group", f.group);
  if (idPattern.test(f.actor)) q.set("actor", f.actor);
  if (!periodProblem(f)) {
    if (f.from) q.set("from", localDayStart(f.from));
    if (f.to) q.set("to", localDayEnd(f.to));
  }
  if (before) q.set("before", before);
  if (limit) q.set("limit", String(limit));
  const s = q.toString();
  return "/history" + (s ? "?" + s : "");
}

function refusal(e: unknown): Error {
  const failed = e as { failure?: unknown; code?: unknown; message?: unknown };
  const code = typeof failed?.code === "string" && failed.code ? failed.code : typeof failed?.message === "string" ? failed.message : "unavailable";
  if (failed?.failure === "unauthenticated") return new ReadRefused("unauthenticated", code);
  if (failed?.failure === "denied") return new ReadRefused("denied", code);
  return Object.assign(new Error(code), { code });
}

export async function loadPage(reader: Reader, f: Filters, before = ""): Promise<HistoryPage> {
  let raw: unknown;
  try {
    raw = await reader.read(historyPath(f, before));
  } catch (e) {
    throw refusal(e);
  }
  return pageOf(raw);
}

export async function loadEntry(reader: Reader, sequence: number): Promise<{ page: HistoryPage; entry: Entry | undefined }> {
  let raw: unknown;
  try {
    raw = await reader.read(historyPath({ group: "", actor: "", from: "", to: "" }, String(sequence + 1), 1));
  } catch (e) {
    throw refusal(e);
  }
  const page = pageOf(raw);
  return { page, entry: page.entries.find((x) => x.sequence === sequence) };
}
