import type { ExportDetail, ExportList, ExportRow, ReadyRow } from "./api";

const digest = (c: string) => c.repeat(64);

export function exportRow(over: Partial<ExportRow> = {}): ExportRow {
  const id = over.export ?? "xp-" + "a".repeat(40);
  return {
    export: id, document: "issue-draft", document_digest: digest("b"), customer: "sample-le-north", contract: "sample-contract-01", period: "2026-11", currency: "USD", scale: 2,
    net: "15.00", tax: "1.00", total: "16.00", rows: 2, kind: "settlement", state: "awaiting_confirmation", generated_by: "sample-admin", generated_at: "2026-11-20T09:00:00Z",
    confirmed_by: null, confirmed_at: null, data_digest: digest("c"),
    files: [
      { name: id + ".xlsx", media: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", bytes: 5120, sha256: digest("1") },
      { name: id + ".detail.csv", media: "text/csv; charset=utf-8", bytes: 320, sha256: digest("2") },
      { name: id + ".machine.csv", media: "text/csv; charset=utf-8", bytes: 300, sha256: digest("3") },
    ],
    document_state: "issued", orphaned: false, ...over,
  };
}

export const readyRow = (over: Partial<ReadyRow> = {}): ReadyRow => ({
  document: "issue-draft-02", document_digest: digest("d"), customer: "sample-le-south", contract: "sample-contract-02", currency: "EUR", total: "1234.56", ...over,
});

export function exportList(over: Partial<ExportList> = {}): ExportList {
  return {
    period: "2026-11",
    exports: [
      exportRow(),
      exportRow({ export: "xp-" + "e".repeat(40), document: "issue-draft-03", customer: "sample-le-east", state: "confirmed", confirmed_by: "sample-admin-2", confirmed_at: "2026-11-21T10:00:00Z", document_state: "not_current" }),
      exportRow({ export: "xp-" + "f".repeat(40), document: "issue-draft-04", customer: "sample-le-west", document_state: "unavailable", orphaned: true }),
    ],
    next: "", ready_state: "available", ready: [readyRow()], ...over,
  };
}

export function exportDetail(over: Partial<ExportDetail> = {}): ExportDetail {
  return {
    ...exportRow(),
    lines: [
      { row: "row-0", source: "src-0", product: "compute", tax_code: "VAT", quantity: "1.00", net: "10.25", tax: "0.25" },
      { row: "row-1", source: "src-1", product: "storage", tax_code: "VAT", quantity: "2.00", net: "4.75", tax: "0.75" },
    ],
    tax_totals: [{ tax_code: "VAT", net: "15.00", tax: "1.00" }],
    format: { Encoding: "UTF-8" }, generator: "hb-xlsx-1", schema: "settlement-1", profile: "hb-export", profile_revision: "1", inputs_digest: digest("9"), ...over,
  };
}
