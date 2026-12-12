import type { ContractsPage, ContractsQuery } from "../../../../service/contracts";
import type {
  ClaimApplication,
  ClaimComponent,
  ClaimHold,
  ClaimRemaining,
  ClaimReversal,
  ClaimRevision,
  ClaimSource,
  ContractRef,
  ContractTrace,
  CoverageRead,
  Read,
  Scope,
  Trace,
} from "./contract";
export * from "./contract";

export type Reader = {
  read(path: string): Promise<Record<string, unknown>>;
  contracts(query: ContractsQuery): Promise<ContractsPage>;
  parties(): Promise<{ id: string; name: string }[]>;
};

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

export const pageLimit = 5;
export const detailLimit = 100;
const concurrency = 4;

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);
const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;
const day = /^\d{4}-\d{2}-\d{2}$/;
const time = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;

export function validDecimal(v: unknown): v is string {
  return typeof v === "string" && v.length <= 80 && /^-?(0|[1-9]\d*)(\.\d{1,38})?$/.test(v);
}

function need(ok: boolean, where: string) {
  if (!ok) throw new Malformed(where);
}
function str(o: Obj, k: string, where: string, optional = false): string {
  const v = o[k];
  if (v === undefined && optional) return "";
  need(typeof v === "string" && v.length <= 4096 && !/[\u0000-\u001f\u007f]/.test(v), `${where}.${k}`);
  return v as string;
}
function ident(o: Obj, k: string, where: string, optional = false): string {
  const v = str(o, k, where, optional);
  need(v === "" ? optional : idPattern.test(v), `${where}.${k}`);
  return v;
}
function dec(o: Obj, k: string, where: string, optional = false): string {
  const v = o[k];
  if ((v === undefined || v === "") && optional) return "";
  need(validDecimal(v), `${where}.${k}`);
  return v as string;
}
function date(o: Obj, k: string, where: string, optional = false): string {
  const v = str(o, k, where, optional);
  need(v === "" ? optional : day.test(v), `${where}.${k}`);
  return v;
}
function stamp(o: Obj, k: string, where: string): string {
  const v = str(o, k, where, true);
  need(v === "" || time.test(v), `${where}.${k}`);
  return v;
}
function list(o: Obj, k: string, where: string): unknown[] {
  const v = o[k];
  need(Array.isArray(v) && v.length <= 1000, `${where}.${k}`);
  return v as unknown[];
}
function obj(v: unknown, where: string): Obj {
  need(isObj(v), where);
  return v as Obj;
}
function envelope(body: unknown, where: string): Obj {
  const o = obj(body, where);
  need(o.schema === 1 && o.read_only === true, `${where}.schema`);
  return o;
}

function scopeOf(v: unknown, where: string): Scope {
  const o = obj(v, where);
  return { contract: ident(o, "contract", where, true), component: ident(o, "component", where, true), instance: ident(o, "instance", where, true) };
}

function componentOf(v: unknown, where: string): ClaimComponent {
  const o = obj(v, where);
  need(typeof o.billable === "boolean", `${where}.billable`);
  return {
    id: ident(o, "id", where),
    kind: ident(o, "kind", where),
    billable: o.billable as boolean,
    route: ident(o, "route", where),
    reference: str(o, "reference", where, true),
    instances: list(o, "instances", where).map((x, i) => {
      need(typeof x === "string" && idPattern.test(x), `${where}.instances.${i}`);
      return x as string;
    }),
    billing: ident(o, "billing", where),
  };
}

export function revisionsOf(body: unknown, contract: string): ClaimRevision[] {
  const o = envelope(body, "contract");
  need(o.contract === contract, "contract.contract");
  return list(o, "revisions", "contract").map((v, i) => {
    const where = `revisions.${i}`;
    const r = obj(v, where);
    need(Number.isSafeInteger(r.number) && (r.number as number) > 0, `${where}.number`);
    return {
      number: r.number as number,
      from: date(r, "from", where),
      to: date(r, "to", where, true),
      effective_to: date(r, "effective_to", where, true),
      path: ident(r, "path", where),
      state: ident(r, "state", where),
      author: ident(r, "author", where, true),
      approver: ident(r, "approver", where, true),
      approved_at: stamp(r, "approved_at", where),
      components: list(r, "components", where).map((c, j) => componentOf(c, `${where}.components.${j}`)),
    };
  });
}

function reversalOf(v: unknown, where: string): ClaimReversal {
  const o = obj(v, where);
  return {
    id: ident(o, "id", where),
    application: ident(o, "application", where),
    quantity: dec(o, "quantity", where),
    amount: dec(o, "amount", where),
    state: ident(o, "state", where),
    author: ident(o, "author", where, true),
    approver: ident(o, "approver", where, true),
    written_at: stamp(o, "written_at", where),
    approved_at: stamp(o, "approved_at", where),
  };
}

export function applicationOf(v: unknown, where = "application"): ClaimApplication {
  const o = obj(v, where);
  const a = obj(o.application, `${where}.application`);
  const inner = `${where}.application`;
  return {
    id: ident(a, "id", inner),
    scope: scopeOf(a.scope, `${inner}.scope`),
    start: date(a, "start", inner, true),
    end: date(a, "end", inner, true),
    mode: ident(a, "mode", inner),
    source: ident(a, "source", inner, true),
    quantity: dec(a, "quantity", inner),
    amount: dec(a, "amount", inner),
    currency: ident(a, "currency", inner),
    calculation: ident(a, "calculation", inner, true),
    origin: ident(a, "origin", inner, true),
    reference: str(a, "reference", inner, true),
    state: ident(o, "state", where),
    reversed_quantity: dec(o, "reversed_quantity", where, true),
    reversed_amount: dec(o, "reversed_amount", where, true),
    confirmed_at: stamp(o, "confirmed_at", where),
    reversals: o.reversals === undefined ? null : list(o, "reversals", where).map((r, i) => reversalOf(r, `${where}.reversals.${i}`)),
  };
}

export function applicationsOf(body: unknown): { rows: ClaimApplication[]; next: string } {
  const o = envelope(body, "applications");
  return { rows: list(o, "applications", "applications").map((v, i) => applicationOf(v, `applications.${i}`)), next: ident(o, "next", "applications", true) };
}

export function applicationDetailOf(body: unknown, id: string): ClaimApplication {
  const o = envelope(body, "detail");
  const out = applicationOf(o.application, "detail");
  need(out.id === id && out.reversals !== null, "detail.application");
  return out;
}

export function holdsOf(body: unknown): { rows: ClaimHold[]; next: string } {
  const o = envelope(body, "holds");
  const rows = list(o, "holds", "holds").map((v, i) => {
    const where = `holds.${i}`;
    const h = obj(v, where);
    need(Number.isSafeInteger(h.count) && (h.count as number) >= 0, `${where}.count`);
    return {
      id: ident(h, "id", where),
      kind: ident(h, "kind", where),
      state: ident(h, "state", where),
      scope: scopeOf(h.scope, `${where}.scope`),
      start: date(h, "start", where, true),
      end: date(h, "end", where, true),
      reason: ident(h, "reason", where, true),
      count: h.count as number,
      applications: list(h, "applications", where).map((x, j) => {
        need(typeof x === "string" && idPattern.test(x), `${where}.applications.${j}`);
        return x as string;
      }),
    };
  });
  return { rows, next: ident(o, "next", "holds", true) };
}

export function sourceOf(body: unknown, id: string): ClaimSource {
  const o = envelope(body, "source");
  const s = obj(o.source, "source.source");
  const out: ClaimSource = {
    source: ident(s, "source", "source"),
    quantity: dec(s, "quantity", "source", true),
    amount: dec(s, "amount", "source", true),
    currency: ident(s, "currency", "source", true),
    used_quantity: dec(s, "used_quantity", "source", true),
    used_amount: dec(s, "used_amount", "source", true),
    remaining: list(s, "remaining", "source").map((v, i): ClaimRemaining => {
      const where = `source.remaining.${i}`;
      const r = obj(v, where);
      return { application: ident(r, "application", where), scope: scopeOf(r.scope, `${where}.scope`), quantity: dec(r, "quantity", where, true), amount: dec(r, "amount", where, true) };
    }),
  };
  need(out.source === id, "source.source");
  return out;
}

const enc = encodeURIComponent;

function failure(e: unknown): { refused?: ReadRefused; code: string } {
  const failed = e as { failure?: unknown; code?: unknown; message?: unknown };
  const code = typeof failed?.code === "string" && failed.code ? failed.code : typeof failed?.message === "string" ? failed.message : "unavailable";
  if (failed?.failure === "unauthenticated") return { refused: new ReadRefused("unauthenticated", code), code };
  if (failed?.failure === "denied") return { refused: new ReadRefused("denied", code), code };
  return { code };
}

async function attempt<T>(run: () => Promise<T>, missing = "unsupported_command"): Promise<Read<T>> {
  try {
    return { kind: "ok", value: await run() };
  } catch (e) {
    const f = failure(e);
    if (f.refused) throw f.refused;
    if (f.code === missing) return { kind: "none" };
    return { kind: "failed", code: f.code };
  }
}

async function paged<T>(reader: Reader, path: string, parse: (b: unknown) => { rows: T[]; next: string }): Promise<{ rows: T[]; more: boolean }> {
  const rows: T[] = [];
  let next = "";
  for (let page = 0; page < pageLimit; page++) {
    const got = parse(await reader.read(path + (next ? "&after=" + enc(next) : "")));
    rows.push(...got.rows);
    next = got.next;
    if (!next) return { rows, more: false };
  }
  return { rows, more: true };
}

export async function pool<T, R>(items: readonly T[], run: (item: T) => Promise<R>, width = concurrency): Promise<R[]> {
  const out: R[] = new Array(items.length);
  let index = 0;
  const lanes = Array.from({ length: Math.min(width, items.length) }, async () => {
    while (index < items.length) {
      const mine = index++;
      out[mine] = await run(items[mine]);
    }
  });
  await Promise.all(lanes);
  return out;
}

export function effectiveRevision(revisions: ClaimRevision[], today: string): ClaimRevision | undefined {
  const live = revisions.filter((r) => r.state !== "withdrawn");
  const current = live.filter((r) => r.state === "approved" && r.from <= today && (!r.effective_to || today < r.effective_to));
  return (current.length ? current : live).at(-1) ?? revisions.at(-1);
}

export const coveredBilling = new Set(["platform", "external_order", "route_unknown"]);

export function coverageScopes(contract: string, revision: ClaimRevision | undefined): Scope[] {
  if (!revision) return [];
  return revision.components
    .filter((c) => coveredBilling.has(c.billing))
    .flatMap((c) => c.instances.map((instance) => ({ contract, component: c.id, instance })));
}

async function contractList(reader: Reader, today: string): Promise<{ rows: ContractsPage["contracts"]; more: boolean }> {
  const rows: ContractsPage["contracts"] = [];
  let after = "";
  for (let page = 0; page < pageLimit; page++) {
    let got: ContractsPage;
    try {
      got = await reader.contracts({ on: today, limit: 100, ...(after ? { after } : {}) });
    } catch (e) {
      const f = failure(e);
      throw f.refused ?? e;
    }
    rows.push(...got.contracts);
    after = got.next;
    if (!after) return { rows, more: false };
  }
  return { rows, more: true };
}

async function traceOf(reader: Reader, contract: ContractRef, today: string): Promise<ContractTrace> {
  const revisions = await attempt(async () => revisionsOf(await reader.read("/claims/contracts/" + enc(contract.id)), contract.id));
  const scopes = coverageScopes(contract.id, revisions.kind === "ok" ? effectiveRevision(revisions.value, today) : undefined);
  const coverage = await pool(scopes, async (scope): Promise<CoverageRead> => {
    let more = false;
    const read = await attempt(async () => {
      const got = await paged(reader, `/claims/coverage?contract=${enc(scope.contract)}&component=${enc(scope.component)}&instance=${enc(scope.instance)}`, applicationsOf);
      more = got.more;
      return got.rows;
    });
    return { scope, read, more };
  });
  let externalsMore = false, holdsMore = false;
  const externals = await attempt(async () => {
    const got = await paged(reader, "/claims/externals?contract=" + enc(contract.id), applicationsOf);
    externalsMore = got.more;
    return got.rows;
  });
  const holds = await attempt(async () => {
    const got = await paged(reader, "/claims/holds?contract=" + enc(contract.id), holdsOf);
    holdsMore = got.more;
    return got.rows;
  });
  return { contract, revisions, coverage, externals, holds, externalsMore, holdsMore };
}

export function appliedOf(contracts: ContractTrace[]): ClaimApplication[] {
  const seen = new Map<string, ClaimApplication>();
  for (const c of contracts) {
    for (const cov of c.coverage) if (cov.read.kind === "ok") for (const a of cov.read.value) seen.set(a.id, a);
    if (c.externals.kind === "ok") for (const a of c.externals.value) seen.set(a.id, a);
  }
  return [...seen.values()];
}

export async function loadTrace(reader: Reader, today: string): Promise<Trace> {
  const [listed, parties] = await Promise.all([
    contractList(reader, today),
    reader.parties().catch((e) => {
      const f = failure(e);
      if (f.refused?.failure === "unauthenticated") throw f.refused;
      return [] as { id: string; name: string }[];
    }),
  ]);
  const names = new Map(parties.map((p) => [p.id, p.name]));
  const refs: ContractRef[] = listed.rows.map((c) => ({ id: c.id, name: c.name, buyer: c.buyer, buyerName: names.get(c.buyer) ?? "", currency: c.currency, state: c.state }));
  const contracts = await pool(refs, (ref) => traceOf(reader, ref, today));
  const applied = appliedOf(contracts);
  const wanted = applied.slice(0, detailLimit);
  const details = await pool(wanted, async (a) => ({ id: a.id, read: await attempt(async () => applicationDetailOf(await reader.read("/claims/applications/" + enc(a.id)), a.id)) }));
  const sourceIds = [...new Set(applied.filter((a) => a.source).map((a) => a.source))].slice(0, detailLimit);
  const sources = await pool(sourceIds, async (id) => ({ id, read: await attempt(async () => sourceOf(await reader.read("/claims/sources/" + enc(id)), id)) }));
  return { today, contracts, contractsMore: listed.more, sources, details, detailsCapped: applied.length > detailLimit };
}
