export const liveBody = {
  run: "sample-recon-ready", evicted: false, basis: "provider_document", issuer: "sample-provider-01", account: "sample-acct-01", document: "SYN-RECON-READY", revision: 1,
  currency: "USD", total: "16.50", state: "closed", superseded: false, internal: "15", internal_posted: true, explained: "1.50", residual: "0", void_reason: "", profile: 1,
  lines: 1, opened: "2026-11-16T09:00:00Z", changed: "2026-11-16T09:00:00Z", line_standing: "lines_current", server_revision: "r42",
  readiness: { verdict: "ready", reasons: [], cost: "determined", notes: [] },
  recorded: { verdict: "explained", reconciled: true, unchecked: 0 },
  categories: [{ category: "tax", amount: "1.50", lines: 1 }],
  document_link: { period: "2026-10", manifest: 2, artifact: "sample-recon-doc-ready", content: "abc", extracted: false, lines: 2 },
  counted_link: { runs: ["sample-normalized-charge"], rows: 2, digest: "d1" },
  billing_link: null, pending_void: null, pool_balance: null,
  refusals: { void: [], correction: [] },
};

export const withReadiness = (readiness: Record<string, unknown>, extra: Record<string, unknown> = {}) => ({ ...liveBody, readiness: { reasons: [], notes: [], ...readiness }, ...extra });

export const readyCostUndetermined = withReadiness({ verdict: "ready", cost: "undetermined" }, { basis: "independent_price" });

export const tombstoneBody = {
  run: "sample-recon-gone", evicted: true, server_revision: "r42",
  tombstone: {
    print: "p", basis: "provider_document", issuer: "sample-provider-01", account: "sample-acct-01", document: "SYN-RECON-GONE", revision: 1, currency: "USD", customer: "", period: "2026-10",
    profile: 1, state: "voided", was_closed: true, verdict_as_recorded: "explained", void_reason: "operator", corrected: false, superseded: false, total: "15", internal: "15",
    explained: "0", residual: "0", parts: 1, lines: 0, unchecked_as_recorded: 0, closes: 1, reconciled_as_recorded: false, counted: true, rows: 2, digest: "dg", artifact: "a",
    content: "c", sealed: false, opened: "2026-11-16T09:00:00Z", changed: "2026-11-16T09:00:00Z", evicted_at: "2046-11-16T09:00:00Z",
  },
};

export const listBody = {
  runs: [
    { run: "sample-recon-ready", evicted: false, basis: "provider_document", issuer: "sample-provider-01", account: "sample-acct-01", document: "SYN-RECON-READY", revision: 1, currency: "USD",
      state: "closed", verdict_as_recorded: "explained", superseded: false, opened: "2026-11-16T09:00:00Z", changed: "2026-11-16T09:00:00Z" },
    { run: "sample-recon-gone", evicted: true, basis: "provider_document", issuer: "sample-provider-01", account: "sample-acct-01", document: "SYN-RECON-GONE", revision: 1, currency: "USD",
      state: "voided", verdict_as_recorded: "explained", superseded: false, opened: "2026-11-16T09:00:00Z", changed: "2026-11-16T09:00:00Z" },
  ],
  total: 2, after: 0, limit: 25, server_revision: "r42", rights: { run: true, explain: false, approve: true },
};
