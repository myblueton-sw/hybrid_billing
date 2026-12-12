import type { OrgParty, OrgProfile } from "../../../../service/admin";
import { contractDetailOf, proposalOf, type ContractDetail, type ContractProposal } from "../../../../service/contracts";
import { addDays, horizonDays, idProblem, operateRight, reasonTooLong, utf8Bytes, validDay } from "./live-model";

export const termsCommand = "contract.terms_propose";
export const startCommand = "contract.start_propose";
export const transactionPaths = ["resale", "direct"] as const;
export const componentKinds = ["provider_charge", "seller_service"] as const;
export const payers = ["customer", "seller", "none"] as const;
export const continuations = ["until_ended", "fixed_term"] as const;
export const startCycles = ["monthly", "quarterly"] as const;
export const maxComponents = 32;
const maxNameBytes = 120;
const chargeablePaths = ["external_invoice"];

export type Payer = (typeof payers)[number];
export type ComponentRow = { id: string; kind: string; payer: Payer; billable: boolean };
export type TermsValues = { profile: string; customer: string; seller: string; path: string; provider_ref: string; components: ComponentRow[]; rationale: string };
export type StartValues = { name: string; profile: string; from: string; continuation: string; term_end: string; billing_cycle: string; confirmed: boolean; rationale: string };
export type PartiesCheck = "match" | "no_profile" | "inactive" | "path" | "no_issuer" | "no_customer" | "customer" | "seller" | "both";
export type KnownTerms = { customer: string; seller: string; source: "pending_terms" | "pending_start" | "proposed_here" };

export function profileOf(profiles: OrgProfile[], id: string): OrgProfile | undefined {
  return profiles.find((p) => p.id === id);
}

export function chargeableProfiles(profiles: OrgProfile[]): OrgProfile[] {
  return profiles.filter((p) => p.state === "active" && chargeablePaths.includes(p.path) && p.buyer !== "" && p.issuer !== "");
}

export function legalEntityParties(parties: OrgParty[]): OrgParty[] {
  return parties.filter((p) => p.kind === "legal_entity" && p.state === "active");
}

export function partiesCheck(profile: OrgProfile | undefined, customer: string, seller: string): PartiesCheck {
  if (!profile) return "no_profile";
  if (profile.state !== "active") return "inactive";
  if (!chargeablePaths.includes(profile.path)) return "path";
  if (!profile.issuer) return "no_issuer";
  if (!customer) return "no_customer";
  const buyerOk = profile.buyer === customer;
  const issuerOk = profile.issuer === seller;
  if (buyerOk && issuerOk) return "match";
  if (!buyerOk && !issuerOk) return "both";
  return buyerOk ? "seller" : "customer";
}

export function defaultComponents(): ComponentRow[] {
  return [
    { id: "cloud-usage", kind: "provider_charge", payer: "seller", billable: true },
    { id: "managed-service", kind: "seller_service", payer: "none", billable: true },
  ];
}

export function termsDefaults(profile: OrgProfile | undefined): TermsValues {
  return { profile: profile?.id ?? "", customer: profile?.buyer ?? "", seller: profile?.issuer ?? "", path: "resale", provider_ref: "", components: defaultComponents(), rationale: "" };
}

export function withProfile(v: TermsValues, profile: OrgProfile | undefined): TermsValues {
  return { ...v, profile: profile?.id ?? "", customer: profile?.buyer ?? v.customer, seller: profile?.issuer ?? v.seller };
}

function payerId(row: ComponentRow, v: TermsValues): string {
  if (row.kind === "seller_service") return "";
  return row.payer === "customer" ? v.customer : row.payer === "seller" ? v.seller : "";
}

export function componentsText(v: TermsValues): string {
  return v.components.map((row) => [row.id, row.kind, payerId(row, v), row.kind === "seller_service" || row.billable ? "true" : "false"].join(",")).join(";");
}

export function componentProblem(row: ComponentRow, path: string, seen: Set<string>): string {
  if (idProblem(row.id)) return "id";
  if (seen.has(row.id)) return "repeated";
  if (!(componentKinds as readonly string[]).includes(row.kind)) return "kind";
  if (row.kind === "seller_service") return "";
  if (row.payer === "none") return "payer_missing";
  if (path === "direct" && row.payer !== "customer") return "direct_payer";
  if (path === "direct" && row.billable) return "direct_billable";
  if (row.billable && row.payer !== "seller") return "billable_payer";
  return "";
}

export function termsProblems(v: TermsValues, profiles: OrgProfile[]): Record<string, string> {
  const out: Record<string, string> = {};
  const check = partiesCheck(profileOf(profiles, v.profile), v.customer, v.seller);
  if (check !== "match") out.parties = check;
  if (!v.customer) out.customer = "choose";
  if (!v.seller) out.seller = "choose";
  else if (v.seller === v.customer) out.seller = "same";
  if (!(transactionPaths as readonly string[]).includes(v.path)) out.path = "choose";
  if (idProblem(v.provider_ref)) out.provider_ref = "id";
  if (v.components.length === 0) out.components = "none";
  else if (v.components.length > maxComponents) out.components = "many";
  const seen = new Set<string>();
  v.components.forEach((row, i) => {
    const problem = componentProblem(row, v.path, seen);
    if (problem) out["component_" + i] = problem;
    seen.add(row.id);
  });
  return out;
}

export function termsBody(contract: string, v: TermsValues): Record<string, string> {
  return { contract, provider_ref: v.provider_ref, customer: v.customer, seller: v.seller, path: v.path, components: componentsText(v) };
}

function controlFree(text: string): boolean {
  return !/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/.test(text);
}

export function startDefaults(today: string, profile: string): StartValues {
  return { name: "", profile, from: validDay(today) ? today : "", continuation: "until_ended", term_end: "", billing_cycle: "monthly", confirmed: false, rationale: "" };
}

export function startProblems(v: StartValues, today: string, profiles: OrgProfile[], known: KnownTerms | null): Record<string, string> {
  const out: Record<string, string> = {};
  const name = v.name.trim();
  if (!name) out.name = "missing";
  else if (utf8Bytes(v.name) > maxNameBytes) out.name = "long";
  else if (!controlFree(v.name)) out.name = "control";
  const profile = profileOf(profiles, v.profile);
  if (!v.profile) out.profile = "choose";
  const horizon = validDay(today) ? addDays(today, horizonDays) : "";
  if (!validDay(v.from)) out.from = "format";
  else if (validDay(today) && v.from < today) out.from = "past";
  else if (horizon && v.from > horizon) out.from = "horizon";
  if (!(continuations as readonly string[]).includes(v.continuation)) out.continuation = "choose";
  if (v.continuation === "fixed_term") {
    if (!validDay(v.term_end)) out.term_end = "format";
    else if (validDay(v.from) && v.term_end <= v.from) out.term_end = "order";
    else if (horizon && v.term_end > horizon) out.term_end = "horizon";
  }
  if (!(startCycles as readonly string[]).includes(v.billing_cycle)) out.billing_cycle = "choose";
  if (v.profile) {
    if (known) {
      const check = partiesCheck(profile, known.customer, known.seller);
      if (check !== "match") out.parties = check;
    } else {
      const check = partiesCheck(profile, profile?.buyer ?? "", profile?.issuer ?? "");
      if (check !== "match") out.parties = check;
      else if (!v.confirmed) out.confirmed = "confirm";
    }
  }
  if (!v.rationale.trim()) out.rationale = "missing";
  else if (reasonTooLong(v.rationale)) out.rationale = "long";
  return out;
}

export function startBody(contract: string, v: StartValues): Record<string, string> {
  const out: Record<string, string> = { contract, name: v.name.trim(), profile: v.profile, from: v.from, continuation: v.continuation, billing_cycle: v.billing_cycle };
  if (v.continuation === "fixed_term") out.term_end = v.term_end;
  return out;
}

export function termsRationaleProblem(v: TermsValues): string {
  if (!v.rationale.trim()) return "missing";
  return reasonTooLong(v.rationale) ? "long" : "";
}

export type Unstarted = { state: "missing"; revision: string } | { state: "started"; revision: string } | { state: "open"; revision: string; rights: Record<string, boolean>; proposals: ContractProposal[]; next: string };

export function unstartedOf(body: Record<string, unknown>): Unstarted {
  const revision = typeof body.revision === "string" ? body.revision : "";
  if (body.lifecycle === true) return { state: "started", revision };
  const rights = body.viewer_rights && typeof body.viewer_rights === "object" && !Array.isArray(body.viewer_rights)
    ? Object.fromEntries(Object.entries(body.viewer_rights as Record<string, unknown>).filter(([, held]) => held === true).map(([right]) => [right, true]))
    : {};
  const proposals = Array.isArray(body.proposals) ? body.proposals.filter((p) => p && typeof p === "object" && !Array.isArray(p)).map((p) => proposalOf(p as Record<string, unknown>)) : [];
  return { state: "open", revision, rights, proposals, next: typeof body.next === "string" ? body.next : "" };
}

export function withNextPage(first: Unstarted, page: Unstarted): Unstarted {
  if (first.state !== "open" || page.state !== "open") return page;
  return { ...first, proposals: [...first.proposals, ...page.proposals], next: page.next };
}

export function proposalsPath(contract: string, after: string): string {
  return "/contracts/" + encodeURIComponent(contract) + "/proposals" + (after ? "?after=" + encodeURIComponent(after) : "");
}

export function unstartedDetail(contract: string, today: string, u: Unstarted): ContractDetail {
  const open = u.state === "open";
  return contractDetailOf({
    revision: u.revision, today, contract: { id: contract, voided: null }, viewer_rights: open ? u.rights : {},
    proposals: open ? u.proposals : [],
  });
}

function pendingKind(u: Unstarted | null, kind: "terms" | "start"): ContractProposal | undefined {
  if (!u || u.state !== "open") return undefined;
  return u.proposals.find((p) => p.kind === kind && p.state === "proposed");
}

export function knownTerms(u: Unstarted | null, remembered: { customer: string; seller: string } | undefined): KnownTerms | null {
  const start = pendingKind(u, "start");
  if (start && start.terms.customer) return { customer: start.terms.customer, seller: start.terms.seller, source: "pending_start" };
  const terms = pendingKind(u, "terms");
  if (terms && terms.terms.customer) return { customer: terms.terms.customer, seller: terms.terms.seller, source: "pending_terms" };
  if (remembered) return { customer: remembered.customer, seller: remembered.seller, source: "proposed_here" };
  return null;
}

export type Offer = "offered" | "pending" | "started" | "no_right" | "terms_first" | "start_pending";

export function termsOffer(u: Unstarted | null): Offer {
  if (u?.state === "started") return "started";
  if (u?.state === "open" && u.rights[operateRight] !== true) return "no_right";
  if (pendingKind(u, "terms")) return "pending";
  return pendingKind(u, "start") ? "start_pending" : "offered";
}

export function startOffer(u: Unstarted | null): Offer {
  if (!u) return "terms_first";
  if (u.state === "started") return "started";
  if (u.state === "missing") return "terms_first";
  if (u.rights[operateRight] !== true) return "no_right";
  if (pendingKind(u, "start")) return "pending";
  if (pendingKind(u, "terms")?.terms.revision === 1) return "terms_first";
  return "offered";
}

export type Refusal = "self" | "terms_first" | "terms_limit" | "terms_pending" | "already" | "changed" | "denied" | "signin" | "limited" | "field" | "reason" | "retry" | "failed";

export function refusalOf(command: string, failure: string, fields: string[]): Refusal {
  switch (failure) {
    case "self": return "self";
    case "refused": return command === startCommand ? "terms_first" : command === termsCommand ? "terms_limit" : "failed";
    case "stage": return command === termsCommand ? "terms_pending" : "already";
    case "conflict": return "changed";
    case "approval_stale": return "changed";
    case "denied": return "denied";
    case "unauthenticated": return "signin";
    case "limited": return "limited";
    case "invalid": return fields.length > 0 ? "field" : "reason";
    case "partial":
    case "busy":
    case "unavailable":
    case "reauth": return "retry";
  }
  return "failed";
}

const remembered = new Map<string, { customer: string; seller: string; profile: string }>();

export function rememberTerms(scope: string, contract: string, v: { customer: string; seller: string; profile: string }): void {
  remembered.set(scope + "\u0000" + contract, { customer: v.customer, seller: v.seller, profile: v.profile });
}

export function recalled(scope: string, contract: string): { customer: string; seller: string; profile: string } | undefined {
  return remembered.get(scope + "\u0000" + contract);
}

export function forgetTerms(): void {
  remembered.clear();
}
