export const closingStages = ["approve", "issue", "deliver", "settle"] as const;
export const itemStates = ["open", "done", "waived", "held"] as const;
export type ItemState = (typeof itemStates)[number];

export type Policy = { calendarApproval: "on" | "off"; changedBy: string; changedAt: string };
export type Close = { state: "pending" | "closed"; proposer: string; proposedAt: string; approver: string; approvedAt: string; customers: number };
export type Progress = {
  denominator: number; targets: number; done: number; waived: number; held: number; open: number; openPastDue: number; heldPastDue: number; doneLate: number;
  originalDue: string; currentDue: string;
};
export type Stage = { stage: string; days: number; business: boolean; progress: Progress };
export type LastEvent = { kind: string; actor: string; at: string; reason: string; evidenceKind: string; evidenceReference: string };
export type Item = { contract: string; stage: string; state: ItemState; waiverPending: boolean; events: number; last: LastEvent | null };
export type Cycle = {
  id: string; period: string; calendar: string; calendarRevision: number; opener: string; openedAt: string; targets: number; close: Close | null;
};
export type CyclePage = { policy: Policy; cycles: Cycle[]; next: string };
export type CycleDetail = { policy: Policy; cycle: Cycle; stages: Stage[]; items: Item[]; next: string };
export type Reader = { read(path: string): Promise<Record<string, unknown>> };

export class Malformed extends Error {
  constructor(readonly where: string) {
    super("invalid_response:" + where);
  }
}

type Obj = Record<string, unknown>;
const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const timeForm = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;
const zeroTime = "0001-01-01T00:00:00Z";

export const validCycleID = (v: string) => idForm.test(v);

function need(ok: boolean, where: string): void {
  if (!ok) throw new Malformed(where);
}
function obj(v: unknown, where: string): Obj {
  need(!!v && typeof v === "object" && !Array.isArray(v), where);
  return v as Obj;
}
function list(v: unknown, where: string): unknown[] {
  need(Array.isArray(v), where);
  return v as unknown[];
}
function shaped(o: Obj, k: string, form: RegExp, where: string, optional = false): string {
  const v = o[k];
  if (v === undefined && optional) return "";
  need(typeof v === "string" && (v === "" ? optional : form.test(v)), `${where}.${k}`);
  return v as string;
}
function instant(o: Obj, k: string, where: string, optional = false): string {
  const v = shaped(o, k, timeForm, where, optional);
  return v === zeroTime ? "" : v;
}
function count(o: Obj, k: string, where: string): number {
  const v = o[k];
  need(typeof v === "number" && Number.isSafeInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}
function oneOf<T extends string>(o: Obj, k: string, values: readonly T[], where: string): T {
  const v = o[k];
  need(typeof v === "string" && (values as readonly string[]).includes(v), `${where}.${k}`);
  return v as T;
}

function policyOf(v: unknown): Policy {
  const o = obj(v, "policy");
  const p = { calendarApproval: oneOf(o, "calendar_approval", ["on", "off"] as const, "policy"), changedBy: shaped(o, "changed_by", idForm, "policy", true), changedAt: instant(o, "changed_at", "policy", true) };
  need(!p.changedBy === !p.changedAt, "policy.changed_at");
  return p;
}

function closeOf(v: unknown, where: string): Close | null {
  if (v === null) return null;
  const o = obj(v, where);
  const c = {
    state: oneOf(o, "state", ["pending", "closed"] as const, where), proposer: shaped(o, "proposer", idForm, where), proposedAt: instant(o, "proposed_at", where),
    approver: shaped(o, "approver", idForm, where, true), approvedAt: instant(o, "approved_at", where, true), customers: count(o, "customers", where),
  };
  need(c.state === "closed" ? !!c.approver && !!c.approvedAt : !c.approver && !c.approvedAt, `${where}.approver`);
  return c;
}

export function cycleOf(v: unknown, where = "cycle"): Cycle {
  const o = obj(v, where);
  const c = {
    id: shaped(o, "id", idForm, where), period: shaped(o, "period", periodForm, where), calendar: shaped(o, "calendar", idForm, where),
    calendarRevision: count(o, "calendar_revision", where), opener: shaped(o, "opener", idForm, where), openedAt: instant(o, "opened_at", where),
    targets: count(o, "targets", where), close: closeOf(o.close, `${where}.close`),
  };
  need(c.calendarRevision >= 1, `${where}.calendar_revision`);
  return c;
}

function progressOf(v: unknown, where: string): Progress {
  const o = obj(v, where);
  const p = {
    denominator: count(o, "denominator", where), targets: count(o, "targets", where), done: count(o, "done", where), waived: count(o, "waived", where),
    held: count(o, "held", where), open: count(o, "open", where), openPastDue: count(o, "open_past_due", where), heldPastDue: count(o, "held_past_due", where),
    doneLate: count(o, "done_late", where), originalDue: instant(o, "original_due", where), currentDue: instant(o, "current_due", where),
  };
  need(p.done + p.waived + p.held + p.open === p.targets, `${where}.targets`);
  need(p.openPastDue <= p.open && p.heldPastDue <= p.held && p.doneLate <= p.done, `${where}.past_due`);
  return p;
}

function stageOf(v: unknown, where: string): Stage {
  const o = obj(v, where);
  const business = o.business;
  need(typeof business === "boolean", `${where}.business`);
  return { stage: shaped(o, "stage", idForm, where), days: count(o, "days", where), business: business as boolean, progress: progressOf(o.progress, `${where}.progress`) };
}

function itemOf(v: unknown, where: string): Item {
  const o = obj(v, where);
  const waiver = o.waiver === null ? null : obj(o.waiver, `${where}.waiver`);
  const events = count(o, "events", where);
  const e = obj(o.last_event, `${where}.last_event`);
  const last = events === 0 ? null : {
    kind: shaped(e, "kind", idForm, `${where}.last_event`), actor: shaped(e, "actor", idForm, `${where}.last_event`), at: instant(e, "at", `${where}.last_event`),
    reason: shaped(e, "reason", idForm, `${where}.last_event`, true), evidenceKind: shaped(e, "evidence_kind", idForm, `${where}.last_event`, true),
    evidenceReference: shaped(e, "evidence_reference", idForm, `${where}.last_event`, true),
  };
  return { contract: shaped(o, "contract", idForm, where), stage: shaped(o, "stage", idForm, where), state: oneOf(o, "state", itemStates, where), waiverPending: !!waiver, events, last };
}

function envelope(body: Obj): Policy {
  need(body.schema === 1 && body.read_only === true, "envelope");
  return policyOf(body.policy);
}

function nextOf(body: Obj): string {
  return shaped(body, "next", idForm, "envelope", true);
}

export function cyclePageOf(body: Obj): CyclePage {
  const policy = envelope(body);
  const cycles = list(body.cycles, "cycles").map((x, i) => cycleOf(x, `cycles[${i}]`));
  need(new Set(cycles.map((c) => c.id)).size === cycles.length, "cycles.id");
  return { policy, cycles, next: nextOf(body) };
}

export function cycleDetailOf(body: Obj, id: string): CycleDetail {
  const policy = envelope(body);
  const raw = obj(body.cycle, "cycle");
  const cycle = cycleOf(raw);
  need(cycle.id === id, "cycle.id");
  const stages = list(raw.stages, "cycle.stages").map((x, i) => stageOf(x, `cycle.stages[${i}]`));
  const items = list(raw.items, "cycle.items").map((x, i) => itemOf(x, `cycle.items[${i}]`));
  need(new Set(items.map((x) => x.contract + "/" + x.stage)).size === items.length, "cycle.items");
  return { policy, cycle, stages, items, next: nextOf(body) };
}

export async function loadCycles(reader: Reader, after = ""): Promise<CyclePage> {
  return cyclePageOf(await reader.read("/closing/cycles" + (after ? "?after=" + encodeURIComponent(after) : "")));
}

export async function loadCycle(reader: Reader, id: string, after = ""): Promise<CycleDetail> {
  return cycleDetailOf(await reader.read("/closing/cycles/" + encodeURIComponent(id) + (after ? "?after=" + encodeURIComponent(after) : "")), id);
}

export type ContractParty = { customer: string; name: string };

export async function loadContractParties(reader: Reader, period: string): Promise<ReadonlyMap<string, ContractParty>> {
  const body = await reader.read("/bill-runs/" + encodeURIComponent(period));
  const out = new Map<string, ContractParty>();
  for (const row of Array.isArray(body.rows) ? body.rows : []) {
    if (!row || typeof row !== "object" || typeof row.contract !== "string") continue;
    const customer = typeof row.customer === "string" ? row.customer : "";
    const name = typeof row.contract_name === "string" ? row.contract_name : "";
    if (customer || name) out.set(row.contract, { customer, name });
  }
  return out;
}
