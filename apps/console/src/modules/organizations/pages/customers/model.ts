import type { Locale } from "../../../../shared/types";
import type { AdminClient, AdminFailure, OrgParty, OrgProfile } from "../../../../service/admin";
import { array, choice, shape, text } from "../../../../service/strict-read";
import { utf8Length } from "../../../../service/helpers";
import { react, type Reaction } from "../changes/live-model";
import { validDay } from "../organizations/live-model";
import { k } from "./copy";

export type FormKind = "party" | "profile" | "attribute";
export type PartyForm = { kind: "" | "legal_entity" | "internal_unit"; parent: string; name: string; id: string; idEdited: boolean; reason: string };
export type ProfileForm = { path: "" | "external_invoice" | "internal_chargeback"; name: string; id: string; idEdited: boolean; issuer: string; buyer: string; payer: string; recipient: string; currency: string; reason: string };
export type AttributeForm = { member: string; target: string; from: string; reason: string };
export type Errors = Record<string, string>;
export type Notice = { text: string; alert: boolean; signin?: boolean };
export type Outcome = { errors: Errors; notice: Notice | null; reload: boolean };

export const emptyParty: PartyForm = { kind: "", parent: "", name: "", id: "", idEdited: false, reason: "" };
export const emptyProfile: ProfileForm = { path: "", name: "", id: "", idEdited: false, issuer: "", buyer: "", payer: "", recipient: "", currency: "", reason: "" };
export const emptyAttribute = (today: string): AttributeForm => ({ member: "", target: "", from: today, reason: "" });

const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;
export const validId = (id: string) => idPattern.test(id);

export function suggestId(name: string): string {
  return name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 64).replace(/-+$/, "");
}

export function nameProblem(name: string): boolean {
  if (!name.trim() || utf8Length(name) > 120) return true;
  for (const ch of name) {
    const code = ch.codePointAt(0) ?? 0;
    if (code < 0x20 || (code >= 0x7f && code < 0xa0)) return true;
  }
  return false;
}

const active = (parties: OrgParty[]) => parties.filter((p) => p.state === "active");
export const legalEntities = (parties: OrgParty[]) => active(parties).filter((p) => p.kind === "legal_entity");
const entityOf = (p: OrgParty | undefined) => (!p ? "" : p.kind === "legal_entity" ? p.id : p.parent);

export function issuerChoices(path: ProfileForm["path"], parties: OrgParty[]): OrgParty[] {
  return path === "internal_chargeback" ? active(parties) : legalEntities(parties);
}

export function buyerChoices(path: ProfileForm["path"], issuer: string, parties: OrgParty[]): OrgParty[] {
  if (path !== "internal_chargeback") return legalEntities(parties).filter((p) => p.id !== issuer);
  const own = entityOf(parties.find((p) => p.id === issuer));
  return active(parties).filter((p) => p.id !== issuer && (!issuer || entityOf(p) === own));
}

export function payerChoices(issuer: string, parties: OrgParty[]): OrgParty[] {
  return legalEntities(parties).filter((p) => p.id !== issuer);
}

export function canAddProfile(parties: OrgParty[]): boolean {
  return active(parties).length >= 2;
}

export function canAttribute(parties: OrgParty[]): boolean {
  return legalEntities(parties).length >= 1;
}

export function checkParty(f: PartyForm, parties: OrgParty[]): Errors {
  const e: Errors = {};
  if (!f.kind) e.kind = "kind";
  if (f.kind === "internal_unit" && !legalEntities(parties).some((p) => p.id === f.parent)) e.parent = "parent";
  if (nameProblem(f.name)) e.name = "name";
  if (!validId(f.id)) e.id = "id";
  else if (parties.some((p) => p.id === f.id)) e.id = "idUsed";
  return e;
}

export function checkProfile(f: ProfileForm, parties: OrgParty[]): Errors {
  const e: Errors = {};
  if (!f.path) e.path = "path";
  if (nameProblem(f.name)) e.name = "name";
  if (!validId(f.id)) e.id = "id";
  else if (parties.some((p) => p.id === f.id)) e.id = "idUsed";
  if (!f.path) return e;
  if (!issuerChoices(f.path, parties).some((p) => p.id === f.issuer)) e.issuer = "issuer";
  if (!buyerChoices(f.path, f.issuer, parties).some((p) => p.id === f.buyer)) e.buyer = "buyer";
  if (f.path === "external_invoice") {
    if (!payerChoices(f.issuer, parties).some((p) => p.id === f.payer)) e.payer = "payer";
    if (f.recipient && !payerChoices(f.issuer, parties).some((p) => p.id === f.recipient)) e.recipient = "recipient";
  }
  if (!/^[A-Z]{3}$/.test(f.currency)) e.currency = "currency";
  return e;
}

export function checkAttribute(f: AttributeForm, parties: OrgParty[], today: string): Errors {
  const e: Errors = {};
  const member = f.member.trim();
  if (!validId(member)) e.member = "member";
  else if (parties.some((p) => p.id === member)) e.member = "memberParty";
  if (!legalEntities(parties).some((p) => p.id === f.target)) e.target = "target";
  if (!validDay(f.from) || f.from < today) e.from = "from";
  return e;
}

export function profileValues(f: ProfileForm): Record<string, string> {
  const values: Record<string, string> = { id: f.id, name: f.name, path: f.path, issuer: f.issuer, buyer: f.buyer, currency: f.currency };
  if (f.path === "external_invoice") {
    values.payer = f.payer;
    if (f.recipient) values.recipient = f.recipient;
  }
  return values;
}

export function partyValues(f: PartyForm): Record<string, string> {
  const values: Record<string, string> = { id: f.id, kind: f.kind, name: f.name };
  if (f.kind === "internal_unit") values.parent = f.parent;
  return values;
}

export function errorText(l: Locale, code: string): string {
  const table: Record<string, (l: Locale) => string> = {
    kind: k.eKind, parent: k.eParent, name: k.eName, id: k.eId, idUsed: k.eIdUsed, path: k.ePath, issuer: k.eIssuer, buyer: k.eBuyer,
    payer: k.ePayer, recipient: k.eRecipient, currency: k.eCurrency, member: k.eAccount, memberParty: k.eAccountParty, memberKnown: k.eAccountKnown,
    target: k.eCustomer, from: k.eFrom, invalid: k.eInvalid,
  };
  return (table[code] ?? k.eInvalid)(l);
}

const formFields: Record<FormKind, string[]> = {
  party: ["kind", "parent", "name", "id"],
  profile: ["path", "name", "id", "issuer", "buyer", "payer", "recipient", "currency"],
  attribute: ["member", "target", "from"],
};

export function outcomeOf(l: Locale, form: FormKind, failure: AdminFailure | "failed", fields: string[], operation = "", retryText = ""): Outcome {
  const reaction: Reaction = react("propose", failure, fields);
  const notice = (text: string, alert = true): Outcome => ({ errors: {}, notice: { text, alert }, reload: false });
  switch (reaction) {
    case "field": {
      const errors: Errors = {};
      for (const f of fields) {
        if (formFields[form].includes(f)) errors[f] = form === "attribute" && f === "member" ? "memberKnown" : f;
        else errors.reason = "invalid";
      }
      return { errors, notice: null, reload: errors.member === "memberKnown" || !!errors.target || !!errors.parent || !!errors.issuer || !!errors.buyer || !!errors.payer || !!errors.recipient };
    }
    case "reason":
      return { errors: { reason: "invalid" }, notice: null, reload: false };
    case "stage":
      return form === "attribute" ? { ...notice(k.stageAttribute(l)), reload: true } : { errors: { id: "idUsed" }, notice: null, reload: true };
    case "limit":
      return { ...notice(form === "attribute" ? k.limitAttribute(l) : k.limitOther(l)), reload: true };
    case "conflict":
      return { ...notice(k.conflict(l)), reload: true };
    case "denied":
      return notice(k.denied(l));
    case "signin":
      return { errors: {}, notice: { text: k.signIn(l), alert: true, signin: true }, reload: false };
    case "wait":
      return notice(retryText);
    case "retry":
      return notice(failure === "busy" ? k.busy(l) : k.unreachable(l));
    case "renew":
      return notice(k.renew(l));
    case "partial":
      return { ...notice(k.partial(l, operation)), reload: true };
    case "reauth":
      return notice(retryText);
    default:
      return notice(k.failed(l));
  }
}

export function attemptKey(id: string, target: string, reason: string, values: Record<string, string>): string {
  return JSON.stringify([id, target, reason, Object.entries(values).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))]);
}

const partyRow = shape<OrgParty>({ id: text, name: text, kind: choice("legal_entity", "internal_unit"), parent: text, state: text });
const profileRow = shape<OrgProfile>({ id: text, name: text, issuer: text, buyer: text, payer: text, recipient: text, path: text, currency: text, state: text });
export const partiesPageOf = shape<{ parties: OrgParty[]; next: string }>({ parties: array(partyRow), next: text });
export const profilesPageOf = shape<{ profiles: OrgProfile[]; next: string }>({ profiles: array(profileRow), next: text });

export const listPage = 50;

function pagePath(path: string, after: string): string {
  const q = new URLSearchParams({ limit: String(listPage) });
  if (after) q.set("after", after);
  return `/organizations/${path}?${q.toString()}`;
}

export function customerReads(api: Pick<AdminClient, "read">) {
  return {
    parties: async (after: string) => {
      const got = partiesPageOf(await api.read(pagePath("parties", after)));
      return { rows: got.parties, next: got.next, stopped: false };
    },
    profiles: async (after: string) => {
      const got = profilesPageOf(await api.read(pagePath("billing-profiles", after)));
      return { rows: got.profiles, next: got.next, stopped: false };
    },
  };
}

export type Suggestion = { scope: string; provider: string; period: string };

export function accountSuggestions(runs: { scope: string; provider: string; period: string }[], parties: OrgParty[]): Suggestion[] {
  const seen = new Set<string>(parties.map((p) => p.id));
  const out: Suggestion[] = [];
  for (const r of runs) {
    if (!r.scope || seen.has(r.scope) || !validId(r.scope)) continue;
    seen.add(r.scope);
    out.push({ scope: r.scope, provider: r.provider, period: r.period });
  }
  return out;
}

export function approvalsHref(lang: string): string {
  const q = new URLSearchParams({ view: "approval" });
  if (lang) q.set("lang", lang);
  return "#/organization-changes?" + q.toString();
}

export function planHref(plan: string, lang: string): string {
  const q = new URLSearchParams({ view: "approval", plan });
  if (lang) q.set("lang", lang);
  return "#/organization-changes?" + q.toString();
}
