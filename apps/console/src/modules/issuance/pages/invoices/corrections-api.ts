import { AdminError } from "../../../../service/admin";
import type { Reader } from "../../../calculation/pages/billing-runs/runs-api";

export const correctionKinds = ["credit", "reissue"] as const;
export const correctionStates = ["requested", "applied", "withdrawn"] as const;
export const correctionReasons = ["late_source", "retroactive_change", "quantity_error", "price_error", "other"] as const;

export type CorrectionKind = (typeof correctionKinds)[number];
export type CorrectionState = (typeof correctionStates)[number];
export type CorrectionReason = (typeof correctionReasons)[number];

export type CreditLine = Readonly<{ line: number; amount: string; tax: boolean }>;
export type CreditNote = Readonly<{ id: string; total: string; dated: string; lines: readonly CreditLine[] }>;

export type Correction = Readonly<{
  id: string;
  kind: CorrectionKind;
  state: CorrectionState;
  original: string;
  contract: string;
  customer: string;
  period: string;
  currency: string;
  reason: string;
  evidence: string;
  difference: string;
  target: string;
  lines: readonly CreditLine[];
  credit_note: CreditNote | null;
  replacement: Readonly<{ draft: string; total: string }> | null;
  requester: string;
  requested_at: string;
  approver: string;
  approved_at: string;
  withdrawn_at: string;
  digest: string;
}>;

export type ChainDocument = Readonly<{ draft: string; total: string; credited: string; effective: string; replaced_by: string }>;
export type Chain = Readonly<{ root: string; head: string; currency: string; documents: readonly ChainDocument[]; open: string }>;
export type Totals = Readonly<{ currency: string; invoiced: string; reissued: string; credited: string; net: string }>;

export type CorrectionList = Readonly<{
  corrections: readonly Correction[];
  chains: readonly Chain[];
  totals: readonly Totals[];
  suggested: readonly string[];
  unlinked: readonly string[];
  partial: boolean;
  next: string;
}>;

export class CorrectionShape extends Error {
  constructor() {
    super("invalid_correction_response");
  }
}

const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const decimalForm = /^-?\d+(\.\d+)?$/;
const currencyForm = /^[A-Z]{3}$/;
const stampForm = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/;
const dateForm = /^\d{4}-\d{2}-\d{2}$/;

export const maxCorrectionPages = 5;

const bad = (): never => {
  throw new CorrectionShape();
};

type Raw = Record<string, unknown>;

const record = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : bad());
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : bad());
const keys = (r: Raw, wanted: readonly string[]) => {
  for (const k of Object.keys(r)) if (!wanted.includes(k)) bad();
  for (const k of wanted) if (!(k in r)) bad();
  return r;
};
const id = (v: unknown): string => (typeof v === "string" && idForm.test(v) ? v : bad());
const optionalId = (v: unknown): string => (v === "" ? "" : id(v));
const decimal = (v: unknown): string => (typeof v === "string" && decimalForm.test(v) ? v : bad());
const stamp = (v: unknown, optional: boolean): string => (typeof v === "string" && (stampForm.test(v) || (optional && v === "")) ? v : bad());
const choice = <T extends string>(v: unknown, values: readonly T[]): T => (typeof v === "string" && (values as readonly string[]).includes(v) ? (v as T) : bad());
const currency = (v: unknown): string => (typeof v === "string" && currencyForm.test(v) ? v : bad());

function creditLine(v: unknown): CreditLine {
  const r = record(v);
  for (const k of Object.keys(r)) if (!["line", "amount", "tax"].includes(k)) bad();
  if (!Number.isSafeInteger(r.line) || (r.line as number) < 0 || (r.tax !== undefined && typeof r.tax !== "boolean")) bad();
  return { line: r.line as number, amount: decimal(r.amount), tax: r.tax === true };
}

function correction(v: unknown): Correction {
  const r = keys(record(v), ["id", "kind", "state", "original", "contract", "customer", "period", "currency", "reason", "evidence", "difference", "target", "lines", "credit_note", "replacement",
    "requester", "requested_at", "approver", "approved_at", "withdrawn_at", "digest"]);
  let note: CreditNote | null = null;
  if (r.credit_note !== null) {
    const c = keys(record(r.credit_note), ["id", "total", "dated", "lines"]);
    if (typeof c.dated !== "string" || !dateForm.test(c.dated)) bad();
    note = { id: id(c.id), total: decimal(c.total), dated: c.dated as string, lines: list(c.lines).map(creditLine) };
  }
  let replacement: Correction["replacement"] = null;
  if (r.replacement !== null) {
    const p = keys(record(r.replacement), ["draft", "total"]);
    replacement = { draft: id(p.draft), total: decimal(p.total) };
  }
  if (typeof r.period !== "string" || !periodForm.test(r.period)) bad();
  const kind = choice(r.kind, correctionKinds);
  const state = choice(r.state, correctionStates);
  if ((kind === "reissue") !== (replacement !== null) || (state !== "applied" && note !== null)) bad();
  return {
    id: id(r.id), kind, state, original: id(r.original), contract: id(r.contract), customer: id(r.customer), period: r.period as string, currency: currency(r.currency),
    reason: id(r.reason), evidence: id(r.evidence), difference: decimal(r.difference), target: decimal(r.target), lines: list(r.lines).map(creditLine), credit_note: note, replacement,
    requester: id(r.requester), requested_at: stamp(r.requested_at, false), approver: optionalId(r.approver), approved_at: stamp(r.approved_at, true), withdrawn_at: stamp(r.withdrawn_at, true),
    digest: typeof r.digest === "string" && /^[0-9a-f]{64}$/.test(r.digest) ? r.digest : bad(),
  };
}

function chain(v: unknown): Chain {
  const r = keys(record(v), ["root", "head", "currency", "documents", "open"]);
  const documents = list(r.documents).map((d) => {
    const x = keys(record(d), ["draft", "total", "credited", "effective", "replaced_by"]);
    return { draft: id(x.draft), total: decimal(x.total), credited: decimal(x.credited), effective: decimal(x.effective), replaced_by: optionalId(x.replaced_by) };
  });
  if (documents.length === 0 || documents[0].draft !== r.root || documents[documents.length - 1].draft !== r.head) bad();
  return { root: id(r.root), head: id(r.head), currency: currency(r.currency), documents, open: optionalId(r.open) };
}

export function parseCorrectionList(raw: unknown): CorrectionList {
  const r = keys(record(raw), ["corrections", "chains", "totals", "suggested", "unlinked", "partial", "next"]);
  if (typeof r.partial !== "boolean" || typeof r.next !== "string" || (r.next !== "" && !idForm.test(r.next))) bad();
  return {
    corrections: list(r.corrections).map(correction),
    chains: list(r.chains).map(chain),
    totals: list(r.totals).map((t) => {
      const x = keys(record(t), ["currency", "invoiced", "reissued", "credited", "net"]);
      return { currency: currency(x.currency), invoiced: decimal(x.invoiced), reissued: decimal(x.reissued), credited: decimal(x.credited), net: decimal(x.net) };
    }),
    suggested: list(r.suggested).map(id),
    unlinked: list(r.unlinked).map(id),
    partial: r.partial as boolean,
    next: r.next as string,
  };
}

export type CorrectionRead =
  | { kind: "loaded"; list: CorrectionList; more: boolean }
  | { kind: "denied" }
  | { kind: "failed"; code: string };

const empty: CorrectionList = { corrections: [], chains: [], totals: [], suggested: [], unlinked: [], partial: false, next: "" };

export async function loadCorrections(reader: Reader, filter: { period: string } | { original: string }): Promise<CorrectionRead> {
  const query = "period" in filter ? `period=${encodeURIComponent(filter.period)}` : `original=${encodeURIComponent(filter.original)}`;
  try {
    const first = parseCorrectionList(await reader.read(`/corrections?${query}`));
    const rows = [...first.corrections];
    let next = first.next;
    let pages = 1;
    while (next && pages < maxCorrectionPages) {
      const page = parseCorrectionList(await reader.read(`/corrections?${query}&after=${encodeURIComponent(next)}`));
      rows.push(...page.corrections);
      next = page.next;
      pages++;
    }
    return { kind: "loaded", list: { ...first, corrections: rows, next }, more: !!next };
  } catch (error) {
    if (error instanceof AdminError) {
      if (error.code === "unsupported_command") return "original" in filter ? { kind: "loaded", list: empty, more: false } : { kind: "failed", code: "period_unknown" };
      if (error.failure === "unauthenticated" || error.code === "permission_denied" || error.failure === "denied") return { kind: "denied" };
      return { kind: "failed", code: [error.code || error.failure, error.request].filter(Boolean).join(" ") };
    }
    if (error instanceof CorrectionShape) return { kind: "failed", code: error.message };
    return { kind: "failed", code: "unavailable" };
  }
}


export const loadSectionReads = (reader: Reader, draft: string, period: string) => Promise.all([loadCorrections(reader, { original: draft }), loadCorrections(reader, { period })]);
