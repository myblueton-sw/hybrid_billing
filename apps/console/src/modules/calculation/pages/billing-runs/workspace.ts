import type { Row } from "./runs-api";
import type { Summary, Inspection } from "../../../issuance/pages/invoices/api";

export function contractDocuments(period: string, row: Row, docs: readonly Summary[]) {
  return docs.filter(d => d.period === period && d.customer_id === row.customer && d.contract === row.contract);
}

export function matchingDocument(period: string, row: Row, docs: readonly Summary[]) {
  const matches = contractDocuments(period, row, docs);
  const [doc] = matches;
  if (!doc || matches.length !== 1 || !doc.candidate || row.candidates.length !== 1 || row.candidates[0].id !== doc.candidate) return;
  return doc;
}

export function matchesInspection(doc: Summary, detail: Inspection) {
  return detail.draft === doc.draft && detail.digest === doc.digest && detail.customer_id === doc.customer_id &&
    detail.period === doc.period && detail.currency === doc.currency && detail.scale === doc.scale && detail.total === doc.total;
}
