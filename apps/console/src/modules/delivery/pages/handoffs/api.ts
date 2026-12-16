import { AdminError } from "../../../../service/admin";
import { loadRuns, Malformed, type Reader } from "../../../calculation/pages/billing-runs/runs-api";
import { problemOf as runProblemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";

export type { Problem, Reader };

export type ExportState = "awaiting_confirmation" | "confirmed";
export type DocumentState = "issued" | "not_current" | "unavailable";
export type ReadyState = "available" | "not_permitted" | "unavailable";

export type ExportFile = { name: string; media: string; bytes: number; sha256: string };

export type ExportRow = {
  export: string; document: string; document_digest: string; customer: string; contract: string; period: string; currency: string; scale: number;
  net: string; tax: string; total: string; rows: number; kind: string; state: ExportState; generated_by: string; generated_at: string;
  confirmed_by: string | null; confirmed_at: string | null; data_digest: string; files: ExportFile[]; document_state: DocumentState; orphaned: boolean;
};

export type ReadyRow = { document: string; document_digest: string; customer: string; contract: string; currency: string; total: string };

export type ExportList = { period: string; exports: ExportRow[]; next: string; ready_state: ReadyState; ready: ReadyRow[] };

export type ExportLine = { row: string; source: string; product: string; tax_code: string; quantity: string; net: string; tax: string };
export type TaxTotal = { tax_code: string; net: string; tax: string };

export type ExportDetail = ExportRow & {
  lines: ExportLine[]; tax_totals: TaxTotal[]; format: Record<string, unknown>; generator: string; schema: string; profile: string; profile_revision: string; inputs_digest: string;
};

const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const decimalForm = /^-?\d+(\.\d+)?$/;
const digestForm = /^[0-9a-f]{64}$/;
export const validId = (v: string) => idForm.test(v);
export const validPeriod = (v: string) => periodForm.test(v);
export const maxPages = 5;

const need = (ok: boolean, where: string) => {
  if (!ok) throw new Malformed(where);
};
const obj = (v: unknown, where: string): Record<string, unknown> => {
  need(!!v && typeof v === "object" && !Array.isArray(v), where);
  return v as Record<string, unknown>;
};
const text = (v: unknown, where: string, form?: RegExp): string => {
  need(typeof v === "string" && (!form || form.test(v)), where);
  return v as string;
};
const money = (v: unknown, where: string) => text(v, where, decimalForm);
const list = (v: unknown, where: string): unknown[] => {
  need(Array.isArray(v), where);
  return v as unknown[];
};
const oneOf = <T extends string>(v: unknown, values: readonly T[], where: string): T => {
  need(typeof v === "string" && (values as readonly string[]).includes(v), where);
  return v as T;
};
const count = (v: unknown, where: string) => {
  need(typeof v === "number" && Number.isInteger(v) && v >= 0, where);
  return v as number;
};
const maybe = (v: unknown, where: string) => (v === null ? null : text(v, where));

function fileOf(v: unknown, where: string): ExportFile {
  const o = obj(v, where);
  return { name: text(o.name, where + ".name"), media: text(o.media, where + ".media"), bytes: count(o.bytes, where + ".bytes"), sha256: text(o.sha256, where + ".sha256", digestForm) };
}

export function exportRowOf(v: unknown, where: string): ExportRow {
  const o = obj(v, where);
  const at = (k: string) => where + "." + k;
  const row: ExportRow = {
    export: text(o.export, at("export"), idForm), document: text(o.document, at("document"), idForm), document_digest: text(o.document_digest, at("document_digest"), digestForm),
    customer: text(o.customer, at("customer")), contract: text(o.contract, at("contract")), period: text(o.period, at("period"), periodForm), currency: text(o.currency, at("currency")),
    scale: count(o.scale, at("scale")), net: money(o.net, at("net")), tax: money(o.tax, at("tax")), total: money(o.total, at("total")), rows: count(o.rows, at("rows")),
    kind: text(o.kind, at("kind")), state: oneOf(o.state, ["awaiting_confirmation", "confirmed"] as const, at("state")), generated_by: text(o.generated_by, at("generated_by")),
    generated_at: text(o.generated_at, at("generated_at")), confirmed_by: maybe(o.confirmed_by, at("confirmed_by")), confirmed_at: maybe(o.confirmed_at, at("confirmed_at")),
    data_digest: text(o.data_digest, at("data_digest"), digestForm), files: list(o.files, at("files")).map((f, i) => fileOf(f, `${at("files")}[${i}]`)),
    document_state: oneOf(o.document_state, ["issued", "not_current", "unavailable"] as const, at("document_state")), orphaned: o.orphaned === true,
  };
  need((row.state === "confirmed") === (row.confirmed_by !== null), at("confirmed_by"));
  return row;
}

function readyOf(v: unknown, where: string): ReadyRow {
  const o = obj(v, where);
  return {
    document: text(o.document, where + ".document", idForm), document_digest: text(o.document_digest, where + ".document_digest", digestForm), customer: text(o.customer, where + ".customer"),
    contract: text(o.contract, where + ".contract"), currency: text(o.currency, where + ".currency"), total: money(o.total, where + ".total"),
  };
}

export function exportListOf(body: Record<string, unknown>, period: string): ExportList {
  need(body.period === period, "period");
  const exports = list(body.exports, "exports").map((x, i) => exportRowOf(x, `exports[${i}]`));
  need(new Set(exports.map((r) => r.export)).size === exports.length, "exports.export");
  const next = body.next === null || body.next === undefined ? "" : text(body.next, "next", idForm);
  return { period, exports, next, ready_state: oneOf(body.ready_state, ["available", "not_permitted", "unavailable"] as const, "ready_state"), ready: list(body.ready, "ready").map((x, i) => readyOf(x, `ready[${i}]`)) };
}

export function exportDetailOf(body: Record<string, unknown>, id: string): ExportDetail {
  const o = obj(body.export, "export");
  const row = exportRowOf(o, "export");
  need(row.export === id, "export.export");
  return {
    ...row,
    lines: list(o.lines, "lines").map((x, i) => {
      const l = obj(x, `lines[${i}]`);
      return { row: text(l.row, "row"), source: text(l.source, "source"), product: text(l.product, "product"), tax_code: text(l.tax_code, "tax_code"), quantity: money(l.quantity, "quantity"), net: money(l.net, "net"), tax: money(l.tax, "tax") };
    }),
    tax_totals: list(o.tax_totals, "tax_totals").map((x, i) => {
      const t = obj(x, `tax_totals[${i}]`);
      return { tax_code: text(t.tax_code, "tax_code"), net: money(t.net, "net"), tax: money(t.tax, "tax") };
    }),
    format: obj(o.format, "format"), generator: text(o.generator, "generator"), schema: text(o.schema, "schema"), profile: text(o.profile, "profile"),
    profile_revision: text(o.profile_revision, "profile_revision"), inputs_digest: text(o.inputs_digest, "inputs_digest", digestForm),
  };
}

export async function loadPeriods(reader: Reader): Promise<string[]> {
  const page = await loadRuns(reader);
  return page.runs.map((r) => r.period).sort((a, b) => (a < b ? 1 : a > b ? -1 : 0));
}

export async function loadExports(reader: Reader, period: string, customer: string): Promise<ExportList> {
  const query = (after: string) => {
    const q = new URLSearchParams({ period });
    if (customer) q.set("customer", customer);
    if (after) q.set("after", after);
    return "/exports?" + q.toString();
  };
  const first = exportListOf(await reader.read(query("")), period);
  const exports = [...first.exports];
  let next = first.next;
  let pages = 1;
  while (next && pages < maxPages) {
    const page = exportListOf(await reader.read(query(next)), period);
    exports.push(...page.exports);
    next = page.next;
    pages++;
  }
  return { ...first, exports, next };
}

export async function loadExport(reader: Reader, id: string): Promise<ExportDetail> {
  return exportDetailOf(await reader.read("/exports/" + encodeURIComponent(id)), id);
}

export function problemOf(error: unknown): Problem {
  return runProblemOf(error);
}

export type Digest = (data: ArrayBuffer) => Promise<string>;

export const sha256: Digest = async (data) => Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", data)), (b) => b.toString(16).padStart(2, "0")).join("");

export class DownloadMismatch extends Error {
  constructor() {
    super("digest_mismatch");
  }
}

export async function downloadFile(csrf: string, id: string, name: string, f: typeof fetch = fetch.bind(globalThis), digest: Digest = sha256): Promise<{ blob: Blob; digest: string }> {
  let r: Response;
  try {
    r = await f(`/api/v1/exports/${encodeURIComponent(id)}/files/${encodeURIComponent(name)}`, { method: "GET", credentials: "same-origin", cache: "no-store", headers: { "X-CSRF-Token": csrf } });
  } catch {
    throw new AdminError("unavailable");
  }
  if (!r.ok) {
    const body = await r.json().then((b: unknown) => (b && typeof b === "object" ? (b as Record<string, unknown>) : {}), () => ({}) as Record<string, unknown>);
    const code = typeof body.code === "string" ? body.code : "";
    const fields = Array.isArray(body.fields) ? body.fields.filter((x): x is string => typeof x === "string") : [];
    const failure = r.status === 401 ? "unauthenticated" : r.status === 403 ? "denied" : r.status === 404 ? "stage" : r.status === 422 ? "refused" : "unavailable";
    throw new AdminError(failure, fields, 0, "", code);
  }
  const want = r.headers.get("X-Content-SHA256") ?? "";
  const blob = await r.blob();
  const got = await digest(await blob.arrayBuffer());
  if (!digestForm.test(want) || got !== want) throw new DownloadMismatch();
  return { blob, digest: got };
}
