import type { AdminClient } from "../../../../service/admin";
import { AdminError } from "../../../../service/admin";

export type Rights = { approve: boolean; record: boolean };
export type SourceRow = {
  name: string; sequence: number; assets: number; spans: number; placements: number; counters: number; pending: number; records: number; statements: number; synthetic: boolean;
};
export type Sources = { sources: SourceRow[]; billingZone: string; billingZoneNext: { zone: string; from: string } | null; rights: Rights; serverRevision: string };

export type Window = { stream: string; from: string; to: string; collection: string; expired: boolean; rebased: boolean };
export type StreamState = { stream: string; expired: number; expiredLatest: Window[]; checkpoint: Window | null; atRisk: { windows: number; from: string; until: string } | null };
export type Checkpoints = { source: string; streams: StreamState[]; retentionSeconds: number; windowLagSeconds: number; serverTime: string };

export type Asset = { id: string; kind: string; created: string; deleted: string; revision: number; instanceUuid: string; origins: number };
export type AssetPage = { assets: Asset[]; more: boolean; limit: number };
export type Size = { value: string; unit: string };
export type Span = { id: string; from: string; to: string; cpus: string; memory: Size; disk: Size; organization: string; basis: string };
export type Placement = { id: string; vm: string; host: string; from: string; to: string; basis: string };
export type Counter = { id: string; unit: string; quantity: string; kind: string; role: string; interval: number; meter: string };
export type Paged<T> = { items: T[]; more: boolean };
export type AssetDetail = { asset: Asset; limit: number; spans: Paged<Span>; placements: Paged<Placement>; counters: Paged<Counter> };

export type Dimension = { integral: string; notStated: number };
export type Entry = { organization: string; seconds: number; cpu: Dimension; memory: Dimension; disk: Dimension };
export type Outcome = { result: string; reasons: string[]; covered: number; uncovered: number };
export type CounterEnergy = { counter: string; joules: string; seconds: number; role: string };
export type Usage = {
  from: string; to: string;
  configuration: Outcome & { entries: Entry[]; none: Entry | null };
  energy: Outcome & { joules: string; settled: number; counters: CounterEnergy[] };
  used: (Outcome & { quantity: string; unit: string; total: string })[];
};
export type Waiting = { source: string; standing: string; record: string; use: string };
export type EnergyUse = { id: string; source: string; host: string; from: string; to: string; microjoules: string; record: string; state: string; actor: string; taken: string; released: string };
export type Uses = { unreconciled: Waiting[]; total: number; uses: EnergyUse[]; usesTotal: number; after: number; serverRevision: string };

export type Share = { organization: string; microjoules: string };
export type HeldRecord = {
  id: string; state: string; standing: string; actor: string; recorded: string; digest: string; revision: number; zone: string; energy: string; idle: string; unattributed: string;
  shares: Share[]; useExpected: boolean;
};
export type AttributionDay = { day: string; zone: string; record: HeldRecord | null; frozen: HeldRecord | null; standing: string; blockers: string[] };
export type Attribution = { days: AttributionDay[]; serverRevision: string };

export type Line = { id: string; sku: string; quantity: string; unit: string; remainder: string };
export type Cited = { subject: string; key: string; day: string; from: string; to: string; record: string; revision: number; amounts: string[] };
export type Excluded = { subject: string; key: string; day: string; from: string; to: string; reasons: string[] };
export type Drafted = {
  kind: "energy" | "quantity"; organization: string; from: string; to: string; totals: string[]; citations: Cited[]; excluded: Excluded[]; lines: Line[]; digest: string; serverRevision: string;
};
export type Sealed = Drafted & { id: string; actor: string; sealed: string; withheld: number; superseded: number };
export type SealedPage = { statements: Sealed[]; total: number; after: number };

export type Results = { configuration: string; energy: string };
export type Pending = { proposal: string; proposer: string; proposed: string; digest: string; asset: string; day: string; results: Results; revision: number };
export type Proposals = { proposals: Pending[]; total: number; after: number; serverRevision: string };
export type DayRecord = { id: string; day: string; zone: string; revision: number; state: string; standing: string; results: Results; approver: string; approved: string };
export type Records = { records: DayRecord[]; total: number; after: number };

export type Label = { asset: string; name: string; quantity: string; kind: string; unit: string; sourceUnit: string; role: string; interval: number; collected: boolean };
export type Settings = {
  name: string; labels: Label[]; streams: string[]; retention: { interval: number; seconds: number }[]; boundaryRule: string; bases: string[]; stillSeconds: number; toleranceBP: number;
  energyCharge: string; cpuBasis: string; memoryBasis: string; granule: number; capacityUnit: string; quantum: string; rounding: string; sealAfterHours: number; provisional: boolean;
};
export type ProfileVersion = { version: number; settings: Settings; state: string; installed: boolean; proposer: string; approver: string; proposed: string; decided: string };
export type ZoneRow = { number: number; zone: string; from: string; state: string; proposer: string; approver: string; proposed: string; decided: string };
export type Profile = { active: ProfileVersion; pending: ProfileVersion | null; zones: ZoneRow[]; serverRevision: string };
export type JournalShare = { percent: number; boundBytes: number; shareBytes: number; yearNeedBytes: number };
export type Capacity = {
  journalBoundBytes: number; workspaceBudgetBytes: number; workspaceCap: number; workspaces: number; journalBytes: number; journalMeasured: boolean; heldReadings: number; heldReadingBytes: number;
  heldProposals: number; sourceYearJournalBytes: number; statementBytes: number; claimMemoryBytes: number; quantityVMDays: number; energyHostDays: number; exhaustionDays: number;
  intake: JournalShare; connector: JournalShare;
  energyUse: { journalBoundBytes: number; journalBytes: number; journalMeasured: boolean; usesPerWorkspace: number; activeUses: number; releasedUses: number; sourceYearJournalBytes: number };
  alert: string; serverRevision: string;
};

type Raw = Record<string, unknown>;
const bad = () => new AdminError("invalid");
const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : (() => { throw bad(); })());
const maybe = (v: unknown): Raw | null => (v === null || v === undefined || (typeof v === "object" && v && Object.keys(v).length === 0) ? null : obj(v));
const str = (v: unknown): string => (typeof v === "string" ? v : v === undefined || v === null ? "" : (() => { throw bad(); })());
const num = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? v : v === undefined || v === null ? 0 : (() => { throw bad(); })());
const flag = (v: unknown): boolean => (typeof v === "boolean" ? v : v === undefined || v === null ? false : (() => { throw bad(); })());
const list = <T>(v: unknown, each: (x: unknown) => T): T[] => (Array.isArray(v) ? v.map(each) : v === undefined || v === null ? [] : (() => { throw bad(); })());
const id = (v: unknown): string => { const s = str(v); if (!s) throw bad(); return s; };
const right = (v: unknown): boolean => { if (typeof v !== "boolean") throw bad(); return v; };

export function sourcesOf(b: Raw): Sources {
  const rights = obj(b.rights);
  const next = maybe(b.billing_zone_next);
  return {
    sources: list(b.sources, (v) => {
      const r = obj(v);
      return { name: id(r.name), sequence: num(r.sequence), assets: num(r.assets), spans: num(r.spans), placements: num(r.placements), counters: num(r.counters), pending: num(r.pending),
        records: num(r.records), statements: num(r.statements), synthetic: flag(r.synthetic) };
    }),
    billingZone: id(b.billing_zone),
    billingZoneNext: next ? { zone: id(next.zone), from: id(next.from) } : null,
    rights: { approve: right(rights.approve_vm_history_changes), record: right(rights.record_vm_billing) },
    serverRevision: str(b.server_revision),
  };
}

const windowOf = (v: unknown): Window => {
  const r = obj(v);
  return { stream: str(r.stream), from: str(r.from), to: str(r.to), collection: str(r.collection), expired: flag(r.expired), rebased: flag(r.rebased) };
};

export function checkpointsOf(b: Raw): Checkpoints {
  return {
    source: str(b.source),
    streams: list(b.streams, (v) => {
      const r = obj(v);
      const risk = maybe(r.at_risk), held = maybe(r.checkpoint);
      return { stream: id(r.stream), expired: num(r.expired), expiredLatest: list(r.expired_latest, windowOf), checkpoint: held ? windowOf(held) : null,
        atRisk: risk ? { windows: num(risk.windows), from: str(risk.from), until: str(risk.until) } : null };
    }),
    retentionSeconds: num(b.retention_seconds), windowLagSeconds: num(b.window_lag_seconds), serverTime: str(b.server_time),
  };
}

const assetOf = (v: unknown): Asset => {
  const r = obj(v);
  return { id: id(r.id), kind: str(r.kind), created: str(r.created), deleted: str(r.deleted), revision: num(r.revision), instanceUuid: str(r.instance_uuid), origins: list(r.origins, obj).length };
};
const sizeOf = (v: unknown): Size => { const r = maybe(v) ?? {}; return { value: str(r.value), unit: str(r.unit) }; };
const paged = <T>(v: unknown, each: (x: unknown) => T): Paged<T> => { const r = maybe(v) ?? {}; return { items: list(r.items, each), more: flag(r.more) }; };

export const assetPageOf = (b: Raw): AssetPage => ({ assets: list(b.assets, assetOf), more: flag(b.more), limit: num(b.limit) });

export function assetDetailOf(b: Raw): AssetDetail {
  return {
    asset: assetOf(b.asset), limit: num(b.limit),
    spans: paged(b.spans, (v) => { const r = obj(v); return { id: id(r.id), from: str(r.from), to: str(r.to), cpus: str(r.cpus), memory: sizeOf(r.memory), disk: sizeOf(r.disk), organization: str(r.organization), basis: str(r.basis) }; }),
    placements: paged(b.placements, (v) => { const r = obj(v); return { id: id(r.id), vm: str(r.vm), host: str(r.host), from: str(r.from), to: str(r.to), basis: str(r.basis) }; }),
    counters: paged(b.counters, (v) => { const row = obj(v); const r = maybe(row.counter) ?? row; return { id: id(r.id), unit: str(r.unit), quantity: str(r.quantity), kind: str(r.kind), role: str(r.role), interval: num(r.interval), meter: str(r.meter) }; }),
  };
}

const outcomeOf = (r: Raw): Outcome => ({ result: id(r.result), reasons: list(r.reasons, str), covered: num(r.covered), uncovered: num(r.uncovered) });
const dimensionOf = (v: unknown): Dimension => { const r = maybe(v) ?? {}; return { integral: str(r.integral), notStated: num(r.not_stated_seconds) }; };
const entryOf = (v: unknown): Entry => { const r = obj(v); return { organization: str(r.organization), seconds: num(r.seconds), cpu: dimensionOf(r.cpu), memory: dimensionOf(r.memory), disk: dimensionOf(r.disk) }; };

export function usageOf(b: Raw): Usage {
  const r = obj(b.result), c = obj(r.configuration), e = obj(r.energy), none = maybe(c.none);
  return {
    from: str(r.window_start), to: str(r.window_end),
    configuration: { ...outcomeOf(c), entries: list(c.entries, entryOf), none: none ? entryOf(none) : null },
    energy: { ...outcomeOf(e), joules: str(e.joules), settled: num(e.settled),
      counters: list(e.counters, (v) => { const x = obj(v); return { counter: id(x.counter), joules: str(x.joules), seconds: num(x.seconds), role: str(x.role) }; }) },
    used: list(r.used, (v) => { const x = obj(v); return { ...outcomeOf(x), quantity: str(x.quantity), unit: str(x.unit), total: str(x.total) }; }),
  };
}

const at = (v: unknown): string => { const s = str(v); return s.startsWith("0001-") ? "" : s; };

export const usesOf = (b: Raw): Uses => ({
  unreconciled: list(b.unreconciled, (v) => { const r = obj(v); return { source: str(r.source), standing: id(r.standing), record: str(r.record), use: str(r.use) }; }),
  total: num(b.unreconciled_total),
  uses: list(b.uses, (v) => {
    const r = obj(v), u = maybe(r.use) ?? {}, c = maybe(u.consumer) ?? {};
    return { id: id(r.id), source: str(u.source), host: str(u.host), from: at(u.from), to: at(u.to), microjoules: str(u.microjoules), record: str(c.id), state: id(r.state), actor: str(r.actor),
      taken: at(r.taken), released: at(r.released) };
  }),
  usesTotal: num(b.total), after: num(b.after), serverRevision: str(b.server_revision),
});

const heldOf = (v: unknown): HeldRecord | null => {
  const r = maybe(v);
  if (!r) return null;
  const a = maybe(r.attribution) ?? {};
  return { id: id(r.id), state: id(r.state), standing: str(r.standing), actor: str(r.actor), recorded: at(r.recorded), digest: id(r.digest), revision: num(a.revision), zone: str(a.zone),
    energy: str(a.energy), idle: str(a.idle), unattributed: str(a.unattributed), useExpected: flag(a.use_expected),
    shares: list(a.shares, (x) => { const s = obj(x); return { organization: str(s.organization), microjoules: str(s.microjoules) }; }) };
};

export const attributionOf = (b: Raw): Attribution => ({
  days: list(b.days, (v) => {
    const r = obj(v);
    return { day: id(r.day), zone: str(r.zone), record: heldOf(r.record), frozen: heldOf(r.frozen), standing: str(r.standing), blockers: list(r.blockers, str) };
  }),
  serverRevision: str(b.server_revision),
});

const quantityAmounts = (r: Raw) => [str(r.cpu_seconds), str(r.memory_byte_seconds), str(r.disk_byte_seconds)];

function draftedOf(kind: Drafted["kind"], b: Raw, body: Raw): Drafted {
  const energy = kind === "energy";
  const line = maybe(b.line);
  return {
    kind, organization: str(body.organization), from: at(body.from), to: at(body.to), totals: energy ? [str(body.microjoules)] : quantityAmounts(body),
    citations: list(body.citations, (v) => {
      const r = obj(v);
      return { subject: str(energy ? r.host : r.vm), key: str(r.key), day: str(r.day), from: at(r.from), to: at(r.to), record: str(r.record), revision: num(r.revision),
        amounts: energy ? [str(r.microjoules)] : quantityAmounts(r) };
    }),
    excluded: list(body.excluded, (v) => { const r = obj(v); return { subject: str(energy ? r.host : r.vm), key: str(r.key), day: str(r.day), from: at(r.from), to: at(r.to), reasons: list(r.reasons, str) }; }),
    lines: energy ? (line ? [{ id: "", sku: str(line.sku), quantity: str(line.quantity), unit: str(line.unit), remainder: str(line.remainder_microjoules) }] : [])
      : list(b.lines, (v) => { const r = obj(v); return { id: str(r.id), sku: id(r.sku), quantity: str(r.quantity), unit: str(r.unit), remainder: str(r.remainder) }; }),
    digest: str(b.digest), serverRevision: str(b.server_revision),
  };
}

export const draftOf = (kind: Drafted["kind"]) => (b: Raw): Drafted => {
  const d = draftedOf(kind, b, obj(b.draft));
  if (!d.digest) throw bad();
  return d;
};

export const sealedPageOf = (kind: Drafted["kind"]) => (b: Raw): SealedPage => ({
  statements: list(b.statements, (v) => {
    const r = obj(v), body = obj(r.statement);
    const cited = list(body.citations, (c) => obj(c));
    return { ...draftedOf(kind, r, body), id: id(r.id), actor: str(r.actor), sealed: at(r.sealed), withheld: num(r.exclusions_withheld), superseded: cited.filter((c) => c.superseded === true).length };
  }),
  total: num(b.total), after: num(b.after),
});

const settingsOf = (v: unknown): Settings => {
  const r = obj(v);
  return {
    name: str(r.name), streams: list(r.streams, str), bases: list(r.bases, str), boundaryRule: str(r.boundary_rule), stillSeconds: num(r.still_seconds), toleranceBP: num(r.redundant_tolerance_bp),
    energyCharge: str(r.energy_charge), cpuBasis: str(r.cpu_basis), memoryBasis: str(r.memory_basis), granule: num(r.granule), capacityUnit: str(r.capacity_unit), quantum: str(r.quantum),
    rounding: str(r.rounding), sealAfterHours: num(r.seal_after_hours), provisional: flag(r.provisional),
    retention: list(r.retention, (x) => { const t = obj(x); return { interval: num(t.interval), seconds: num(t.seconds) }; }),
    labels: list(r.labels, (x) => {
      const t = obj(x);
      return { asset: str(t.asset), name: id(t.name), quantity: str(t.quantity), kind: str(t.kind), unit: str(t.unit), sourceUnit: str(t.source_unit), role: str(t.role), interval: num(t.interval),
        collected: flag(t.collected) };
    }),
  };
};

const versionOf = (v: unknown): ProfileVersion => {
  const r = obj(v);
  return { version: num(r.version), settings: settingsOf(r.profile), state: id(r.state), installed: flag(r.installed), proposer: str(r.proposer), approver: str(r.approver), proposed: at(r.proposed),
    decided: at(r.decided) };
};

export const profileOf = (b: Raw): Profile => {
  const pending = maybe(b.pending);
  return {
    active: versionOf(b.active), pending: pending ? versionOf(pending) : null, serverRevision: str(b.server_revision),
    zones: list(b.zones, (v) => {
      const r = obj(v), c = maybe(r.change) ?? {};
      return { number: num(r.number), zone: id(c.zone), from: at(c.from), state: id(r.state), proposer: str(r.proposer), approver: str(r.approver), proposed: at(r.proposed), decided: at(r.decided) };
    }),
  };
};

const shareOf = (v: unknown): JournalShare => { const r = maybe(v) ?? {}; return { percent: num(r.percent), boundBytes: num(r.bound_bytes), shareBytes: num(r.share_bytes), yearNeedBytes: num(r.year_need_bytes) }; };

export const capacityOf = (b: Raw): Capacity => {
  const r = obj(b.capacity), e = maybe(r.energy_use) ?? {};
  return {
    journalBoundBytes: num(r.journal_bound_bytes), workspaceBudgetBytes: num(r.workspace_budget_bytes), workspaceCap: num(r.workspace_cap), workspaces: num(r.workspaces),
    journalBytes: num(r.journal_bytes), journalMeasured: flag(r.journal_measured), heldReadings: num(r.held_readings), heldReadingBytes: num(r.held_reading_bytes), heldProposals: num(r.held_proposals),
    sourceYearJournalBytes: num(r.source_year_journal_bytes), statementBytes: num(r.statement_source_year_bytes), claimMemoryBytes: num(r.claim_memory_source_year_bytes),
    quantityVMDays: num(r.quantity_statement_vm_days), energyHostDays: num(r.energy_statement_host_days), exhaustionDays: num(r.exhaustion_days),
    intake: shareOf(r.intake_share), connector: shareOf(r.connector_share),
    energyUse: { journalBoundBytes: num(e.journal_bound_bytes), journalBytes: num(e.journal_bytes), journalMeasured: flag(e.journal_measured), usesPerWorkspace: num(e.uses_per_workspace),
      activeUses: num(e.active_uses), releasedUses: num(e.released_uses), sourceYearJournalBytes: num(e.source_year_journal_bytes) },
    alert: str(r.alert), serverRevision: str(b.server_revision),
  };
};

const resultOf = (v: unknown): string => str((maybe(v) ?? {}).result);

export const proposalsOf = (b: Raw): Proposals => ({
  proposals: list(b.proposals, (v) => {
    const r = obj(v), s = maybe(r.summary) ?? {};
    return { proposal: id(r.proposal), proposer: str(r.proposer), proposed: at(r.proposed), digest: id(r.digest), asset: str(r.asset), day: str(r.day),
      results: { configuration: str(s.configuration_result), energy: str(s.energy_result) }, revision: num(s.revision) };
  }),
  total: num(b.total), after: num(b.after), serverRevision: str(b.server_revision),
});

export const recordsOf = (b: Raw): Records => ({
  records: list(b.aggregates, (v) => {
    const r = obj(v), a = maybe(r.aggregate) ?? {}, result = maybe(a.result) ?? {};
    return { id: id(r.id), day: str(a.day), zone: str(a.zone), revision: num(a.revision), state: id(r.state), standing: str(r.standing),
      results: { configuration: resultOf(result.configuration), energy: resultOf(result.energy) }, approver: str(r.approver), approved: at(r.approved) };
  }),
  total: num(b.total), after: num(b.after),
});

export const pageSize = 25;
const enc = encodeURIComponent;

export function vmReads(api: Pick<AdminClient, "read">) {
  const get = async <T>(path: string, parse: (b: Raw) => T): Promise<T> => {
    const body = await api.read("/vmhistory/" + path);
    try {
      return parse(body);
    } catch (e) {
      throw e instanceof AdminError ? e : bad();
    }
  };
  const src = (source: string) => "sources/" + enc(source);
  return {
    sources: () => get("sources", sourcesOf),
    profile: () => get("profile", profileOf),
    capacity: () => get("capacity", capacityOf),
    checkpoints: (source: string) => get(src(source) + "/checkpoints", checkpointsOf),
    assets: (source: string, after: string) => get(`${src(source)}/assets?limit=${pageSize}` + (after ? "&after=" + enc(after) : ""), assetPageOf),
    asset: (source: string, asset: string, cursors: Record<string, string>) =>
      get(`${src(source)}/assets/${enc(asset)}?limit=${pageSize}` + Object.entries(cursors).filter(([, v]) => v).map(([k, v]) => `&${k}=${enc(v)}`).join(""), assetDetailOf),
    usage: (source: string, asset: string, from: string, to: string) => get(`${src(source)}/assets/${enc(asset)}/usage?from=${enc(from)}&to=${enc(to)}`, usageOf),
    uses: () => get("uses?limit=1", usesOf),
    usesPage: (after: number, limit = pageSize) => get(`uses?limit=${limit}` + (after ? "&after=" + after : ""), usesOf),
    draft: (source: string, kind: Drafted["kind"], organization: string, from: string, to: string) =>
      get(`${src(source)}/${kind === "energy" ? "statements" : "quantity-statements"}/draft?organization=${enc(organization)}&from=${enc(from)}&to=${enc(to)}`, draftOf(kind)),
    sealed: (source: string, kind: Drafted["kind"], organization: string, after: number) =>
      get(`${src(source)}/${kind === "energy" ? "statements" : "quantity-statements"}?limit=${pageSize}` + (organization ? "&organization=" + enc(organization) : "") + (after ? "&after=" + after : ""), sealedPageOf(kind)),
    attribution: (source: string, host: string, from: string, to: string) => get(`${src(source)}/hosts/${enc(host)}/attribution?from=${from}&to=${to}`, attributionOf),
    proposals: (source: string, after: number) => get(`${src(source)}/proposals?family=aggregate&limit=${pageSize}` + (after ? "&after=" + after : ""), proposalsOf),
    records: (source: string, asset: string, after: number) => get(`${src(source)}/assets/${enc(asset)}/aggregates?limit=${pageSize}` + (after ? "&after=" + after : ""), recordsOf),
  };
}

export type VMReads = ReturnType<typeof vmReads>;
