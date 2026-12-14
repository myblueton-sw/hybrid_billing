import type { Figures, Report, Row } from "./api";

export const body = () => ({
  schema: 1, read_only: true, amount_basis: "rated_candidate_total", cost_rule: "candidate_input_cost", by: "month", from: "2026-09", to: "2026-12", as_of: "2026-12-13T09:00:00Z",
  months: [
    { period: "2026-09", state: "no_bill_run" },
    { period: "2026-10", state: "final", customers: 2, waived_customers: 1 },
    { period: "2026-11", state: "unavailable", reason: "candidates_not_retained" },
    { period: "2026-12", state: "provisional", customers: 1, waived_customers: 1, waived_live: [{ currency: "USD", amount: "4.5" }] },
  ],
  rows: [
    {
      cursor: "AQ", basis: "final", month: "2026-10",
      figures: {
        candidates: 3,
        margin: [
          { currency: "USD", cost_basis: "billed", kind: "sale", path: "resale", charge: "15", cost: "12.005", margin: "2.995", margin_percent: "19.97" },
          { currency: "USD", cost_basis: "billed", kind: "chargeback", path: "direct", charge: "7", cost: "7", absent_reason: "not_a_sale" },
        ],
        billed: [{ currency: "KRW", total: "20250", converted: "20250", not_converted: "0" }, { currency: "USD", total: "7", converted: "0", not_converted: "7" }],
        fx: [{ source_currency: "USD", currency: "KRW", candidates: 1, snapshots: ["snap-dec"], source_total: "15", at_quoted: "20100", spread: "120", fee: "30", billed: "20250", rounding_amount: "1", rounding_fee: "0" }],
      },
    },
    {
      cursor: "Ag", basis: "provisional", month: "2026-12",
      figures: {
        candidates: 1,
        margin: [{ currency: "USD", cost_basis: "effective", kind: "sale", path: "resale", charge: "0", cost: "2", margin: "-2", percent_absent_reason: "charge_not_positive" }],
        billed: [{ currency: "EUR", absent_reason: "fx_record_inconsistent" }],
        fx: [{ source_currency: "USD", currency: "EUR", candidates: 1, snapshots: ["s1"], absent_reason: "fx_record_inconsistent" }],
      },
    },
  ],
  totals: {
    final: {
      candidates: 3,
      margin: [{ currency: "USD", cost_basis: "billed", kind: "sale", path: "resale", charge: "15", cost: "12.005", margin: "2.995", margin_percent: "19.97" }],
      billed: [{ currency: "KRW", total: "20250", converted: "20250", not_converted: "0" }], fx: [],
    },
    provisional: { candidates: 1, margin: [{ currency: "USD", cost_basis: "effective", kind: "sale", path: "resale", charge: "0", cost: "2", margin: "-2", percent_absent_reason: "charge_not_positive" }], billed: [], fx: [] },
  },
});

export const emptyFigures = (): Figures => ({ candidates: 0, margin: [], billed: [], fx: [] });

export const customerRow = (id: string, name: string, figures: Figures): Row => ({ cursor: "c-" + id, basis: "provisional", key: id, name, recorded: true, figures });

export const withRows = (report: Report, by: Report["by"], rows: Row[]): Report & { partial: boolean } => ({ ...report, by, rows, partial: false });
