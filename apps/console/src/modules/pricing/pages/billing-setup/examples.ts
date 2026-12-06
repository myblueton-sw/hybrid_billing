import type { Kind } from "./api";

const rule = (id: string, level: string) => ({ ID: id, Level: level, Key: "", Type: "pass_through", Rate: "", Margin: "", Price: { Amount: "", Per: 0 }, Included: "", Tiers: [], Amount: "", Discounts: [], Minimum: "", Maximum: "" });
const profile = { ID: "synthetic-charge", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 60 };
const limits = { Rules: 20, Tiers: 20, Discounts: 20, Lines: 1000, Intermediate: 60 };
const policy = (id: string, r: ReturnType<typeof rule>) => ({ ID: id, Version: "1", Currency: "USD", CostBasis: "billed", Quantum: "0.01", Mode: "half_even", Path: "resale", Eligible: ["csp_usage"], Rules: [r] });

export function example(kind: Kind, workspace: string, focus = false): string {
  if (kind === "binding") {
    return JSON.stringify({
      customer: "sample-le-north", entity: "sample-le-seller", contract: "sample-contract-01", billing_profile: "sample-profile-north", from: "2026-12-01", to: "2027-03-01",
      provider: "sample-provider-01", source_version: "synthetic-source-v1", mapping_revision: "1", accounts: ["acct-a"], fields: { class: "class" }, classes: focus ? { Usage: "csp_usage" } : { compute: "csp_usage" },
    }, null, 2);
  }
  const template = kind === "template";
  return JSON.stringify({
    Mode: "synthetic",
    Scope: { Workspace: workspace, Customer: template ? "" : "sample-le-north", Entity: template ? "" : "sample-le-seller", Contract: template ? "" : "sample-contract-01", BillingProfile: template ? "" : "sample-profile-north" },
    From: "2026-10-01T00:00:00Z", To: template ? "2027-10-01T00:00:00Z" : "2026-11-01T00:00:00Z",
    Policy: template ? policy("http-template", rule("template-default", "default")) : policy("http-policy", rule("pass", "default")),
    Profile: profile, Limits: limits,
  }, null, 2);
}
