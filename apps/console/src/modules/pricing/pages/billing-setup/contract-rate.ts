import type { ContractDetail } from "../../../../service/contracts";
import { validDay } from "../../../organizations/pages/contracts/live-model";
import { focusLimits, focusProfile, policy, rule } from "./examples";

export const methods = ["pass_through", "markup", "target_margin"] as const;
export type Rate = { method: typeof methods[number]; percent: string; from: string; until: string; quantum: string; fees: boolean; monthlyFee?: string; usedOnly?: boolean };

export function fraction(percent: string) {
  if (!/^(0|[1-9]\d{0,5})(\.\d{1,16})?$/.test(percent)) return "";
  const [whole, fraction = ""] = percent.split(".");
  const digits = whole.padStart(3, "0");
  return (digits.slice(0, -2) + "." + digits.slice(-2) + fraction).replace(/0+$/, "").replace(/\.$/, "");
}

export function resale(detail: ContractDetail | "missing", contract: string) {
  if (detail === "missing" || detail.contract.id !== contract || detail.terms.length !== 1) return null;
  const c = detail.contract, terms = detail.terms[0];
  const sold = (kind: string) => terms.components.some(x => x.kind === kind && x.seller_billable === true);
  if (!c.id || !c.profile || !c.issuer || !terms.customer || c.voided !== false || !/^[A-Z]{3}$/.test(c.currency) ||
      terms.path !== "resale" || !sold("provider_charge")) return null;
  return { c, customer: terms.customer, fees: sold("seller_service") };
}

export function contractSpec(scope: ReturnType<typeof resale>, workspace: string, id: string, rate: Rate) {
  if (!scope || !workspace || !id || !validDay(rate.from) || !validDay(rate.until) || rate.from >= rate.until ||
      !/^(1|0\.0{0,7}1)$/.test(rate.quantum) || (rate.fees && (!scope.fees || rate.usedOnly)) || !methods.includes(rate.method)) return "";
  const { c, customer } = scope;
  const value = fraction(rate.percent);
  if (rate.method !== "pass_through" && (!value || (rate.method === "target_margin" && !value.startsWith("0.")))) return "";
  const item = rule(rate.method, "default");
  item.Type = rate.method;
  if (rate.method === "markup") item.Rate = value;
  if (rate.method === "target_margin") item.Margin = value;
  const pricing = policy(id, item);
  pricing.Currency = c.currency;
  pricing.Quantum = rate.quantum;
  if (rate.monthlyFee) {
    const amount = rate.monthlyFee;
    if (!scope.fees || c.cycle !== "monthly" || !rate.from.endsWith("-01") || !rate.until.endsWith("-01") ||
        !/^(0|[1-9]\d{0,17})(\.\d+)?$/.test(amount) || !/[1-9]/.test(amount) ||
        (amount.split(".")[1]?.length ?? 0) > (rate.quantum.split(".")[1]?.length ?? 0)) return "";
    pricing.Rules.push({...rule("monthly-fee", "contract"), Type:"monthly_fee", Amount:amount});
  }
  if (rate.fees) pricing.Eligible.push("service_fee");
  return JSON.stringify({
    Mode: "synthetic", Scope: { Workspace: workspace, Customer: customer, Entity: c.issuer, Contract: c.id, BillingProfile: c.profile },
    From: rate.from + "T00:00:00Z", To: rate.until + "T00:00:00Z", Policy: rate.usedOnly ? {...pricing, Sellable:["Used"]} : pricing, Profile: focusProfile, Limits: focusLimits,
  });
}

export function commitmentPolicy(text: string) {
  try {
    const selected = JSON.parse(text)?.Policy?.Sellable;
    return Array.isArray(selected) && selected.length === 1 && selected[0] === "Used";
  } catch {
    return false;
  }
}

export function commitmentBinding(d: import("./api").Detail, run: import("./model").RunRow & {revision:number}) {
  const s = d.scope;
  if (!s || d.kind !== "policy" || d.state !== "approved" || d.target?.current !== "matched" ||
      !run.counted || run.evicted || run.source_version !== "focus-1.2-export" || !run.provider || !run.scope ||
      !Number.isSafeInteger(run.revision) || run.revision < 1 || !validDay(run.period + "-01")) return "";
  const from = run.period + "-01";
  const next = new Date(from + "T00:00:00Z");
  next.setUTCMonth(next.getUTCMonth() + 1);
  const to = next.toISOString().slice(0, 10);
  if (from < d.from || to > d.to) return "";
  return JSON.stringify({
    customer:s.customer, entity:s.entity, contract:s.contract, billing_profile:s.billingProfile, from, to,
    provider:run.provider, source_version:run.source_version, mapping_revision:String(run.revision), accounts:[run.scope],
    fields:{class:"charge_category", sku:"sku_price_id", service:"service_name", quantity:"pricing_quantity"},
    classes:{Usage:"csp_usage"}, outcome:"commitment_discount_status"
  }, null, 2);
}
