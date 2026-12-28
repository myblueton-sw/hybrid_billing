import { sum } from "./packet";
import { bytes, decimal, digest, exact, fail, freeze, id, json, object, permission, timestamp, type ChargeLine, type ContextHeader, type FXHeader, type FXRate, type DocumentRow, type FormContext, type HistoryKind, type HistoryRow, type Permission, type PreparationRow, type ReadEnvelope, type RequestIdentity } from "./contract";

export function headerOf(raw: unknown, workspace: string): ContextHeader {
  const v = json(raw);
  const adjusted = object(v) && Object.hasOwn(v,"adjustment_id");
  exact(v, [...headerKeys,...(adjusted?["rated_total","adjustment_id","adjustment_subject"]:[]), ...(object(v) && Object.hasOwn(v, "fx") ? ["fx"] : [])]);
  if (adjusted && (!id(v.adjustment_id) || !digest(v.adjustment_subject) || !decimal(v.rated_total,4,true))) return fail();
  if (!id(v.candidate) || !digest(v.candidate_digest) || v.profile !== "synthetic_individual_net_v1" || typeof v.currency !== "string" || !/^[A-Z]{3}$/.test(v.currency) || !decimal(v.total, 4, true) || !id(v.customer) || typeof v.period !== "string" || !/^(?!0000)\d{4}-(?:0[1-9]|1[0-2])$/.test(v.period)) return fail();
  exact(v.organization, ["WorkspaceID", "IssuerLegalEntityID", "BuyerLegalEntityID", "PayerID", "Currency", "Path"]);
  const o = v.organization;
  if (o.WorkspaceID !== workspace || ![o.WorkspaceID, o.IssuerLegalEntityID, o.BuyerLegalEntityID, o.PayerID].every(id) || o.Currency !== v.currency || o.Path !== "external_invoice") return fail();
  exact(v.erp, ["connection", "product", "tax_code", "scale"]);
  if (![v.erp.connection, v.erp.product, v.erp.tax_code].every(id) || !Number.isInteger(v.erp.scale) || Number(v.erp.scale) < 0 || Number(v.erp.scale) > 4 || !decimal(v.total, Number(v.erp.scale), true)) return fail();
  if (Object.hasOwn(v, "fx")) fxOf(v.fx, String(v.currency), String(adjusted?v.rated_total:v.total));
  return freeze(v) as ContextHeader;
}
const headerKeys = ["candidate", "candidate_digest", "profile", "currency", "total", "customer", "period", "organization", "erp"];
const fxKeys = ["snapshot", "snapshot_digest", "content_digest", "use", "source_currency", "source_total", "amounts", "amount_once", "amount_difference", "fees", "fee_once", "fee_difference", "total"];
export const exactAmount = (v: unknown): v is string => typeof v === "string" && v.length <= 64 && /^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$/.test(v) && v !== "-0";
const rateKeys = ["level", "policy", "version", "method", "date", "date_used", "month", "quoted_rate", "unit", "sales_rate", "fee", "quantum", "amount_mode"];
const text = (v: unknown) => typeof v === "string" && v.length <= 128;
export function rateOf(v: unknown): FXRate {
  exact(v, rateKeys);
  if (!id(v.policy) || !Number.isInteger(v.version) || Number(v.version) < 1 || !Number.isInteger(v.unit) || Number(v.unit) < 1 || !exactAmount(v.quoted_rate) || !exactAmount(v.sales_rate)) return fail();
  if (!["level", "method", "date", "date_used", "month", "fee", "quantum", "amount_mode"].every(k => text(v[k]))) return fail();
  return v as FXRate;
}
export function fxOf(v: unknown, currency: string, total: string): FXHeader {
  exact(v, object(v) && Object.hasOwn(v, "rate") ? [...fxKeys, "rate"] : fxKeys);
  if (Object.hasOwn(v, "rate")) rateOf(v.rate);
  if (!id(v.snapshot) || !digest(v.snapshot_digest) || !digest(v.content_digest) || !["billing", "correction"].includes(String(v.use)) || typeof v.source_currency !== "string" || !/^[A-Z]{3}$/.test(v.source_currency) || v.source_currency === currency || v.total !== total) return fail();
  if (!["source_total", "amounts", "amount_once", "amount_difference", "fees", "fee_once", "fee_difference"].every(k => exactAmount(v[k]))) return fail();
  return v as FXHeader;
}
const lineKeys = ["line", "rule", "kind", "amount"], convertedKeys = ["source_amount", "converted_amount", "fee"];
export function lineOf(raw: unknown, scale: number, converted = false): ChargeLine {
  const v = json(raw); exact(v, converted ? [...lineKeys, ...convertedKeys] : lineKeys);
  if (!id(v.line) || !id(v.rule) || v.kind !== "rated" || !decimal(v.amount, scale, true)) return fail();
  if (converted && !convertedKeys.every(k => exactAmount(v[k]))) return fail();
  return freeze(v) as ChargeLine;
}
export function historyRowOf(raw: unknown, kind: HistoryKind): HistoryRow {
  const v = json(raw);
  if (kind === "documents") {
    exact(v, ["document", "digest", "recorded_state", "proposed_by", "proposed_at"]);
    if (!id(v.document) || !digest(v.digest) || !["pending", "confirmed", "revoked"].includes(String(v.recorded_state)) || !id(v.proposed_by) || !timestamp(v.proposed_at)) return fail();
    return freeze(v) as DocumentRow;
  }
  exact(v, ["preparation", "document", "document_digest", "actor", "recorded_receipt"]);
  if (!id(v.preparation) || !id(v.document) || !digest(v.document_digest) || !id(v.actor) || v.recorded_receipt !== "" && !digest(v.recorded_receipt)) return fail();
  return freeze(v) as PreparationRow;
}
export function pageRows(f: Readonly<Record<string, string>>, fixed: string[]): string[] {
  const keys = Object.keys(f).filter(k => !fixed.includes(k)).sort();
  if (keys.length > 10 || keys.some((k, i) => k !== `row_${String(i).padStart(2, "0")}`) || fixed.some(k => !Object.hasOwn(f, k)) || Object.values(f).some(v => typeof v !== "string" || bytes(v) > 4096)) return fail();
  return keys.map(k => f[k]);
}
export type ReadCommand = (command: string, target: string, fields: Record<string, string>) => Promise<ReadEnvelope>;
function pageIdentity(p: ReadEnvelope, scope: RequestIdentity, snapshot: string) {
  const f = p.fields;
  if (f.mode !== "synthetic" || f.request !== scope.request || f.request_digest !== scope.digest || f.snapshot !== p.revision || snapshot && snapshot !== p.revision || f.next !== "" && !id(f.next)) fail();
}
export async function loadContext(read: ReadCommand, scope: RequestIdentity): Promise<FormContext> {
  if (!id(scope.request) || !digest(scope.digest) || !id(scope.workspace)) return fail();
  let after = "", snapshot = "", headerText = "", permissionText = "";
  let header: ContextHeader | undefined, proposal: Permission | undefined;
  const lines: ChargeLine[] = [], cursors = new Set<string>();
  for (let page = 0; page < 10; page++) {
    const p = await read("document_evidence.context", scope.request, { digest: scope.digest, ...(after ? { after, snapshot } : {}) });
    pageIdentity(p, scope, snapshot);
    const f = p.fields;
    if (snapshot && (headerText !== f.header || permissionText !== f.proposal_permission)) return fail();
    snapshot = p.revision; headerText = f.header; permissionText = f.proposal_permission;
    header = headerOf(f.header, scope.workspace); proposal = permission(json(f.proposal_permission));
    const rows = pageRows(f, ["mode", "request", "request_digest", "snapshot", "next", "header", "proposal_permission"]).map(raw => lineOf(raw, header!.erp.scale, !!header!.fx));
    for (const row of rows) { if (lines.length && row.line <= lines[lines.length - 1].line) return fail(); lines.push(row); }
    if (!f.next) {
      if (!lines.length || lines.length > 100 || sum(lines.map(l => l.amount)) !== header.total) return fail();
      return freeze({ request: scope.request, digest: scope.digest, revision: snapshot, header, permission: proposal, lines }) as FormContext;
    }
    if (rows.length !== 10 || f.next !== rows[rows.length - 1].line || cursors.has(f.next)) return fail();
    cursors.add(f.next); after = f.next;
  }
  return fail();
}
export async function loadHistory(read: ReadCommand, scope: RequestIdentity, kind: HistoryKind): Promise<Readonly<{ revision: string; rows: readonly HistoryRow[] }>> {
  if (!id(scope.request) || !digest(scope.digest) || !id(scope.workspace)) return fail();
  let after = "", snapshot = "";
  const rows: HistoryRow[] = [], cursors = new Set<string>();
  const key = (row: HistoryRow) => "preparation" in row ? row.preparation : row.document;
  for (let page = 0; page < 10; page++) {
    const p = await read("document_evidence.history", scope.request, { digest: scope.digest, kind, ...(after ? { after, snapshot } : {}) });
    pageIdentity(p, scope, snapshot);
    if (p.fields.kind !== kind || p.fields.current_eligibility !== "unchecked") return fail();
    snapshot = p.revision;
    const batch = pageRows(p.fields, ["mode", "request", "request_digest", "kind", "snapshot", "next", "current_eligibility"]).map(v => historyRowOf(v, kind));
    for (const row of batch) { if (rows.length && key(row) <= key(rows[rows.length - 1])) return fail(); rows.push(row); }
    if (!p.fields.next) return freeze({ revision: snapshot, rows });
    if (batch.length !== 10 || p.fields.next !== key(batch[batch.length - 1]) || cursors.has(p.fields.next)) return fail();
    cursors.add(p.fields.next); after = p.fields.next;
  }
  return fail();
}
