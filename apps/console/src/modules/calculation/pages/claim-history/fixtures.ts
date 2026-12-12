import type { ContractsPage, ContractsQuery } from "../../../../service/contracts";
import type { Reader } from "./api";

export const contractBody = {
  schema: 1,
  read_only: true,
  contract: "sample-contract-01",
  revisions: [
    {
      number: 1, from: "2026-01-01", to: "2028-01-01", effective_to: "2028-01-01", path: "resale", state: "approved", author: "sample-admin", approver: "sample-admin-2",
      digest: "0185397db7abe734a527377f8b6aee803f4fa239725c55c8e8f1b177d3be7caa", written_at: "2026-12-12T12:15:57.589646292Z", approved_at: "2026-12-12T12:15:57.604210959Z",
      components: [
        { id: "cloud-usage", kind: "csp_usage", billable: true, route: "platform", instances: ["main"], billing: "platform" },
        { id: "managed-service", kind: "msp_service", billable: false, route: "platform", instances: ["main"], billing: "not_billable" },
        { id: "support-plus", kind: "msp_service", billable: false, route: "platform", instances: ["main"], billing: "not_billable" },
      ],
    },
  ],
};

export const application = (id: string, over: Record<string, unknown> = {}, outer: Record<string, unknown> = {}) => ({
  application: {
    id, scope: { contract: "sample-contract-01", component: "cloud-usage", instance: "main" }, start: "2026-11-01", end: "2026-12-01", mode: "source", source: "prepay-1",
    cap_amount: "500", quantity: "10", amount: "123.456", currency: "USD", calculation: "focus-2026-11-candidate", ...over,
  },
  state: "confirmed", reversed_quantity: "0", reversed_amount: "0", confirmed_by: "sample-admin", confirmed_at: "2026-12-01T00:00:00Z",
  digest: "aa".repeat(32), ...outer,
});

export const contracts = (rows: { id: string; name: string; buyer: string }[], next = ""): ContractsPage => ({
  revision: "r1", on: "2026-12-12", today: "2026-12-12", impact: {} as ContractsPage["impact"],
  contracts: rows.map((r) => ({ ...r, profile: "", profile_name: "", payer: r.buyer, issuer: "sample-le-seller", path: "external_invoice", currency: "USD", timezone: "UTC", cycle: "monthly", state: "active" } as ContractsPage["contracts"][number])),
  next, count: null, buyers: null, scan_stopped: false, scan_budget: 1000,
});

const missing = () => Object.assign(new Error("unavailable"), { failure: "unavailable", code: "unsupported_command" });

export function fakeReader(routes: Record<string, unknown>, list: ContractsPage, calls: string[] = []): Reader {
  return {
    async read(path) {
      calls.push(path);
      if (!(path in routes)) throw missing();
      const v = routes[path];
      if (v instanceof Error) throw v;
      return structuredClone(v) as Record<string, unknown>;
    },
    async contracts(_q: ContractsQuery) {
      return list;
    },
    async parties() {
      return [{ id: "sample-le-north", name: "North Trading (sample)" }];
    },
  };
}
