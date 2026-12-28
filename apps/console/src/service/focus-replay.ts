export type ReplayRow = {
  provider: string; month: string; service: string; category: string; charge: string; currency: string;
  rows: number; billed: string; effective: string; accounts: number; units: number; negatives: number;
  customer: string; contract: string; request: string;
};

export type Replay = { period: string; rows: ReplayRow[] };

const month = /^\d{4}-(?:0[1-9]|1[012])$/;
const amount = /^-?\d{1,20}(?:\.\d{1,18})?$/;
const id = /^[a-z0-9-]{1,128}$/;

function valid(row: unknown): row is ReplayRow {
  if (!row || typeof row !== "object") return false;
  const r = row as ReplayRow;
  return [r.provider, r.month, r.service, r.category, r.charge, r.currency, r.billed, r.effective, r.customer, r.contract, r.request]
    .every(v => typeof v === "string" && v.length <= 160) &&
    [r.accounts, r.units, r.negatives, r.rows].every(n => Number.isSafeInteger(n) && n >= 0 && n <= r.rows) &&
    r.rows > 0 && r.rows <= 5488359 && month.test(r.month) && amount.test(r.billed) && amount.test(r.effective) &&
    (r.currency === "USD" || r.currency === "") &&
    ((!r.customer && !r.contract && !r.request) ||
      (r.currency === "USD" && id.test(r.customer) && id.test(r.contract) && id.test(r.request)));
}

export function parseReplay(period: unknown, rows: unknown): Replay | undefined {
  if (typeof period !== "string" || !month.test(period) || !Array.isArray(rows) || rows.length > 512 ||
    !rows.every(valid) || rows.reduce((n, row) => n + row.rows, 0) !== 5488359) return;
  return { period, rows };
}
