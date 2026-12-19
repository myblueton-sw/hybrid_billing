import { Malformed, rowOf, type ApprovalState, type Money, type Reader, type Row } from "./runs-api";

export type Step = { name: string; basis: string; parameter: string; outcome: string };
export type Trace = { rule: string; total: string; steps: Step[] };
export type Layer = { providerName?: string; services?: string[]; candidate: string; account: string; provider: string; currency: string; held: boolean; traces: Trace[] };
export type LineCharge = { rule: string; kind: string; amount: string; currency: string };
export type Origin = { kind: string; document: string; key: string; chunk: number; position: number; digest: string; line: string };
export type Line = {
  candidate: string; provider: string; id: string; cls: string; sku: string; productName?: string; service: string; group: string; cost: string; quantity: string; currency: string;
  account: string; excluded: string; notSold: string; charges: LineCharge[]; sources: Origin[];
};
export type Totals = { count: number; listed: number; excluded: number; notSold: number; cost: Money[]; lineCharge: Money[]; unattached: Money[]; complete: boolean };
export type Lines = { items: Line[]; next: string; totals: Totals };
export type ExcludedRef = { candidate: string; account: string; provider: string; line: string };
export type ExcludedGroup = { reason: string; count: number; lines: ExcludedRef[] };
export type Unattached = { candidate: string; account: string; provider: string; rule: string; kind: string; line: string; amount: string; currency: string };
export type Hint = { command: string; target: string };
export type NotCharged = { provider: string; account: string; source: string; binding: string; reason: string; data: string; action: Hint | null };
export type Recorded = [string, string][];
export type Evidence = {
  candidate: string; account: string; provider: string; digest: string; approval: string; run: string; sourceVersion: string; target: string;
  mappingRevision: number; manifest: number; profile: string; profileRevision: string; mappingDigest: string; targetDigest: string;
  source: { manifest: number; content: string; attribution: string }; input: Recorded; binding: Recorded;
};
export type LineCut = { candidate: string; listed: number; total: number };
export type Bounds = {
  candidatesMax: number; linesMax: number; accountsMax: number; candidates: number; listed: number; truncated: boolean; linesTruncated: LineCut[]; accountsTruncated: boolean;
};
export type Top = Row & { approval: ApprovalState; asOf: string };
export type Explanation = {
  period: string; cycle: string; top: Top; layers: Layer[]; withheld: boolean; lines: Lines | null; excluded: ExcludedGroup[]; unattached: Unattached[];
  notCharged: NotCharged[]; evidence: Evidence[]; bounds: Bounds;
};

type Obj = Record<string, unknown>;
const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const currencyForm = /^[A-Z]{3}$/;
const decimalForm = /^-?(0|[1-9]\d*)(\.\d{1,38})?$/;
const timeForm = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/;
const digestForm = /^[a-f0-9]{64}$/;
const cursorForm = /^[A-Za-z0-9_-]{1,64}$/;

export const reasons = ["no_link", "link_pending", "no_data", "data_not_usable", "not_linked", "no_pricing_policy", "not_calculated", "changed_after_calculation", "bound_to_other_customer", "unknown"] as const;
export const sources = ["charge_binding", "charge_binding_proposal", "stale_candidate", "payer_attribution"] as const;
export const presence = ["received", "not_received", "unknown"] as const;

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
function moneyList(v: unknown, where: string): Money[] {
  const out = list(v, where).map((x, i) => {
    const o = obj(x, `${where}[${i}]`);
    return { currency: shaped(o, "currency", currencyForm, `${where}[${i}]`), amount: shaped(o, "amount", decimalForm, `${where}[${i}]`) };
  });
  need(new Set(out.map((m) => m.currency)).size === out.length, `${where}.currency`);
  return out;
}

function ref(o: Obj, where: string) {
  return { candidate: shaped(o, "candidate", idForm, where), account: text(o, "account", where), provider: text(o, "provider", where) };
}

function layerOf(v: unknown, where: string): Layer {
  const o = obj(v, where);
  return {
    ...ref(o, where), providerName: text(o, "provider_name", where, true),
    services: list(o.services === undefined ? [] : o.services, where).map((service) => text({ service }, "service", where)),
    currency: shaped(o, "currency", currencyForm, where), held: flag(o, "has_held_rule", where),
    traces: list(o.traces, `${where}.traces`).map((t, i) => {
      const tr = obj(t, `${where}.traces[${i}]`);
      return {
        rule: text(tr, "rule", `${where}.traces[${i}]`), total: shaped(tr, "total", decimalForm, `${where}.traces[${i}]`, true),
        steps: list(tr.steps, `${where}.traces[${i}].steps`).map((s, j) => {
          const st = obj(s, `${where}.steps[${j}]`);
          return { name: text(st, "name", `${where}.steps[${j}]`), basis: text(st, "basis", `${where}.steps[${j}]`), parameter: text(st, "parameter", `${where}.steps[${j}]`), outcome: text(st, "outcome", `${where}.steps[${j}]`) };
        }),
      };
    }),
  };
}

function originOf(v: unknown, where: string): Origin {
  const o = obj(v, where);
  return {
    kind: text(o, "kind", where), document: text(o, "document", where), key: text(o, "key", where), chunk: count(o, "chunk", where), position: count(o, "position", where),
    digest: shaped(o, "digest", digestForm, where, true), line: text(o, "line", where),
  };
}

function lineOf(v: unknown, where: string): Line {
  const o = obj(v, where);
  const line: Line = {
    candidate: shaped(o, "candidate", idForm, where), provider: text(o, "provider", where), id: text(o, "id", where), cls: text(o, "class", where), sku: text(o, "sku", where),
    productName: text(o, "product_name", where, true), service: text(o, "service", where), group: text(o, "group", where), cost: shaped(o, "cost", decimalForm, where, true), quantity: shaped(o, "quantity", decimalForm, where, true),
    currency: shaped(o, "currency", currencyForm, where, true), account: text(o, "account", where), excluded: text(o, "excluded_reason", where, true), notSold: text(o, "not_sold_outcome", where, true),
    charges: list(o.charges, `${where}.charges`).map((c, i) => {
      const ch = obj(c, `${where}.charges[${i}]`);
      return { rule: text(ch, "rule", `${where}.charges[${i}]`), kind: text(ch, "kind", `${where}.charges[${i}]`), amount: shaped(ch, "amount", decimalForm, `${where}.charges[${i}]`), currency: shaped(ch, "currency", currencyForm, `${where}.charges[${i}]`) };
    }),
    sources: list(o.sources, `${where}.sources`).map((s, i) => originOf(s, `${where}.sources[${i}]`)),
  };
  return line;
}

function linesOf(v: unknown, where: string): Lines {
  const o = obj(v, where);
  const t = obj(o.totals, `${where}.totals`);
  const totals: Totals = {
    count: count(t, "count", `${where}.totals`), listed: count(t, "listed", `${where}.totals`), excluded: count(t, "excluded", `${where}.totals`), notSold: count(t, "not_sold", `${where}.totals`),
    cost: moneyList(t.cost, `${where}.totals.cost`), lineCharge: moneyList(t.line_charge, `${where}.totals.line_charge`), unattached: moneyList(t.unattached_charge, `${where}.totals.unattached_charge`),
    complete: flag(t, "complete", `${where}.totals`),
  };
  need(totals.listed <= totals.count && totals.excluded <= totals.listed && totals.notSold <= totals.listed, `${where}.totals.count`);
  const items = list(o.items, `${where}.items`).map((x, i) => lineOf(x, `${where}.items[${i}]`));
  need(items.length <= 100, `${where}.items`);
  return { items, next: shaped(o, "next", cursorForm, where, true), totals };
}

function recorded(v: unknown, where: string): Recorded {
  if (v === null || v === undefined) return [];
  const o = obj(v, where);
  return Object.entries(o).map(([k, x]) => {
    need(/^[a-z_]{1,64}$/.test(k) && (typeof x === "string" ? x.length <= 512 && !/[\u0000-\u001f\u007f]/.test(x) : typeof x === "number" && Number.isSafeInteger(x)), `${where}.${k}`);
    return [k, String(x)] as [string, string];
  });
}

function evidenceOf(v: unknown, where: string): Evidence {
  const o = obj(v, where);
  const s = obj(o.source, `${where}.source`);
  return {
    ...ref(o, where), digest: shaped(o, "digest", digestForm, where), approval: shaped(o, "approval", idForm, where, true), run: text(o, "normalization_run", where),
    sourceVersion: text(o, "source_version", where), target: text(o, "target", where), mappingRevision: count(o, "mapping_revision", where), manifest: count(o, "manifest_reference", where),
    profile: text(o, "profile", where), profileRevision: text(o, "profile_revision", where), mappingDigest: shaped(o, "mapping_digest", digestForm, where, true),
    targetDigest: shaped(o, "target_digest", digestForm, where, true),
    source: { manifest: count(s, "manifest", `${where}.source`), content: shaped(s, "content_digest", digestForm, `${where}.source`, true), attribution: shaped(s, "attribution_digest", digestForm, `${where}.source`, true) },
    input: recorded(o.recorded_input, `${where}.recorded_input`), binding: recorded(o.recorded_binding, `${where}.recorded_binding`),
  };
}

function notChargedOf(v: unknown, where: string): NotCharged {
  const o = obj(v, where);
  const a = o.action === null ? null : obj(o.action, `${where}.action`);
  return {
    provider: text(o, "provider", where), account: text(o, "account", where), source: oneOf(o, "source", sources, where), binding: shaped(o, "binding", idForm, where, true),
    reason: oneOf(o, "reason", reasons, where), data: oneOf(o, "data", presence, where),
    action: a && { command: shaped(a, "command", /^[a-z_]{1,64}\.[a-z_]{1,64}$/, `${where}.action`), target: shaped(a, "target", idForm, `${where}.action`, true) },
  };
}

function boundsOf(v: unknown, where: string): Bounds {
  const o = obj(v, where);
  return {
    candidatesMax: count(o, "candidates_max", where), linesMax: count(o, "lines_max_per_candidate", where), accountsMax: count(o, "accounts_max", where), candidates: count(o, "candidates", where),
    listed: count(o, "candidates_listed", where), truncated: flag(o, "truncated", where), accountsTruncated: flag(o, "accounts_truncated", where),
    linesTruncated: list(o.lines_truncated, `${where}.lines_truncated`).map((x, i) => {
      const c = obj(x, `${where}.lines_truncated[${i}]`);
      return { candidate: shaped(c, "candidate", idForm, `${where}.lines_truncated[${i}]`), listed: count(c, "listed", `${where}.lines_truncated[${i}]`), total: count(c, "total", `${where}.lines_truncated[${i}]`) };
    }),
  };
}

export function explanationOf(body: Record<string, unknown>, period: string, contract: string): Explanation {
  need(body.schema === 1 && body.read_only === true, "envelope");
  need(body.amount_basis === "rated_candidate_total" && body.cost_rule === "candidate_input_cost", "envelope.basis");
  need(body.period === period, "period");
  const t = obj(body.top, "top");
  const top: Top = { ...rowOf(t, "top"), approval: oneOf(t, "approval_state", ["approved", "pending", "none"] as const, "top"), asOf: shaped(t, "as_of", timeForm, "top") };
  need(top.contract === contract, "top.contract");
  const withheld = body.withheld === "permission";
  need(body.withheld === undefined || withheld, "withheld");
  const detail = ["lines", "excluded", "unattached_charges", "evidence"];
  need(withheld ? detail.every((k) => body[k] === undefined) : detail.every((k) => body[k] !== undefined), "withheld.sections");
  return {
    period: shaped(body, "period", periodForm, "envelope"), cycle: shaped(body, "cycle", idForm, "envelope"), top, withheld,
    layers: list(body.layers, "layers").map((x, i) => layerOf(x, `layers[${i}]`)),
    lines: withheld ? null : linesOf(body.lines, "lines"),
    excluded: withheld ? [] : list(body.excluded, "excluded").map((x, i) => {
      const g = obj(x, `excluded[${i}]`);
      return { reason: text(g, "reason", `excluded[${i}]`), count: count(g, "count", `excluded[${i}]`), lines: list(g.lines, `excluded[${i}].lines`).map((y, j) => { const r = obj(y, `excluded[${i}].lines[${j}]`); return { ...ref(r, `excluded[${i}].lines[${j}]`), line: text(r, "line", `excluded[${i}].lines[${j}]`) }; }) };
    }),
    unattached: withheld ? [] : list(body.unattached_charges, "unattached_charges").map((x, i) => {
      const u = obj(x, `unattached_charges[${i}]`);
      const w = `unattached_charges[${i}]`;
      return { ...ref(u, w), rule: text(u, "rule", w), kind: text(u, "kind", w), line: text(u, "line", w), amount: shaped(u, "amount", decimalForm, w), currency: shaped(u, "currency", currencyForm, w) };
    }),
    notCharged: list(body.accounts_not_charged, "accounts_not_charged").map((x, i) => notChargedOf(x, `accounts_not_charged[${i}]`)),
    evidence: withheld ? [] : list(body.evidence, "evidence").map((x, i) => evidenceOf(x, `evidence[${i}]`)),
    bounds: boundsOf(body.bounds, "bounds"),
  };
}

export function explainPath(period: string, contract: string, after = ""): string {
  return `/bill-runs/${encodeURIComponent(period)}/customers/${encodeURIComponent(contract)}${after ? "?after=" + encodeURIComponent(after) : ""}`;
}

export async function loadExplanation(reader: Reader, period: string, contract: string, after = ""): Promise<Explanation> {
  return explanationOf(await reader.read(explainPath(period, contract, after)), period, contract);
}
