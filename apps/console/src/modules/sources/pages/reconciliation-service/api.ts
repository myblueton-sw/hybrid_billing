import type { AdminClient } from "../../../../service/admin";
import { AdminError } from "../../../../service/admin";

export type Rights = { run: boolean; explain: boolean; approve: boolean };

export type RunRow = {
  run: string; evicted: boolean; basis: string; issuer: string; account: string; document: string; revision: number; currency: string; state: string;
  verdict: string; superseded: boolean; opened: string; changed: string;
};

export type RunList = { rows: RunRow[]; total: number; after: number; limit: number; serverRevision: string; rights: Rights | null };

export type Readiness = { verdict: string; reasons: string[]; cost: string; notes: string[] };
export type Category = { category: string; amount: string; lines: number };
export type DocumentLink = { period: string; manifest: number; artifact: string; content: string; extracted: boolean; lines: number };
export type CountedLink = { runs: string[]; rows: number; digest: string };
export type BillingLink = { customer: string; period: string; artifact: string; sealed: boolean; linked: string };
export type PendingVoid = { reason: string; state: string; proposer: string; proposed: string };
export type PoolBalance = { kind: string; pool: string; version: number; poolRun: string; total: string; allocated: string; residual: string };

export type LiveRun = {
  kind: "live"; run: string; basis: string; issuer: string; account: string; document: string; revision: number; currency: string; total: string; state: string;
  superseded: boolean; internal: string; internalPosted: boolean; explained: string; residual: string; voidReason: string; profile: number; lines: number;
  opened: string; changed: string; lineStanding: string; readiness: Readiness; recorded: { verdict: string; reconciled: boolean; unchecked: number };
  categories: Category[]; documentLink: DocumentLink | null; countedLink: CountedLink | null; billingLink: BillingLink | null; pendingVoid: PendingVoid | null;
  poolBalance: PoolBalance | null; refusals: { void: string[]; correction: string[] }; serverRevision: string;
};

export type Tombstone = {
  basis: string; issuer: string; account: string; document: string; revision: number; currency: string; customer: string; period: string; profile: number; state: string;
  wasClosed: boolean; verdict: string; voidReason: string; corrected: boolean; superseded: boolean; total: string; internal: string; explained: string; residual: string;
  parts: number; lines: number; unchecked: number; closes: number; reconciled: boolean; rows: number; digest: string; artifact: string; sealed: boolean;
  opened: string; changed: string; evictedAt: string;
};

export type EvictedRun = { kind: "tombstone"; run: string; tombstone: Tombstone };
export type RunDetail = LiveRun | EvictedRun;

export type Part = { part: string; amount: string; currency: string; kind: string; source: string };
export type CheckAsRecorded = { item: string; amount: string; currency: string; digest: string; artifact: string; extracted: boolean; at: string };
export type Line = { line: string; category: string; amount: string; currency: string; itemType: string; item: string; evidence: string; check: CheckAsRecorded | null };
export type Close = { at: string; verdict: string; lines: number; explained: string; residual: string };
export type Page<T> = { rows: T[]; total: number; after: number; limit: number };
export type Records<T> = { kind: "page"; page: Page<T> } | { kind: "tombstone"; run: string; tombstone: Tombstone };

export type ProfileVersion = {
  version: number; name: string; scopeRule: string; bases: string[]; splitDocuments: boolean; priceEvidence: string; provisional: boolean; state: string;
  proposer: string; approver: string; proposed: string; decided: string;
};
export type Profile = { active: ProfileVersion | null; pending: ProfileVersion | null; serverRevision: string };

export type CorrectionRecord = {
  from: number; to: number; state: string; proposer: string; approver: string; closer: string; closing: string; voided: string[]; proposed: string; decided: string;
};
export type Blocker = { run: string; revision: number; evicted: boolean; reasons: string[] };
export type DocumentRevisions = {
  issuer: string; account: string; document: string; currentRevision: number; currentRuns: { run: string; currency: string; state: string; verdict: string }[];
  superseded: { total: number; runs: string[] }; pending: CorrectionRecord | null; corrections: CorrectionRecord[]; blockers: { total: number; runs: Blocker[] }; serverRevision: string;
};
export type DocumentKey = { issuer: string; account: string; document: string };

type Raw = Record<string, unknown>;
const bad = () => new AdminError("invalid");
const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : (() => { throw bad(); })());
const maybe = (v: unknown): Raw | null => (v === null || v === undefined ? null : obj(v));
const str = (v: unknown): string => (typeof v === "string" ? v : v === undefined || v === null ? "" : (() => { throw bad(); })());
const count = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? v : v === undefined || v === null ? 0 : (() => { throw bad(); })());
const flag = (v: unknown): boolean => (typeof v === "boolean" ? v : v === undefined || v === null ? false : (() => { throw bad(); })());
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : v === undefined || v === null ? [] : (() => { throw bad(); })());
const strs = (v: unknown): string[] => list(v).map(str);
const id = (v: unknown): string => { const s = str(v); if (!s) throw bad(); return s; };

export function rightsOf(v: unknown): Rights | null {
  if (v === null || v === undefined) return null;
  const r = obj(v);
  if (typeof r.run !== "boolean" || typeof r.explain !== "boolean" || typeof r.approve !== "boolean") throw bad();
  return { run: r.run, explain: r.explain, approve: r.approve };
}

export function runRowOf(v: unknown): RunRow {
  const r = obj(v);
  return {
    run: id(r.run), evicted: flag(r.evicted), basis: str(r.basis), issuer: str(r.issuer), account: str(r.account), document: str(r.document), revision: count(r.revision),
    currency: str(r.currency), state: str(r.state), verdict: str(r.verdict_as_recorded), superseded: flag(r.superseded), opened: str(r.opened), changed: str(r.changed),
  };
}

export function runListOf(v: unknown): RunList {
  const r = obj(v);
  if (!Array.isArray(r.runs)) throw bad();
  return { rows: r.runs.map(runRowOf), total: count(r.total), after: count(r.after), limit: count(r.limit), serverRevision: str(r.server_revision), rights: rightsOf(r.rights) };
}

export function tombstoneOf(v: unknown): Tombstone {
  const t = obj(v);
  return {
    basis: str(t.basis), issuer: str(t.issuer), account: str(t.account), document: str(t.document), revision: count(t.revision), currency: str(t.currency), customer: str(t.customer),
    period: str(t.period), profile: count(t.profile), state: str(t.state), wasClosed: flag(t.was_closed), verdict: str(t.verdict_as_recorded), voidReason: str(t.void_reason),
    corrected: flag(t.corrected), superseded: flag(t.superseded), total: str(t.total), internal: str(t.internal), explained: str(t.explained), residual: str(t.residual),
    parts: count(t.parts), lines: count(t.lines), unchecked: count(t.unchecked_as_recorded), closes: count(t.closes), reconciled: flag(t.reconciled_as_recorded), rows: count(t.rows),
    digest: str(t.digest), artifact: str(t.artifact), sealed: flag(t.sealed), opened: str(t.opened), changed: str(t.changed), evictedAt: str(t.evicted_at),
  };
}

function readinessOf(v: unknown): Readiness {
  const r = obj(v);
  return { verdict: str(r.verdict), reasons: strs(r.reasons), cost: str(r.cost), notes: strs(r.notes) };
}

export function runDetailOf(v: unknown): RunDetail {
  const r = obj(v);
  const run = id(r.run);
  if (r.evicted === true) return { kind: "tombstone", run, tombstone: tombstoneOf(r.tombstone) };
  if (r.evicted !== false) throw bad();
  const recorded = obj(r.recorded);
  const doc = maybe(r.document_link), counted = maybe(r.counted_link), billing = maybe(r.billing_link), pending = maybe(r.pending_void), pool = maybe(r.pool_balance);
  const refusals = obj(r.refusals);
  return {
    kind: "live", run, basis: str(r.basis), issuer: str(r.issuer), account: str(r.account), document: str(r.document), revision: count(r.revision), currency: str(r.currency),
    total: str(r.total), state: str(r.state), superseded: flag(r.superseded), internal: str(r.internal), internalPosted: flag(r.internal_posted), explained: str(r.explained),
    residual: str(r.residual), voidReason: str(r.void_reason), profile: count(r.profile), lines: count(r.lines), opened: str(r.opened), changed: str(r.changed),
    lineStanding: str(r.line_standing), readiness: readinessOf(r.readiness),
    recorded: { verdict: str(recorded.verdict), reconciled: flag(recorded.reconciled), unchecked: count(recorded.unchecked) },
    categories: list(r.categories).map((x) => { const c = obj(x); return { category: str(c.category), amount: str(c.amount), lines: count(c.lines) }; }),
    documentLink: doc && { period: str(doc.period), manifest: count(doc.manifest), artifact: str(doc.artifact), content: str(doc.content), extracted: flag(doc.extracted), lines: count(doc.lines) },
    countedLink: counted && { runs: strs(counted.runs), rows: count(counted.rows), digest: str(counted.digest) },
    billingLink: billing && { customer: str(billing.customer), period: str(billing.period), artifact: str(billing.artifact), sealed: flag(billing.sealed_as_recorded), linked: str(billing.linked) },
    pendingVoid: pending && { reason: str(pending.reason), state: str(pending.state), proposer: str(pending.proposer), proposed: str(pending.proposed) },
    poolBalance: pool && { kind: str(pool.kind), pool: str(pool.pool), version: count(pool.version), poolRun: str(pool.pool_run), total: str(pool.total), allocated: str(pool.allocated), residual: str(pool.residual) },
    refusals: { void: strs(refusals.void), correction: strs(refusals.correction) }, serverRevision: str(r.server_revision),
  };
}

function recordsOf<T>(v: unknown, key: string, row: (x: unknown) => T): Records<T> {
  const r = obj(v);
  if (r.evicted === true) return { kind: "tombstone", run: id(r.run), tombstone: tombstoneOf(r.tombstone) };
  if (!Array.isArray(r[key])) throw bad();
  return { kind: "page", page: { rows: (r[key] as unknown[]).map(row), total: count(r.total), after: count(r.after), limit: count(r.limit) } };
}

export const partOf = (v: unknown): Part => { const p = obj(v); return { part: id(p.part), amount: str(p.amount), currency: str(p.currency), kind: str(p.kind), source: str(p.source) }; };

export function lineOf(v: unknown): Line {
  const x = obj(v);
  const c = maybe(x.check_as_recorded);
  return {
    line: id(x.line), category: str(x.category), amount: str(x.amount), currency: str(x.currency), itemType: str(x.item_type), item: str(x.item), evidence: str(x.evidence),
    check: c && { item: str(c.item), amount: str(c.amount), currency: str(c.currency), digest: str(c.digest), artifact: str(c.artifact), extracted: flag(c.extracted), at: str(c.at) },
  };
}

export const closeOf = (v: unknown): Close => { const c = obj(v); return { at: str(c.at), verdict: str(c.verdict_as_recorded), lines: count(c.lines), explained: str(c.explained), residual: str(c.residual) }; };

function profileVersionOf(v: unknown): ProfileVersion | null {
  const p = maybe(v);
  if (!p) return null;
  return {
    version: count(p.version), name: str(p.name), scopeRule: str(p.scope_rule), bases: strs(p.bases), splitDocuments: flag(p.split_documents), priceEvidence: str(p.price_evidence),
    provisional: flag(p.provisional), state: str(p.state), proposer: str(p.proposer), approver: str(p.approver), proposed: str(p.proposed), decided: str(p.decided),
  };
}

export function profileOf(v: unknown): Profile {
  const r = obj(v);
  return { active: profileVersionOf(r.active), pending: profileVersionOf(r.pending), serverRevision: str(r.server_revision) };
}

function correctionOf(v: unknown): CorrectionRecord {
  const c = obj(v);
  return {
    from: count(c.from), to: count(c.to), state: str(c.state), proposer: str(c.proposer), approver: str(c.approver), closer: str(c.closer), closing: str(c.closing),
    voided: strs(c.voided), proposed: str(c.proposed), decided: str(c.decided),
  };
}

export function documentOf(v: unknown): DocumentRevisions {
  const r = obj(v);
  const superseded = obj(r.superseded), blockers = obj(r.correction_blockers), pending = maybe(r.pending_correction);
  if (!Array.isArray(r.current_runs) || !Array.isArray(r.corrections) || !Array.isArray(blockers.runs)) throw bad();
  return {
    issuer: id(r.issuer), account: id(r.account), document: id(r.document), currentRevision: count(r.current_revision),
    currentRuns: r.current_runs.map((x) => { const c = obj(x); return { run: id(c.run), currency: str(c.currency), state: str(c.state), verdict: str(c.verdict_as_recorded) }; }),
    superseded: { total: count(superseded.total), runs: strs(superseded.runs) }, pending: pending && correctionOf(pending), corrections: r.corrections.map(correctionOf),
    blockers: { total: count(blockers.total), runs: blockers.runs.map((x) => { const b = obj(x); return { run: id(b.run), revision: count(b.revision), evicted: flag(b.evicted), reasons: strs(b.reasons) }; }) },
    serverRevision: str(r.server_revision),
  };
}

const enc = (v: string) => encodeURIComponent(v);
export const pageSize = 25;

export function reconcileReads(api: Pick<AdminClient, "read">) {
  const get = async <T>(path: string, parse: (b: Raw) => T): Promise<T> => {
    const body = await api.read("/reconciliation/" + path);
    try {
      return parse(body);
    } catch (e) {
      throw e instanceof AdminError ? e : bad();
    }
  };
  return {
    runs: (after: number, limit = pageSize) => get(`runs?after=${after}&limit=${limit}`, runListOf),
    run: (run: string) => get("runs/" + enc(run), runDetailOf),
    parts: (run: string, after: number) => get(`runs/${enc(run)}/parts?after=${after}&limit=${pageSize}`, (b) => recordsOf(b, "parts", partOf)),
    lines: (run: string, after: number) => get(`runs/${enc(run)}/lines?after=${after}&limit=${pageSize}`, (b) => recordsOf(b, "lines", lineOf)),
    closes: (run: string) => get(`runs/${enc(run)}/closes`, (b) => recordsOf(b, "closes", closeOf)),
    profile: () => get("profile", profileOf),
    document: (k: DocumentKey) => get(`documents?issuer=${enc(k.issuer)}&account=${enc(k.account)}&document=${enc(k.document)}`, documentOf),
  };
}

export type ReconcileReads = ReturnType<typeof reconcileReads>;
