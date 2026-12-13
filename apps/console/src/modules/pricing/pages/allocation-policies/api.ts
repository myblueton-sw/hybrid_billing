export const approvals = ["awaiting_approval", "approved", "simulation_only"] as const;
export const purposes = ["showback", "simulation", "chargeback"] as const;
export const runStates = ["staging", "held", "sealed", "published", "withdrawn"] as const;
export const calculations = ["ready", "review", "not_ready", "withdrawn"] as const;
export type Approval = (typeof approvals)[number];
export type Purpose = (typeof purposes)[number];
export type RunState = (typeof runStates)[number];
export type Calculation = (typeof calculations)[number];

export type Conservation = { currency: string; total: string; allocated: string; unallocated: string; balanced: boolean; byBearer: Record<string, string> };
export type CalculationRead = { state: Calculation; reasons: string[] };
export type RunRow = { id: string; purpose: Purpose; state: RunState; wasPublished: boolean; calculation: CalculationRead; conservation: Conservation | null };
export type VersionRow = { version: number; currency: string; start: string; end: string; total: string; algorithm: string; opener: string; approver: string; approval: Approval };
export type Chargeback = { version: number; run: string; start: string; end: string; conservation: Conservation };
export type PoolSummary = { id: string; latest: VersionRow; versions: number; runs: RunRow[]; chargebacks: Chargeback[] };
export type PoolPage = { pools: PoolSummary[]; next: string };
export type Step = { kind: string; amount: string; denominator: string; capacity: string; residualBearer: string; key: string };
export type Version = VersionRow & { quantum: string; denominator: string; capacity: string; residualBearer: string; steps: Step[]; runs: RunRow[] };
export type Settlement = { step: string; bearer: string; reference: string; deviation: boolean; proposer: string; approver: string };
export type RunRef = { version: number; run: string };
export type StepView = { kind: string; amount: string; declared: number; staged: number; weightSum: string; denominator: string; residual: string; residualReason: string };
export type Share = { step: string; target: string; bearer: string; weight: string; amount: string; residual: boolean };
export type Total = { target: string; bearer: string; amount: string };
export type Difference = { target: string; amount: string; current: string; difference: string };
export type Use = { target: string; consumerKind: string; consumerId: string; sequence: number; actor: string; taken: string };
export type Review = { reviewer: string; digest: string; current: RunRef | null; differences: Difference[] };
export type Run = RunRow & {
  algorithm: string; declared: number; staged: number; targets: number; notKnown: number; hold: string; holdStep: string; weightSum: string; denominator: string; starter: string;
  started: string; changed: string; steps: StepView[]; pending: Settlement | null; settled: Settlement[]; review: Review | null; publisher: string; digest: string;
  supersedes: RunRef | null; supersededBy: RunRef | null; withdrawReason: string; withdrawer: string; residual: string; residualReason: string; shares: Share[]; totals: Total[]; uses: Use[];
};
export type PoolDetail = { id: string; versions: VersionRow[]; version: Version; run: Run | null };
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
export const decimalForm = /^-?(0|[1-9]\d*)(\.\d{1,38})?$/;
const timeForm = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;
const keyForm = /^[a-z_0-9]{1,64}$/;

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
function count(o: Obj, k: string, where: string): number {
  const v = o[k];
  need(typeof v === "number" && Number.isSafeInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}
function flag(o: Obj, k: string, where: string): boolean {
  need(typeof o[k] === "boolean", `${where}.${k}`);
  return o[k] as boolean;
}
function oneOf<T extends string>(o: Obj, k: string, values: readonly T[], where: string): T {
  const v = text(o, k, where);
  need((values as readonly string[]).includes(v), `${where}.${k}`);
  return v as T;
}
function keys(v: unknown, where: string): string[] {
  return list(v, where).map((r, i) => {
    need(typeof r === "string" && keyForm.test(r), `${where}[${i}]`);
    return r as string;
  });
}

function conservationOf(v: unknown, where: string): Conservation | null {
  if (v === null) return null;
  const o = obj(v, where);
  const by = obj(o.by_bearer, `${where}.by_bearer`);
  const byBearer: Record<string, string> = {};
  for (const [k, x] of Object.entries(by)) {
    need(keyForm.test(k) && typeof x === "string" && decimalForm.test(x), `${where}.by_bearer.${k}`);
    byBearer[k] = x as string;
  }
  return {
    currency: shaped(o, "currency", currencyForm, where), total: shaped(o, "total", decimalForm, where), allocated: shaped(o, "allocated", decimalForm, where),
    unallocated: shaped(o, "unallocated", decimalForm, where), balanced: flag(o, "balanced", where), byBearer,
  };
}

function calculationOf(v: unknown, where: string): CalculationRead {
  const o = obj(v, where);
  return { state: oneOf(o, "state", calculations, where), reasons: keys(o.reasons, `${where}.reasons`) };
}

export function expectedCalculation(purpose: Purpose, state: RunState): Calculation {
  if (state === "published") return "ready";
  if (state === "withdrawn") return "withdrawn";
  if (state === "sealed" && purpose === "chargeback") return "review";
  return "not_ready";
}

function readable(row: RunRow): boolean {
  return row.wasPublished || (row.state === "sealed" && row.purpose === "chargeback");
}

function runRowOf(v: unknown, where: string): RunRow {
  const o = obj(v, where);
  const row: RunRow = {
    id: shaped(o, "id", idForm, where), purpose: oneOf(o, "purpose", purposes, where), state: oneOf(o, "state", runStates, where), wasPublished: flag(o, "was_published", where),
    calculation: calculationOf(o.calculation, `${where}.calculation`), conservation: conservationOf(o.conservation, `${where}.conservation`),
  };
  need(row.calculation.state === expectedCalculation(row.purpose, row.state), `${where}.calculation.state`);
  need(row.state !== "published" || row.wasPublished, `${where}.was_published`);
  need(row.conservation === null || readable(row), `${where}.conservation`);
  return row;
}

function versionRowOf(v: unknown, where: string): VersionRow {
  const o = obj(v, where);
  const row: VersionRow = {
    version: count(o, "version", where), currency: shaped(o, "currency", currencyForm, where), start: shaped(o, "period_start", timeForm, where), end: shaped(o, "period_end", timeForm, where),
    total: shaped(o, "total", decimalForm, where), algorithm: shaped(o, "algorithm", keyForm, where), opener: shaped(o, "opener", idForm, where),
    approver: shaped(o, "approver", idForm, where, true), approval: oneOf(o, "approval", approvals, where),
  };
  need(row.version > 0, `${where}.version`);
  need((row.approval === "approved") === (row.approver !== ""), `${where}.approver`);
  return row;
}

function sameAmount(a: Conservation, currency: string, total: string, where: string): void {
  need(a.currency === currency, `${where}.currency`);
  need(a.total === total, `${where}.total`);
}

function chargebackOf(v: unknown, where: string): Chargeback {
  const o = obj(v, where);
  const conservation = conservationOf(o.conservation, `${where}.conservation`);
  need(conservation !== null, `${where}.conservation`);
  return { version: count(o, "version", where), run: shaped(o, "run", idForm, where), start: shaped(o, "period_start", timeForm, where), end: shaped(o, "period_end", timeForm, where), conservation: conservation! };
}

export function summaryOf(v: unknown, where: string): PoolSummary {
  const o = obj(v, where);
  const out: PoolSummary = {
    id: shaped(o, "id", idForm, where), latest: versionRowOf(o.latest, `${where}.latest`), versions: count(o, "versions", where),
    runs: list(o.runs, `${where}.runs`).map((r, i) => runRowOf(r, `${where}.runs[${i}]`)), chargebacks: list(o.chargebacks, `${where}.chargebacks`).map((r, i) => chargebackOf(r, `${where}.chargebacks[${i}]`)),
  };
  need(out.versions >= out.latest.version, `${where}.versions`);
  need(out.runs.every((r) => r.conservation === null), `${where}.runs.conservation`);
  return out;
}

export function pageOf(body: Record<string, unknown>): PoolPage {
  need(body.schema === 1, "schema");
  return { pools: list(body.pools, "pools").map((p, i) => summaryOf(p, `pools[${i}]`)), next: shaped(body, "next", idForm, "page", true) };
}

function stepOf(v: unknown, where: string): Step {
  const o = obj(v, where);
  return {
    kind: shaped(o, "kind", keyForm, where), amount: shaped(o, "amount", decimalForm, where), denominator: shaped(o, "denominator", keyForm, where, true),
    capacity: shaped(o, "capacity", decimalForm, where, true), residualBearer: shaped(o, "residual_bearer", keyForm, where, true), key: shaped(o, "key", keyForm, where, true),
  };
}

export function versionOf(v: unknown, where: string): Version {
  const o = obj(v, where);
  const out: Version = {
    ...versionRowOf(o, where), quantum: shaped(o, "quantum", decimalForm, where), denominator: shaped(o, "denominator", keyForm, where, true),
    capacity: shaped(o, "capacity", decimalForm, where, true), residualBearer: shaped(o, "residual_bearer", keyForm, where, true),
    steps: list(o.steps, `${where}.steps`).map((s, i) => stepOf(s, `${where}.steps[${i}]`)), runs: list(o.runs, `${where}.runs`).map((r, i) => runRowOf(r, `${where}.runs[${i}]`)),
  };
  need((out.steps.length > 0) === (out.approval === "simulation_only") || out.approval === "approved", `${where}.approval`);
  for (const [i, r] of out.runs.entries()) if (r.conservation) sameAmount(r.conservation, out.currency, out.total, `${where}.runs[${i}].conservation`);
  return out;
}

function settlementOf(v: unknown, where: string): Settlement {
  const o = obj(v, where);
  return {
    step: shaped(o, "step", keyForm, where, true), bearer: shaped(o, "bearer", keyForm, where), reference: shaped(o, "reference", idForm, where), deviation: flag(o, "deviation", where),
    proposer: shaped(o, "proposer", idForm, where), approver: shaped(o, "approver", idForm, where, true),
  };
}

function refOf(v: unknown, where: string): RunRef | null {
  if (v === null) return null;
  const o = obj(v, where);
  return { version: count(o, "version", where), run: shaped(o, "run", idForm, where) };
}

function stepViewOf(v: unknown, where: string): StepView {
  const o = obj(v, where);
  return {
    kind: shaped(o, "kind", keyForm, where), amount: shaped(o, "amount", decimalForm, where), declared: count(o, "declared", where), staged: count(o, "staged", where),
    weightSum: shaped(o, "weight_sum", decimalForm, where, true), denominator: shaped(o, "denominator", decimalForm, where, true), residual: shaped(o, "residual", decimalForm, where, true),
    residualReason: shaped(o, "residual_reason", keyForm, where, true),
  };
}

function shareOf(v: unknown, where: string): Share {
  const o = obj(v, where);
  return {
    step: shaped(o, "step", keyForm, where, true), target: shaped(o, "target", idForm, where), bearer: shaped(o, "bearer", keyForm, where), weight: shaped(o, "weight", decimalForm, where, true),
    amount: shaped(o, "amount", decimalForm, where), residual: flag(o, "residual", where),
  };
}

function differenceOf(v: unknown, where: string): Difference {
  const o = obj(v, where);
  const out = { target: shaped(o, "target", idForm, where), amount: shaped(o, "amount", decimalForm, where, true), current: shaped(o, "current", decimalForm, where, true), difference: shaped(o, "difference", decimalForm, where) };
  need(out.amount !== "" || out.current !== "", `${where}.amount`);
  return out;
}

function reviewOf(v: unknown, where: string): Review | null {
  if (v === null) return null;
  const o = obj(v, where);
  return {
    reviewer: shaped(o, "reviewer", idForm, where, true), digest: shaped(o, "digest", idForm, where), current: refOf(o.current_chargeback ?? null, `${where}.current_chargeback`),
    differences: list(o.differences, `${where}.differences`).map((d, i) => differenceOf(d, `${where}.differences[${i}]`)),
  };
}

function useOf(v: unknown, where: string): Use {
  const o = obj(v, where);
  return {
    target: shaped(o, "target", idForm, where), consumerKind: shaped(o, "consumer_kind", keyForm, where), consumerId: shaped(o, "consumer_id", idForm, where), sequence: count(o, "sequence", where),
    actor: shaped(o, "actor", idForm, where), taken: shaped(o, "taken", timeForm, where),
  };
}

export function runOf(v: unknown, where: string): Run {
  const o = obj(v, where);
  const pending = o.pending_settlement === null ? null : settlementOf(o.pending_settlement, `${where}.pending_settlement`);
  const out: Run = {
    ...runRowOf(o, where), algorithm: shaped(o, "algorithm", keyForm, where), declared: count(o, "declared", where), staged: count(o, "staged", where), targets: count(o, "targets", where),
    notKnown: count(o, "not_known", where), hold: shaped(o, "hold", keyForm, where, true), holdStep: shaped(o, "hold_step", keyForm, where, true),
    weightSum: shaped(o, "weight_sum", decimalForm, where, true), denominator: shaped(o, "denominator", decimalForm, where, true), starter: shaped(o, "starter", idForm, where),
    started: shaped(o, "started", timeForm, where), changed: shaped(o, "changed", timeForm, where), steps: list(o.steps, `${where}.steps`).map((s, i) => stepViewOf(s, `${where}.steps[${i}]`)),
    pending, settled: list(o.settled, `${where}.settled`).map((s, i) => settlementOf(s, `${where}.settled[${i}]`)), review: reviewOf(o.review, `${where}.review`),
    publisher: shaped(o, "publisher", idForm, where, true), digest: shaped(o, "digest", idForm, where, true), supersedes: refOf(o.supersedes, `${where}.supersedes`),
    supersededBy: refOf(o.superseded_by, `${where}.superseded_by`), withdrawReason: shaped(o, "withdraw_reason", keyForm, where, true), withdrawer: shaped(o, "withdrawer", idForm, where, true),
    residual: shaped(o, "residual", decimalForm, where, true), residualReason: shaped(o, "residual_reason", keyForm, where, true),
    shares: list(o.shares, `${where}.shares`).map((s, i) => shareOf(s, `${where}.shares[${i}]`)), totals: list(o.totals, `${where}.totals`).map((s, i) => {
      const x = obj(s, `${where}.totals[${i}]`);
      return { target: shaped(x, "target", idForm, where), bearer: shaped(x, "bearer", keyForm, where), amount: shaped(x, "amount", decimalForm, where) };
    }), uses: list(o.uses, `${where}.uses`).map((u, i) => useOf(u, `${where}.uses[${i}]`)),
  };
  need((out.conservation !== null) === (out.shares.length > 0), `${where}.shares`);
  need(out.state !== "held" || out.hold !== "", `${where}.hold`);
  need(out.state !== "withdrawn" || out.withdrawReason !== "", `${where}.withdraw_reason`);
  return out;
}

export function detailOf(body: Record<string, unknown>, id: string, run = ""): PoolDetail {
  need(body.schema === 1, "schema");
  const o = obj(body.pool, "pool");
  const out: PoolDetail = {
    id: shaped(o, "id", idForm, "pool"), versions: list(o.versions, "pool.versions").map((r, i) => versionRowOf(r, `pool.versions[${i}]`)), version: versionOf(o.version, "pool.version"),
    run: o.run === null ? null : runOf(o.run, "pool.run"),
  };
  need(out.id === id, "pool.id");
  need(out.versions.some((r) => r.version === out.version.version), "pool.version.version");
  if (out.run) {
    const listed = out.version.runs.find((r) => r.id === out.run!.id);
    need(!!listed && listed.state === out.run.state, "pool.run.id");
    if (out.run.conservation) sameAmount(out.run.conservation, out.version.currency, out.version.total, "pool.run.conservation");
  }
  need(!run || out.run?.id === run, "pool.run");
  return out;
}

export async function loadPools(reader: Reader, after = ""): Promise<PoolPage> {
  return pageOf(await reader.read("/shared-pools" + (after ? "?after=" + encodeURIComponent(after) : "")));
}

export function poolPath(id: string, version = 0, run = ""): string {
  const q = new URLSearchParams();
  if (version > 0) q.set("version", String(version));
  if (run) q.set("run", run);
  const s = q.toString();
  return "/shared-pools/" + encodeURIComponent(id) + (s ? "?" + s : "");
}

export async function loadPool(reader: Reader, id: string, version = 0, run = ""): Promise<PoolDetail> {
  return detailOf(await reader.read(poolPath(id, version, run)), id, run);
}

const preference: RunState[] = ["sealed", "held", "staging", "published", "withdrawn"];

export function runToShow(version: Version): string {
  for (const state of preference) {
    const found = [...version.runs].reverse().find((r) => r.state === state);
    if (found) return found.id;
  }
  return "";
}

export type Loaded = { detail: PoolDetail; revision: string; chosen: boolean };

export async function loadPoolAt(reader: Reader, revisionOf: () => Promise<string>, id: string, version = 0, run = ""): Promise<Loaded> {
  const revision = await revisionOf();
  need(typeof revision === "string" && revision.length > 0, "revision");
  const detail = await loadPool(reader, id, version, run);
  if (run || detail.run) return { detail, revision, chosen: false };
  const pick = runToShow(detail.version);
  if (!pick) return { detail, revision, chosen: false };
  return { detail: await loadPool(reader, id, detail.version.version, pick), revision, chosen: true };
}
