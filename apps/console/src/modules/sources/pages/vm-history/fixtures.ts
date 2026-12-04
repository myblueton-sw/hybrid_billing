export const sourcesBody = {
  sources: [
    { name: "synthetic-vcenter:lab", sequence: 42, assets: 2, spans: 3, placements: 1, counters: 2, pending: 3, records: 1, statements: 0, synthetic: true },
    { name: "vcenter:prod", sequence: 7, assets: 1, spans: 1, placements: 0, counters: 0, pending: 0, records: 0, statements: 0, synthetic: false },
  ],
  billing_zone: "UTC", billing_zone_next: { zone: "Asia/Seoul", from: "2026-12-10T15:00:00Z" },
  rights: { approve_vm_history_changes: true, record_vm_billing: false }, server_revision: "r9",
};

export const checkpointsBody = {
  source: "synthetic-vcenter:lab", retention_seconds: 86400, window_lag_seconds: 3600, server_time: "2026-12-04T09:00:00Z", server_revision: "r9",
  streams: [
    { stream: "inventory", expired: 0, expired_latest: [], checkpoint: { stream: "inventory", from: "2026-12-03T00:00:00Z", to: "2026-12-04T00:00:00Z", collection: "col-1" } },
    { stream: "events", expired: 0, expired_latest: [] },
    {
      stream: "samples", expired: 2,
      expired_latest: [{ stream: "samples", from: "2026-12-01T00:00:00Z", to: "2026-12-01T01:00:00Z", collection: "col-0", expired: true }],
      checkpoint: { stream: "samples", from: "2026-12-02T00:00:00Z", to: "2026-12-02T06:00:00Z", collection: "col-1" },
      at_risk: { windows: 4, from: "2026-12-02T06:00:00Z", until: "2026-12-04T10:00:00Z" },
    },
  ],
};

export const usesBody = {
  uses: [], total: 0, after: 0, limit: 1, unreconciled_total: 3, server_revision: "r9",
  unreconciled: [
    { workspace: "w1", source: "synthetic-vcenter:lab", record: "att-1", standing: "use_pending" },
    { workspace: "w1", source: "synthetic-vcenter:lab", use: "use-2", standing: "energy_stale" },
    { workspace: "w1", source: "vcenter:prod", record: "att-9", standing: "use_pending" },
  ],
};

export const assetsBody = {
  assets: [
    { id: "vm-1", kind: "vm", created: "2026-11-01T00:00:00Z", deleted: "", revision: 2, instance_uuid: "4211-aa", origins: [{ collection: "col-1", artifact: "a", record: 1 }] },
    { id: "host-1", kind: "host", created: "2026-10-01T00:00:00Z", deleted: "2026-12-01T00:00:00Z", revision: 1 },
  ],
  more: true, sequence: 42, limit: 25, server_revision: "r9",
};

export const assetBody = {
  asset: assetsBody.assets[0], limit: 25, sequence: 42, change: 3, server_revision: "r9",
  spans: { items: [{ id: "s-1", asset: "vm-1", from: "2026-11-01T00:00:00Z", to: "", cpus: "2", memory: { value: "4", unit: "GiB" }, disk: { value: "10", unit: "GiB" }, organization: "cust-a", basis: "event" }], more: true },
  placements: { items: [{ id: "p-1", vm: "vm-1", host: "host-1", from: "2026-11-01T00:00:00Z", to: "", basis: "event" }], more: false },
  counters: { items: [], more: false },
};

export const usageBody = {
  server_revision: "r9",
  result: {
    asset: "vm-1", window_start: "2026-12-03T00:00:00Z", window_end: "2026-12-04T00:00:00Z", window: 86400,
    configuration: {
      result: "complete", covered: 86400, uncovered: 0,
      entries: [{ organization: "cust-a", seconds: 86400, cpu: { integral: "172800", not_stated_seconds: 0 }, memory: { integral: "371085174374400", not_stated_seconds: 0 }, disk: { integral: "927712935936000" } }],
      none: { organization: "", seconds: 3600, cpu: { integral: "7200" }, memory: { integral: "15461882265600" }, disk: { integral: "38654705664000" } },
    },
    energy: { result: "settled", covered: 86400, uncovered: 0, settled: 300, joules: "1234567.5", total: "", counters: [{ counter: "c-1", energy: "", seconds: 86400, joules: "1234567.5", role: "primary" }, { counter: "c-2", seconds: 0, role: "redundant" }] },
    used: [{ quantity: "cpu_used", unit: "MHz-s", result: "incomplete", reasons: ["counter_gap"], covered: 80000, uncovered: 6400, total: "" }],
  },
};

const digest = "9f2c4a1be07d55aa31c0d9e8f1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4";

export const proposalsBody = {
  proposals: [
    {
      family: "aggregate", kind: "aggregate", proposal: "agg-2026-12-02-a1b2c3", proposer: "admin-2", proposed: "2026-12-03T09:30:00Z", digest, asset: "vm-1", day: "2026-12-02",
      summary: { configuration_result: "complete", configuration_reasons: [], energy_result: "settled", energy_reasons: ["boundary_settled"], revision: 1, supersedes: "" }, stated: {},
    },
    {
      family: "aggregate", kind: "aggregate", proposal: "agg-2026-12-02-d4e5f6", proposer: "admin-1", proposed: "2026-12-03T10:00:00Z", digest: "short", asset: "host-1", day: "2026-12-02",
      summary: {}, stated: {},
    },
  ],
  total: 27, after: 0, limit: 25, server_revision: "r12",
};

export const recordsBody = {
  aggregates: [
    {
      id: "agg-2026-11-30-0a0b0c", state: "superseded", standing: "", proposer: "admin-1", approver: "admin-2", approved: "2026-12-01T08:00:00Z",
      aggregate: { asset: "vm-1", day: "2026-11-30", zone: "UTC", revision: 1, result: { configuration: { result: "complete" }, energy: { result: "incomplete" } } },
    },
    {
      id: "agg-2026-11-30-1a1b1c", state: "approved", standing: "superseded_pending", proposer: "admin-2", approver: "admin-1", approved: "2026-12-02T08:00:00Z",
      aggregate: { asset: "vm-1", day: "2026-11-30", zone: "UTC", revision: 2, supersedes: "agg-2026-11-30-0a0b0c", result: { configuration: { result: "complete" }, energy: { result: "settled" } } },
    },
    {
      id: "agg-2026-12-01-2a2b2c", state: "approved", standing: "raw_evicted", proposer: "admin-1", approver: "admin-2", approved: "0001-01-01T00:00:00Z",
      aggregate: { asset: "vm-1", day: "2026-12-01", zone: "UTC", revision: 1, result: { configuration: { result: "not_applicable" }, energy: { result: "" } } },
    },
    {
      id: "agg-2026-12-02-3a3b3c", state: "approved", standing: "", proposer: "admin-2", approver: "admin-1", approved: "2026-12-03T08:00:00Z",
      aggregate: { asset: "vm-1", day: "2026-12-02", zone: "UTC", revision: 1, result: { configuration: { result: "complete" }, energy: { result: "complete" } } },
    },
  ],
  total: 4, after: 0, limit: 25, server_revision: "r12",
};

const attributed = (id: string, day: string, extra: Record<string, unknown> = {}) => ({
  id, state: "recorded", actor: "admin-1", recorded: "2026-12-03T10:00:00Z", digest: "c0ffee00112233445566778899aabbccddeeff00112233445566778899aabbcc",
  attribution: {
    host: "host-1", day, zone: "UTC", revision: 1, aggregate: "agg-h", profile: 1, granule: 300, energy: "86400000000000", idle: "21600000000000", unattributed: "1000000",
    shares: [{ organization: "cust-a", microjoules: "43199999000000" }, { organization: "cust-b", microjoules: "21600000000000" }], use_expected: true,
  },
  ...extra,
});

export const attributionBody = {
  server_revision: "r20",
  days: [
    { day: "2026-11-29", zone: "UTC", from: "2026-11-29T00:00:00Z", to: "2026-11-30T00:00:00Z" },
    { day: "2026-11-30", zone: "UTC", from: "2026-11-30T00:00:00Z", to: "2026-12-01T00:00:00Z", blockers: ["host_incomplete", "collection_running"] },
    { day: "2026-12-01", zone: "UTC", record: attributed("attr-2026-12-01-aaaaaa", "2026-12-01") },
    { day: "2026-12-02", zone: "UTC", record: attributed("attr-2026-12-02-bbbbbb", "2026-12-02") },
    { day: "2026-12-03", zone: "Asia/Seoul", standing: "superseded_pending", blockers: ["superseded_pending"],
      frozen: attributed("attr-2026-12-03-cccccc", "2026-12-03", { standing: "superseded_pending" }) },
    { day: "2026-12-04", zone: "UTC", record: attributed("attr-2026-12-04-dddddd", "2026-12-04", { attribution: { host: "host-1", day: "2026-12-04", revision: 2, energy: "0", shares: [] } }) },
  ],
};

export const usesPageBody = {
  uses: [
    { id: "use-1", use: { source: "synthetic-vcenter:lab", host: "host-1", from: "2026-12-02T00:00:00Z", to: "2026-12-03T00:00:00Z", microjoules: "86400000000000", consumer: { kind: "vm_attribution", id: "attr-2026-12-02-bbbbbb" } },
      state: "active", actor: "admin-2", taken: "2026-12-03T11:00:00Z" },
    { id: "use-0", use: { source: "synthetic-vcenter:lab", host: "host-1", from: "2026-11-20T00:00:00Z", to: "2026-11-21T00:00:00Z", microjoules: "5", consumer: { kind: "vm_attribution", id: "attr-old" } },
      state: "released", actor: "admin-2", taken: "2026-11-22T11:00:00Z", releaser: "admin-1", released: "2026-11-23T11:00:00Z" },
  ],
  total: 2, after: 0, limit: 25, server_revision: "r20", unreconciled_total: 2,
  unreconciled: [
    { workspace: "w1", source: "synthetic-vcenter:lab", record: "attr-2026-12-01-aaaaaa", standing: "use_pending" },
    { workspace: "w1", source: "synthetic-vcenter:lab", record: "attr-2026-11-15-eeeeee", use: "use-9", standing: "energy_stale" },
  ],
};
