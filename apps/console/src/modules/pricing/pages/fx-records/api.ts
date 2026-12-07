import type { Fetched } from "../../../organizations/pages/organizations/use-pages";

export type Reader = { read(path: string): Promise<Record<string, unknown>> };
type Raw = Record<string, unknown>;

const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : "");
const num = (v: unknown): number => (typeof v === "number" && Number.isFinite(v) ? v : 0);
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const strings = (v: unknown): string[] => list(v).filter((x): x is string => typeof x === "string");

export type Key = { source: string; series: string; base: string; quote: string; date: string };
export type Approval = { approvers: string[]; reference: string; at: string };
export type Compared = { source: string; key: Key | null; revision: number; unit: number; value: string; bps: number; lookback: number };
export type Revision = {
  revision: number; state: string; unit: number; value: string; origin: string; evidence: string; recorder: string; recordedAt: string;
  approval: Approval | null; voided: { voider: string; reason: string; at: string } | null; recordedAgainst: Compared | null; approvedAgainst: Compared | null;
};
export type Attempt = { attempt: number; outcome: string; failure: string; unit: number; value: string; provider: string; revision: number; recordedAt: string };
export type ObservationRow = { key: Key; cursor: string; revisions: number; latest: Revision };
export type FetchRow = { key: Key; cursor: string; attempts: number; latest: Attempt };
export type Decision = { actor: string; verdict: string; reason: string; at: string };
export type ApprovalRequest = { request: string; state: string; current: boolean; requester: string; requestedAt: string; decisions: Decision[] };
export type Feed = { source: string; series: string; calendar: string; pairs: string[] };
export type Version = {
  version: number; effective: string; method: string; unit: number; value: string; rateSource: string; series: string; construction: string; pivot: string;
  rule: string; maxDays: number; month: string; averaging: string; leastDays: number; spread: string; fee: string; quoteScale: number; quoteMode: string;
  tolerance: string; quantum: string; amountMode: string; order: string; calendar: string; digest: string; state: string;
  approval: Approval | null; withdrawal: { withdrawer: string; reason: string; at: string } | null; requested: boolean; author: string; requester: string; evidence: string; approvalRequest: ApprovalRequest | null;
};
export type Attributes = { level: string; key: string; purpose: string; source: string; target: string };
export type PolicyRow = { id: string; attributes: Attributes; versions: number; latest: Version };
export type Policy = { id: string; attributes: Attributes; versions: Version[] };
export type Need = { id: string; purpose: string; source: string; target: string; customer: string; contract: string; date: string };
export type Entry = {
  need: Need; kind: string; reason: string; level: string; policy: string; version: number; method: string; construction: string; dateUsed: string;
  quotedRate: string; unit: number; spread: string; salesRate: string; fee: string; quantum: string; amountMode: string; quoteMode: string;
};
export type SnapshotRow = { id: string; state: string; digest: string };
export type Snapshot = {
  id: string; state: string; preparer: string; preparedAt: string; held: number; digest: string; contentDigest: string; mark: number; changed: string[];
  release: { releaser: string; at: string } | null; withdrawal: { withdrawer: string; reason: string; at: string } | null;
  entries: Entry[]; candidates: { id: string; state: string }[]; recheck: { job: string; task: string; hold: string } | null; requester: string; approvalRequest: ApprovalRequest | null;
};
export type CalendarRevision = { revision: number; from: string; to: string; weekend: number[]; holidays: string[]; evidence: string; author: string; state: string; recordedAt: string; approval: Approval | null };
export type Calendar = { id: string; revisions: CalendarRevision[] };
export type PostingLine = { line: string; source: string; billing: string; accounting: string };
export type Posting = {
  document: string; candidate: string; snapshot: string; need: string; sourceCurrency: string; billingCurrency: string; booksCurrency: string; scale: number;
  billingTotal: string; accountingTotal: string; accountingOnce: string; accountingDifference: string; state: string; lines: PostingLine[];
};
export type Status = {
  state: string; provider: string; decisions: string; quanta: string[]; offset: number; bytes: number; journalMiB: number; reserveMiB: number;
  counts: { keys: number; policies: number; calendars: number; snapshots: number; released: number; pending: number }; feed: Feed | null;
};

const keyOf = (v: unknown): Key => { const k = obj(v); return { source: str(k.source), series: str(k.series), base: str(k.base), quote: str(k.quote), date: str(k.date) }; };
const approvalOf = (v: unknown): Approval | null => {
  if (!v || typeof v !== "object") return null;
  const a = obj(v);
  return { approvers: a.approvers !== undefined ? strings(a.approvers) : [str(a.approver)].filter(Boolean), reference: str(a.reference), at: str(a.at) };
};
const comparedOf = (v: unknown): Compared | null => {
  if (!v || typeof v !== "object") return null;
  const c = obj(v);
  return { source: str(c.source), key: c.key ? keyOf(c.key) : null, revision: num(c.revision), unit: num(c.unit), value: str(c.value), bps: num(c.bps), lookback: num(c.lookback_days) };
};
export function revisionOf(v: unknown): Revision {
  const r = obj(v), d = r.void ? obj(r.void) : null;
  return {
    revision: num(r.revision), state: str(r.state), unit: num(r.unit), value: str(r.value), origin: str(r.origin), evidence: str(r.evidence), recorder: str(r.recorder),
    recordedAt: str(r.recorded_at), approval: approvalOf(r.approval), voided: d ? { voider: str(d.voider), reason: str(d.reason), at: str(d.at) } : null,
    recordedAgainst: comparedOf(r.recorded_against), approvedAgainst: comparedOf(r.approved_against),
  };
}
export function attemptOf(v: unknown): Attempt {
  const a = obj(v);
  return { attempt: num(a.attempt), outcome: str(a.outcome), failure: str(a.failure), unit: num(a.unit), value: str(a.value), provider: str(a.provider), revision: num(a.revision), recordedAt: str(a.recorded_at) };
}
const attributesOf = (v: unknown): Attributes => { const a = obj(v); return { level: str(a.level), key: str(a.key), purpose: str(a.purpose), source: str(a.source), target: str(a.target) }; };
export function approvalRequestOf(v: unknown): ApprovalRequest | null {
  if (!v || typeof v !== "object") return null;
  const a = obj(v);
  return {
    request: str(a.request), state: str(a.state), current: a.current === true, requester: str(a.requester), requestedAt: str(a.requested_at),
    decisions: list(a.decisions).map((d) => { const x = obj(d); return { actor: str(x.actor), verdict: str(x.verdict), reason: str(x.reason), at: str(x.at) }; }),
  };
}
const feedOf = (v: unknown): Feed | null => (v && typeof v === "object" ? { source: str(obj(v).source), series: str(obj(v).series), calendar: str(obj(v).calendar), pairs: strings(obj(v).pairs) } : null);
export function versionOf(v: unknown): Version {
  const x = obj(v), w = x.withdrawal ? obj(x.withdrawal) : null;
  return {
    version: num(x.version), effective: str(x.effective), method: str(x.method), unit: num(x.unit), value: str(x.value), rateSource: str(x.rate_source), series: str(x.series),
    construction: str(x.construction), pivot: str(x.pivot), rule: str(x.rule), maxDays: num(x.max_days), month: str(x.month), averaging: str(x.averaging), leastDays: num(x.least_days),
    spread: str(x.spread), fee: str(x.fee), quoteScale: num(x.quote_scale), quoteMode: str(x.quote_mode), tolerance: str(x.tolerance), quantum: str(x.quantum),
    amountMode: str(x.amount_mode), order: str(x.order), calendar: str(x.calendar), digest: str(x.digest), state: str(x.state), approval: approvalOf(x.approval),
    withdrawal: w ? { withdrawer: str(w.withdrawer), reason: str(w.reason), at: str(w.at) } : null, requested: !!x.request, author: str(x.author), evidence: str(x.evidence), requester: str(obj(x.request).requester), approvalRequest: approvalRequestOf(x.approval_request),
  };
}
const needOf = (v: unknown): Need => { const n = obj(v); return { id: str(n.id), purpose: str(n.purpose), source: str(n.source), target: str(n.target), customer: str(n.customer), contract: str(n.contract), date: str(n.date) }; };
export function entryOf(v: unknown): Entry {
  const e = obj(v);
  return {
    need: needOf(e.need), kind: str(e.kind), reason: str(e.reason), level: str(e.level), policy: str(e.policy), version: num(e.version), method: str(e.method),
    construction: str(e.construction), dateUsed: str(e.date_used), quotedRate: str(e.quoted_rate), unit: num(e.unit), spread: str(e.spread), salesRate: str(e.sales_rate),
    fee: str(e.fee), quantum: str(e.quantum), amountMode: str(e.amount_mode), quoteMode: str(e.quote_mode),
  };
}
export function snapshotOf(v: unknown): Snapshot {
  const s = obj(v), rel = s.release ? obj(s.release) : null, w = s.withdrawal ? obj(s.withdrawal) : null, rc = s.recheck ? obj(s.recheck) : null;
  return {
    id: str(s.id), state: str(s.state), preparer: str(s.preparer), preparedAt: str(s.prepared_at), held: num(s.held), digest: str(s.digest), contentDigest: str(s.content_digest),
    mark: num(s.mark), changed: strings(s.changed), release: rel ? { releaser: str(rel.releaser), at: str(rel.at) } : null,
    withdrawal: w ? { withdrawer: str(w.withdrawer), reason: str(w.reason), at: str(w.at) } : null, entries: list(s.entries).map(entryOf),
    candidates: list(s.bound_candidates).map((c) => ({ id: str(obj(c).id), state: str(obj(c).state) })), recheck: rc ? { job: str(rc.job), task: str(rc.task_state), hold: str(rc.hold) } : null, requester: str(obj(s.request).requester), approvalRequest: approvalRequestOf(s.approval_request),
  };
}
export function calendarOf(v: unknown): Calendar {
  const c = obj(v);
  return {
    id: str(c.id), revisions: list(c.revisions).map((x) => {
      const r = obj(x);
      return { revision: num(r.revision), from: str(r.from), to: str(r.to), weekend: list(r.weekend).map(num), holidays: strings(r.holidays), evidence: str(r.evidence), author: str(r.author),
        state: str(r.state), recordedAt: str(r.recorded_at), approval: approvalOf(r.approval) };
    }),
  };
}
export function postingOf(v: unknown): Posting {
  const p = obj(v);
  return {
    document: str(p.document), candidate: str(p.candidate), snapshot: str(p.snapshot), need: str(p.need), sourceCurrency: str(p.source_currency), billingCurrency: str(p.billing_currency),
    booksCurrency: str(p.books_currency), scale: num(p.erp_scale), billingTotal: str(p.billing_total), accountingTotal: str(p.accounting_total), accountingOnce: str(p.accounting_once),
    accountingDifference: str(p.accounting_difference), state: str(p.state),
    lines: list(p.lines).map((l) => ({ line: str(obj(l).line), source: str(obj(l).source), billing: str(obj(l).billing), accounting: str(obj(l).accounting) })),
  };
}
export function statusOf(v: unknown): Status {
  const s = obj(v), w = obj(s.workspace);
  return {
    state: str(s.state), provider: str(s.provider), decisions: str(s.owner_decisions), quanta: strings(s.currency_quanta), offset: num(s.offset_minutes), bytes: num(s.bytes),
    journalMiB: num(s.journal_mib), reserveMiB: num(s.journal_reserve_mib),
    counts: { keys: num(w.keys), policies: num(w.policies), calendars: num(w.calendars), snapshots: num(w.snapshots), released: num(w.released), pending: num(w.recheck_pending) },
    feed: feedOf(s.feed),
  };
}

const pageQuery = (after: string) => (after ? "?after=" + encodeURIComponent(after) : "");
const seg = (s: string) => encodeURIComponent(s);
const paged = <T,>(body: Raw, member: string, of: (v: unknown) => T): Fetched<T> => ({ rows: list(body[member]).map(of), next: str(body.next), stopped: false });

export function fxReads(api: Reader) {
  return {
    status: async () => statusOf(await api.read("/fx/status")),
    observations: async (after: string) => paged(await api.read("/fx/observations" + pageQuery(after)), "observations", (v): ObservationRow => {
      const o = obj(v); return { key: keyOf(o.key), cursor: str(o.cursor), revisions: num(o.revisions), latest: revisionOf(o.latest) };
    }),
    observation: async (k: Key) => {
      const body = await api.read(`/fx/observations/${seg(k.source)}/${seg(k.series)}/${seg(k.base)}/${seg(k.quote)}/${seg(k.date)}`);
      return { revisions: list(body.revisions).map(revisionOf), attempts: list(body.attempts).map(attemptOf) };
    },
    fetches: async (after: string) => paged(await api.read("/fx/fetches" + pageQuery(after)), "fetches", (v): FetchRow => {
      const o = obj(v); return { key: keyOf(o.key), cursor: str(o.cursor), attempts: num(o.attempts), latest: attemptOf(o.latest) };
    }),
    policies: async (after: string) => paged(await api.read("/fx/policies" + pageQuery(after)), "policies", (v): PolicyRow => {
      const o = obj(v); return { id: str(o.id), attributes: attributesOf(o.attributes), versions: num(o.versions), latest: versionOf(o.latest) };
    }),
    policy: async (id: string): Promise<Policy> => { const b = await api.read("/fx/policies/" + seg(id)); return { id: str(b.id), attributes: attributesOf(b.attributes), versions: list(b.versions).map(versionOf) }; },
    snapshots: async (after: string) => paged(await api.read("/fx/snapshots" + pageQuery(after)), "snapshots", (v): SnapshotRow => {
      const o = obj(v); return { id: str(o.id), state: str(o.state), digest: str(o.digest) };
    }),
    snapshot: async (id: string) => snapshotOf(await api.read("/fx/snapshots/" + seg(id))),
    calendar: async (id: string) => calendarOf(await api.read("/fx/calendars/" + seg(id))),
    postings: async (after: string) => paged(await api.read("/fx/postings" + pageQuery(after)), "postings", postingOf),
  };
}
export type FxReads = ReturnType<typeof fxReads>;
