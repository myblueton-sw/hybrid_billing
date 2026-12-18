import type { Kind } from "./api";

export const rule = (id: string, level: string) => ({ ID: id, Level: level, Key: "", Type: "pass_through", Rate: "", Margin: "", Price: { Amount: "", Per: 0 }, Included: "", Tiers: [], Amount: "", Discounts: [], Minimum: "", Maximum: "" });
const syntheticProfile = { ID: "synthetic-charge", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 60 };
const syntheticLimits = { Rules: 20, Tiers: 20, Discounts: 20, Lines: 1000, Intermediate: 60 };
export const policy = (id: string, r: ReturnType<typeof rule>) => ({ ID: id, Version: "1", Currency: "USD", CostBasis: "billed", Quantum: "0.01", Mode: "half_even", Path: "resale", Eligible: ["csp_usage"], Rules: [r] });

export const focusProfile = { ID: "focus-rating", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 80 };
export const focusLimits = { ...syntheticLimits, Intermediate: 80 };

export const focusPeriod = { from: "2027-01-01", to: "2027-02-01", policyTo: "2027-04-01", account: "synthetic-account-a" };
export const syntheticPeriod = { from: "2027-01-01", to: "2027-02-01", policyTo: "2027-04-01" };

export function example(kind: Kind, workspace: string, focus = false): string {
  if (kind === "binding") {
    return JSON.stringify({
      customer: "sample-le-north", entity: "sample-le-seller", contract: "sample-contract-01", billing_profile: "sample-profile-north",
      from: focus ? focusPeriod.from : syntheticPeriod.from, to: focus ? focusPeriod.to : syntheticPeriod.to,
      provider: "sample-provider-01", source_version: focus ? "focus-1.2-export" : "synthetic-source-v1", mapping_revision: "1", accounts: [focus ? focusPeriod.account : "acct-a"],
      fields: { class: focus ? "charge_category" : "class" }, classes: focus ? { Usage: "csp_usage" } : { compute: "csp_usage" },
    }, null, 2);
  }
  const template = kind === "template";
  const live = !template && focus;
  return JSON.stringify({
    Mode: "synthetic",
    Scope: { Workspace: workspace, Customer: template ? "" : "sample-le-north", Entity: template ? "" : "sample-le-seller", Contract: template ? "" : "sample-contract-01", BillingProfile: template ? "" : "sample-profile-north" },
    From: template ? "2026-10-01T00:00:00Z" : `${live ? focusPeriod.from : syntheticPeriod.from}T00:00:00Z`, To: template ? "2027-10-01T00:00:00Z" : `${live ? focusPeriod.policyTo : syntheticPeriod.policyTo}T00:00:00Z`,
    Policy: template ? policy("http-template", rule("template-default", "default")) : policy("http-policy", rule("pass", "default")),
    Profile: live ? focusProfile : syntheticProfile, Limits: live ? focusLimits : syntheticLimits,
  }, null, 2);
}
