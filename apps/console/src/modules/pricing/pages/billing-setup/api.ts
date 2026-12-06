import type { Fetched } from "../../../organizations/pages/organizations/use-pages";

export type Reader = { read(path: string): Promise<Record<string, unknown>> };
type Raw = Record<string, unknown>;

export const kinds = ["template", "policy", "binding"] as const;
export type Kind = (typeof kinds)[number];

const paths: Record<Kind, string> = { template: "/pricing-templates", policy: "/pricing-policies", binding: "/charge-bindings" };
export const commandPrefix: Record<Kind, "pricing_template" | "pricing_policy" | "charge_binding"> = { template: "pricing_template", policy: "pricing_policy", binding: "charge_binding" };

const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : "");
const num = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) ? v : 0);
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const bad = () => new Error("invalid_read");

export type Summary = { id: string; kind: string; family: string; version: number; state: string; from: string; to: string; digest: string; proposedBy: string; proposedAt: string };
export type Ref = { id: string; version: number; digest: string } | null;
export type Decision = { actor: string; reason: string; at: string } | null;
export type Scope = { customer: string; entity: string; contract: string; billingProfile: string } | null;
export type Rule = { id: string; level: string; type: string; source: string };
export type Target = { contractRevision: number; billingRevision: number; currency: string; path: string; fingerprint: string; current: string } | null;
export type Mapping = {
  customer: string; entity: string; contract: string; billingProfile: string; from: string; to: string; provider: string; sourceVersion: string; mappingRevision: string;
  accounts: string[]; fields: Record<string, string>; classes: Record<string, string>; usage: string; outcome: string;
} | null;
export type Link = { run: string; account: string; from: string; to: string; bindingVersion: number; bindingDigest: string; actor: string; at: string };
export type Detail = Summary & {
  scope: Scope; supersedes: Ref; supersededBy: Ref; template: Ref; approval: Decision; revocation: Decision; versions: Summary[]; rules: Rule[]; target: Target; mapping: Mapping; links: Link[];
};

const states = ["pending", "approved", "revoked", "superseded"];

export function summaryOf(v: unknown): Summary {
  const r = obj(v);
  const id = str(r.id);
  if (!id || !states.includes(str(r.state))) throw bad();
  return { id, kind: str(r.kind), family: str(r.family), version: num(r.version), state: str(r.state), from: str(r.from), to: str(r.to), digest: str(r.digest), proposedBy: str(r.proposed_by), proposedAt: str(r.proposed_at) };
}

const refOf = (v: unknown): Ref => (v && typeof v === "object" ? { id: str(obj(v).id), version: num(obj(v).version), digest: str(obj(v).digest) } : null);
const decisionOf = (v: unknown): Decision => (v && typeof v === "object" ? { actor: str(obj(v).actor), reason: str(obj(v).reason), at: str(obj(v).at) } : null);
const textMap = (v: unknown): Record<string, string> => Object.fromEntries(Object.entries(obj(v)).filter(([, x]) => typeof x === "string") as [string, string][]);

function mappingOf(v: unknown): Mapping {
  if (!v || typeof v !== "object") return null;
  const m = obj(v);
  return {
    customer: str(m.customer), entity: str(m.entity), contract: str(m.contract), billingProfile: str(m.billing_profile), from: str(m.from), to: str(m.to), provider: str(m.provider),
    sourceVersion: str(m.source_version), mappingRevision: str(m.mapping_revision), accounts: list(m.accounts).map(str), fields: textMap(m.fields), classes: textMap(m.classes),
    usage: str(m.usage), outcome: str(m.outcome),
  };
}

export function detailOf(body: Raw): Detail {
  const r = obj(body.record);
  const base = summaryOf(r);
  const s = r.scope && typeof r.scope === "object" ? obj(r.scope) : null;
  const t = r.target && typeof r.target === "object" ? obj(r.target) : null;
  return {
    ...base,
    scope: s && { customer: str(s.customer), entity: str(s.entity), contract: str(s.contract), billingProfile: str(s.billing_profile) },
    supersedes: refOf(r.supersedes), supersededBy: refOf(r.superseded_by), template: refOf(r.template), approval: decisionOf(r.approval), revocation: decisionOf(r.revocation),
    versions: list(r.versions).map(summaryOf), rules: list(r.rules).map((x) => { const o = obj(x); return { id: str(o.id), level: str(o.level), type: str(o.type), source: str(o.source) }; }),
    target: t && { contractRevision: num(t.contract_revision), billingRevision: num(t.billing_revision), currency: str(t.currency), path: str(t.path), fingerprint: str(t.fingerprint), current: str(t.current) },
    mapping: mappingOf(r.mapping),
    links: list(r.links).map((x) => { const o = obj(x); return { run: str(o.run), account: str(o.account), from: str(o.from), to: str(o.to), bindingVersion: num(o.binding_version), bindingDigest: str(o.binding_digest), actor: str(o.actor), at: str(o.at) }; }),
  };
}

export const pageSize = 50;

export function pricingReads(api: Reader) {
  return {
    list: (kind: Kind) => async (after: string): Promise<Fetched<Summary>> => {
      const q = new URLSearchParams({ limit: String(pageSize) });
      if (after) q.set("after", after);
      const body = await api.read(`${paths[kind]}?${q.toString()}`);
      if (!Array.isArray(body.records)) throw bad();
      return { rows: body.records.map(summaryOf), next: str(body.next), stopped: false };
    },
    detail: (kind: Kind, id: string) => async (): Promise<Detail> => detailOf(await api.read(`${paths[kind]}/${encodeURIComponent(id)}`)),
  };
}

export type PricingReads = ReturnType<typeof pricingReads>;
