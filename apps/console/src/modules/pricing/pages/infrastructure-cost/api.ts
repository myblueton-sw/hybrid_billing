export const versionStates = ["draft", "approval_recorded", "withdrawn"] as const;
export const calculations = ["ready", "not_ready", "withdrawn"] as const;
export type VersionState = (typeof versionStates)[number];
export type Calculation = (typeof calculations)[number];

export type Standing = { result: "current" | "not_current"; reasons: string[] };
export type VersionRow = { version: number; start: string; end: string; state: VersionState; superseded: boolean; standing: Standing; calculation: Calculation };
export type Amounts = { version: number; start: string; end: string; total: string; idle: string; unattributed: string };
export type PoolSummary = {
  id: string; versions: VersionRow[]; latest: number; currency: string; owner: string; calculation: Calculation;
  total: string | null; idle: string | null; unattributed: string | null; current: Amounts | null;
};
export type PoolPage = { pools: PoolSummary[]; next: string };

export type Approval = { approver: string; reference: string; artifact: string; digest: string; retainUntil: string; finalDays: number; attestation: string };
export type Blockers = {
  summed: number; withoutAmount: number; assetsWithoutComponent: number; basisSet: boolean; namedSuperseded: boolean; multiple: string; overlappingTotal: number;
  overlapping: number[]; powerScopeMissing: boolean; uncited: boolean;
};
export type CalculationRead = { state: Calculation; reasons: string[]; blockers: Blockers | null };
export type Cover = { kind: string; source: string; id: string; excluding: string[] };
export type Asset = { id: string; kind: string; method: string; acquisition: string };
export type Power = { grade: string; source: string; pue: string; from: string; to: string };
export type Component = { id: string; kind: string; amount: string; asset: string; evidence: string; includedIn: string; entry: string; power: Power | null; target: string };
export type Target = { id: string; bearer: string; weight: string; idle: boolean };
export type Provenance = { record: string; revision: number };
export type Basis = { id: string; measure: string; capacity: string; targets: Target[]; withoutWeight: number; held: string; provenance: Provenance[] };
export type Figures = {
  total: string; byKind: Record<string, string>; poolLevel: string | null; byGrade: Record<string, string>; byBearer: Record<string, string>; idle: string; unattributed: string;
  rounding: string; residual: string; residualTarget: string; assetSums: number; includedKnown: number; includedNotKnown: number; pricesStated: number; pricesNotStated: number;
};
export type Share = { target: string; bearer: string; weight: string; idle: boolean; amount: string; direct: string };
export type AssetSum = { asset: string; sum: string };
export type Use = { target: string; consumerKind: string; consumerId: string; sequence: number; actor: string; taken: string };
export type Version = {
  version: number; currency: string; start: string; end: string; owner: string; quantum: string; supersedes: number; covers: Cover[]; state: VersionState; standing: Standing;
  superseded: boolean; supersededBy: number; opener: string; writers: string[]; openedAt: string; changedAt: string; withdrawnBy: string; withdrawReason: string;
  approval: Approval | null; calculation: CalculationRead; assets: Asset[]; components: Component[]; basis: Basis | null; figures: Figures | null; shares: Share[];
  assetSums: AssetSum[]; uses: Use[];
};
export type Entry = { from: string; to: string; amount: string };
export type Revision = { number: number; state: "pending" | "approved"; kind: string; cap: string; evidence: string; author: string; approver: string; registeredAt: string; changedAt: string; entries: Entry[] };
export type Registered = { id: string; external: string; method: string; currency: string; revisions: number; used: number; approved: Revision | null; pending: Revision | null };
export type PoolDetail = { id: string; versions: VersionRow[]; version: Version; registered: Registered[] };
export type Reader = { read(path: string): Promise<Record<string, unknown>> };

export class Malformed extends Error {
  constructor(readonly where: string) {
    super("invalid_response:" + where);
  }
}

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);
export const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const currencyForm = /^[A-Z]{3}$/;
const decimalForm = /^-?(0|[1-9]\d*)(\.\d{1,38})?$/;
const timeForm = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;
const keyForm = /^[a-z_]{1,64}$/;

function need(ok: boolean, where: string): void {
  if (!ok) throw new Malformed(where);
}
function obj(v: unknown, where: string): Obj {
  need(isObj(v), where);
  return v as Obj;
}
function list(v: unknown, where: string): unknown[] {
  need(Array.isArray(v), where);
  return v as unknown[];
}
function text(o: Obj, k: string, where: string, optional = false): string {
  const v = o[k];
  if (v === undefined && optional) return "";
  need(typeof v === "string" && v.length <= 4096 && !/[\u0000-\u001f\u007f]/.test(v), `${where}.${k}`);
  return v as string;
}
function shaped(o: Obj, k: string, form: RegExp, where: string, optional = false): string {
  const v = text(o, k, where, optional);
  need(v === "" ? optional : form.test(v), `${where}.${k}`);
  return v;
}
function count(o: Obj, k: string, where: string, optional = false): number {
  const v = o[k];
  if (v === undefined && optional) return 0;
  need(typeof v === "number" && Number.isSafeInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}
function flag(o: Obj, k: string, where: string, optional = false): boolean {
  if (o[k] === undefined && optional) return false;
  need(typeof o[k] === "boolean", `${where}.${k}`);
  return o[k] as boolean;
}
function oneOf<T extends string>(o: Obj, k: string, values: readonly T[], where: string): T {
  const v = text(o, k, where);
  need((values as readonly string[]).includes(v), `${where}.${k}`);
  return v as T;
}
function nullableDecimal(o: Obj, k: string, where: string): string | null {
  if (o[k] === null) return null;
  return shaped(o, k, decimalForm, where);
}
function ids(v: unknown, where: string): string[] {
  return list(v, where).map((x, i) => {
    need(typeof x === "string" && idForm.test(x), `${where}[${i}]`);
    return x as string;
  });
}
function amounts(v: unknown, where: string): Record<string, string> {
  const o = obj(v, where);
  const out: Record<string, string> = {};
  for (const [k, x] of Object.entries(o)) {
    need(keyForm.test(k) && typeof x === "string" && decimalForm.test(x), `${where}.${k}`);
    out[k] = x as string;
  }
  return out;
}

function standingOf(v: unknown, where: string): Standing {
  const o = obj(v, where);
  return { result: oneOf(o, "result", ["current", "not_current"] as const, where), reasons: list(o.reasons, `${where}.reasons`).map((r, i) => { need(typeof r === "string" && keyForm.test(r), `${where}.reasons[${i}]`); return r as string; }) };
}

function rowOf(v: unknown, where: string): VersionRow {
  const o = obj(v, where);
  return {
    version: count(o, "version", where), start: shaped(o, "period_start", timeForm, where), end: shaped(o, "period_end", timeForm, where), state: oneOf(o, "state", versionStates, where),
    superseded: flag(o, "superseded", where), standing: standingOf(o.standing, `${where}.standing`), calculation: oneOf(o, "calculation", calculations, where),
  };
}

function amountsOf(v: unknown, where: string): Amounts | null {
  if (v === null) return null;
  const o = obj(v, where);
  return {
    version: count(o, "version", where), start: shaped(o, "period_start", timeForm, where), end: shaped(o, "period_end", timeForm, where), total: shaped(o, "total", decimalForm, where),
    idle: shaped(o, "idle", decimalForm, where), unattributed: shaped(o, "unattributed", decimalForm, where),
  };
}

export function summaryOf(v: unknown, where: string): PoolSummary {
  const o = obj(v, where);
  const out: PoolSummary = {
    id: shaped(o, "id", idForm, where), versions: list(o.versions, `${where}.versions`).map((r, i) => rowOf(r, `${where}.versions[${i}]`)), latest: count(o, "latest", where),
    currency: shaped(o, "currency", currencyForm, where), owner: shaped(o, "owner", idForm, where), calculation: oneOf(o, "calculation", calculations, where),
    total: nullableDecimal(o, "total", where), idle: nullableDecimal(o, "idle", where), unattributed: nullableDecimal(o, "unattributed", where), current: amountsOf(o.current_approved, `${where}.current_approved`),
  };
  const shown = out.total !== null;
  need(shown === (out.idle !== null) && shown === (out.unattributed !== null), `${where}.amounts`);
  need(!shown || out.calculation === "ready", `${where}.calculation`);
  need(out.versions.some((r) => r.version === out.latest), `${where}.latest`);
  return out;
}

export function pageOf(body: Record<string, unknown>): PoolPage {
  need(body.schema === 1, "schema");
  return { pools: list(body.pools, "pools").map((p, i) => summaryOf(p, `pools[${i}]`)), next: shaped(body, "next", idForm, "page", true) };
}

function approvalOf(v: unknown, where: string): Approval | null {
  if (v === null) return null;
  const o = obj(v, where);
  return {
    approver: shaped(o, "approver", idForm, where), reference: shaped(o, "reference", idForm, where), artifact: shaped(o, "artifact", idForm, where), digest: shaped(o, "digest", /^[a-f0-9]{8,128}$/, where),
    retainUntil: shaped(o, "retain_until", timeForm, where), finalDays: count(o, "final_days", where), attestation: text(o, "attestation", where, true),
  };
}

function blockersOf(v: unknown, where: string): Blockers | null {
  if (v === null) return null;
  const o = obj(v, where);
  return {
    summed: count(o, "summed", where), withoutAmount: count(o, "without_amount", where), assetsWithoutComponent: count(o, "assets_without_component", where), basisSet: flag(o, "basis_set", where),
    namedSuperseded: flag(o, "named_superseded", where), multiple: shaped(o, "multiple", keyForm, where), overlappingTotal: count(o, "overlapping_total", where),
    overlapping: list(o.overlapping, `${where}.overlapping`).map((n, i) => { need(typeof n === "number" && Number.isSafeInteger(n) && n > 0, `${where}.overlapping[${i}]`); return n as number; }),
    powerScopeMissing: flag(o, "power_scope_missing", where), uncited: flag(o, "asset_not_cited", where),
  };
}

function calculationOf(v: unknown, where: string): CalculationRead {
  const o = obj(v, where);
  return {
    state: oneOf(o, "state", calculations, where),
    reasons: list(o.reasons, `${where}.reasons`).map((r, i) => { need(typeof r === "string" && keyForm.test(r), `${where}.reasons[${i}]`); return r as string; }),
    blockers: blockersOf(o.blockers, `${where}.blockers`),
  };
}

function coverOf(v: unknown, where: string): Cover {
  const o = obj(v, where);
  return { kind: shaped(o, "kind", keyForm, where), source: shaped(o, "source", idForm, where), id: shaped(o, "id", idForm, where, true), excluding: o.excluding === undefined ? [] : ids(o.excluding, `${where}.excluding`) };
}

function assetOf(v: unknown, where: string): Asset {
  const o = obj(v, where);
  return { id: shaped(o, "id", idForm, where), kind: shaped(o, "kind", keyForm, where), method: shaped(o, "method", keyForm, where), acquisition: shaped(o, "acquisition", decimalForm, where, true) };
}

function powerOf(v: unknown, where: string): Power | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, where);
  return { grade: shaped(o, "grade", keyForm, where), source: shaped(o, "source", idForm, where, true), pue: shaped(o, "pue", decimalForm, where, true), from: shaped(o, "from", timeForm, where), to: shaped(o, "to", timeForm, where) };
}

function componentOf(v: unknown, where: string): Component {
  const o = obj(v, where);
  return {
    id: shaped(o, "id", idForm, where), kind: shaped(o, "kind", keyForm, where), amount: shaped(o, "amount", decimalForm, where, true), asset: shaped(o, "asset", idForm, where, true),
    evidence: shaped(o, "evidence", idForm, where), includedIn: shaped(o, "included_in", idForm, where, true), entry: shaped(o, "entry", timeForm, where, true),
    power: powerOf(o.power, `${where}.power`), target: shaped(o, "target", idForm, where, true),
  };
}

function targetOf(v: unknown, where: string): Target {
  const o = obj(v, where);
  return { id: shaped(o, "id", idForm, where), bearer: shaped(o, "bearer", keyForm, where), weight: shaped(o, "weight", decimalForm, where, true), idle: flag(o, "idle", where, true) };
}

function basisOf(v: unknown, where: string): Basis | null {
  if (v === null) return null;
  const o = obj(v, where);
  return {
    id: shaped(o, "id", idForm, where), measure: shaped(o, "measure", keyForm, where), capacity: shaped(o, "capacity", decimalForm, where, true),
    targets: list(o.targets, `${where}.targets`).map((t, i) => targetOf(t, `${where}.targets[${i}]`)), withoutWeight: count(o, "without_weight", where), held: shaped(o, "held", keyForm, where, true),
    provenance: list(o.provenance, `${where}.provenance`).map((p, i) => { const x = obj(p, `${where}.provenance[${i}]`); return { record: shaped(x, "record", idForm, where), revision: count(x, "revision", where) }; }),
  };
}

function figuresOf(v: unknown, where: string): Figures | null {
  if (v === null) return null;
  const o = obj(v, where);
  return {
    total: shaped(o, "total", decimalForm, where), byKind: amounts(o.by_kind, `${where}.by_kind`), poolLevel: o.pool_level === null || o.pool_level === undefined ? null : shaped(o, "pool_level", decimalForm, where),
    byGrade: amounts(o.by_grade, `${where}.by_grade`), byBearer: amounts(o.by_bearer, `${where}.by_bearer`), idle: shaped(o, "idle", decimalForm, where), unattributed: shaped(o, "unattributed", decimalForm, where),
    rounding: shaped(o, "rounding", decimalForm, where), residual: shaped(o, "residual", decimalForm, where), residualTarget: shaped(o, "residual_target", idForm, where, true),
    assetSums: count(o, "asset_sums", where), includedKnown: count(o, "included_known", where), includedNotKnown: count(o, "included_not_known", where), pricesStated: count(o, "prices_stated", where),
    pricesNotStated: count(o, "prices_not_stated", where),
  };
}

function shareOf(v: unknown, where: string): Share {
  const o = obj(v, where);
  return {
    target: shaped(o, "target", idForm, where), bearer: shaped(o, "bearer", keyForm, where), weight: shaped(o, "weight", decimalForm, where), idle: flag(o, "idle", where),
    amount: shaped(o, "amount", decimalForm, where), direct: shaped(o, "direct", decimalForm, where, true),
  };
}

function useOf(v: unknown, where: string): Use {
  const o = obj(v, where);
  return {
    target: shaped(o, "target", idForm, where), consumerKind: shaped(o, "consumer_kind", keyForm, where), consumerId: shaped(o, "consumer_id", idForm, where), sequence: count(o, "sequence", where),
    actor: shaped(o, "actor", idForm, where), taken: shaped(o, "taken", timeForm, where),
  };
}

export function versionOf(v: unknown, where: string): Version {
  const o = obj(v, where);
  const out: Version = {
    version: count(o, "version", where), currency: shaped(o, "currency", currencyForm, where), start: shaped(o, "period_start", timeForm, where), end: shaped(o, "period_end", timeForm, where),
    owner: shaped(o, "owner", idForm, where), quantum: shaped(o, "quantum", decimalForm, where), supersedes: count(o, "supersedes", where, true),
    covers: list(o.covers, `${where}.covers`).map((c, i) => coverOf(c, `${where}.covers[${i}]`)), state: oneOf(o, "state", versionStates, where), standing: standingOf(o.standing, `${where}.standing`),
    superseded: flag(o, "superseded", where), supersededBy: count(o, "superseded_by", where, true), opener: shaped(o, "opener", idForm, where), writers: ids(o.writers, `${where}.writers`),
    openedAt: shaped(o, "opened_at", timeForm, where), changedAt: shaped(o, "changed_at", timeForm, where), withdrawnBy: shaped(o, "withdrawn_by", idForm, where, true),
    withdrawReason: shaped(o, "withdraw_reason", keyForm, where, true), approval: approvalOf(o.approval, `${where}.approval`), calculation: calculationOf(o.calculation, `${where}.calculation`),
    assets: list(o.assets, `${where}.assets`).map((a, i) => assetOf(a, `${where}.assets[${i}]`)), components: list(o.components, `${where}.components`).map((c, i) => componentOf(c, `${where}.components[${i}]`)),
    basis: basisOf(o.basis, `${where}.basis`), figures: figuresOf(o.figures, `${where}.figures`), shares: list(o.shares, `${where}.shares`).map((s, i) => shareOf(s, `${where}.shares[${i}]`)),
    assetSums: list(o.asset_sums, `${where}.asset_sums`).map((s, i) => { const x = obj(s, `${where}.asset_sums[${i}]`); return { asset: shaped(x, "asset", idForm, where), sum: shaped(x, "sum", decimalForm, where) }; }),
    uses: list(o.uses, `${where}.uses`).map((u, i) => useOf(u, `${where}.uses[${i}]`)),
  };
  need(out.calculation.state === (out.state === "approval_recorded" ? "ready" : out.state === "withdrawn" ? "withdrawn" : "not_ready"), `${where}.calculation.state`);
  return out;
}

function revisionOf(v: unknown, where: string): Revision | null {
  if (v === null || v === undefined) return null;
  const o = obj(v, where);
  return {
    number: count(o, "number", where), state: oneOf(o, "state", ["pending", "approved"] as const, where), kind: shaped(o, "kind", keyForm, where), cap: shaped(o, "cap", decimalForm, where),
    evidence: shaped(o, "evidence", idForm, where), author: shaped(o, "author", idForm, where), approver: shaped(o, "approver", idForm, where, true), registeredAt: shaped(o, "registered_at", timeForm, where),
    changedAt: shaped(o, "changed_at", timeForm, where),
    entries: list(o.entries, `${where}.entries`).map((e, i) => { const x = obj(e, `${where}.entries[${i}]`); return { from: shaped(x, "from", timeForm, where), to: shaped(x, "to", timeForm, where), amount: shaped(x, "amount", decimalForm, where) }; }),
  };
}

function registeredOf(v: unknown, where: string): Registered {
  const o = obj(v, where);
  return {
    id: shaped(o, "id", idForm, where), external: shaped(o, "external", idForm, where), method: shaped(o, "method", keyForm, where), currency: shaped(o, "currency", currencyForm, where),
    revisions: count(o, "revisions", where), used: count(o, "used", where), approved: revisionOf(o.approved, `${where}.approved`), pending: revisionOf(o.pending, `${where}.pending`),
  };
}

export function detailOf(body: Record<string, unknown>, id: string): PoolDetail {
  need(body.schema === 1, "schema");
  const o = obj(body.pool, "pool");
  const out: PoolDetail = {
    id: shaped(o, "id", idForm, "pool"), versions: list(o.versions, "pool.versions").map((r, i) => rowOf(r, `pool.versions[${i}]`)), version: versionOf(o.version, "pool.version"),
    registered: list(o.registered_assets, "pool.registered_assets").map((r, i) => registeredOf(r, `pool.registered_assets[${i}]`)),
  };
  need(out.id === id, "pool.id");
  need(out.versions.some((r) => r.version === out.version.version), "pool.version.version");
  return out;
}

export async function loadPools(reader: Reader, after = ""): Promise<PoolPage> {
  return pageOf(await reader.read("/cost-pools" + (after ? "?after=" + encodeURIComponent(after) : "")));
}

export async function loadPool(reader: Reader, id: string, version = 0): Promise<PoolDetail> {
  return detailOf(await reader.read("/cost-pools/" + encodeURIComponent(id) + (version > 0 ? "?version=" + version : "")), id);
}

export type Loaded = { detail: PoolDetail; revision: string };

export async function loadPoolAt(reader: Reader, revisionOf: () => Promise<string>, id: string, version = 0): Promise<Loaded> {
  const revision = await revisionOf();
  need(typeof revision === "string" && revision.length > 0, "revision");
  return { detail: await loadPool(reader, id, version), revision };
}
