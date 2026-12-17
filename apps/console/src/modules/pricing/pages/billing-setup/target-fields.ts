import { AdminError } from "../../../../service/admin";
import type { Reader } from "./api";

export const focusTarget = "focus-1.2-subset";
export const focusVersion = "focus-1.2-export";
export const usageVersion = "focus-1.5-usage";
const usageTarget = "focus-1.5-subset";
export const targetIds = [focusTarget, "synthetic-charge-target", usageTarget] as const;
export const pickRoles = ["class", "quantity", "sku", "service", "group", "usage", "outcome"] as const;
export type PickRole = (typeof pickRoles)[number];
export type Picks = { version: string } & Record<PickRole, string>;
export type Field = { name: string; kind: string; cost: string; roles: string[] };
export type Target = { id: string; versions: string[]; currency: string; fields: Field[] };

const fieldMembers: PickRole[] = ["class", "quantity", "sku", "service", "group"];
const bad = () => new Error("invalid_read");

export function targetOf(body: Record<string, unknown>, id: string): Target {
  const versions = body.source_versions, fields = body.fields;
  if (body.target !== id || !Array.isArray(versions) || !Array.isArray(fields) || versions.some((v) => typeof v !== "string")) throw bad();
  if (id === usageTarget ? versions.length !== 1 || versions[0] !== usageVersion : versions.includes(usageVersion)) throw bad();
  return {
    id, versions: versions as string[], currency: typeof body.currency === "string" ? body.currency : "",
    fields: fields.map((f) => {
      const o = (f && typeof f === "object" ? f : {}) as Record<string, unknown>;
      if (typeof o.name !== "string" || !o.name || typeof o.kind !== "string" || !Array.isArray(o.roles)) throw bad();
      return { name: o.name, kind: o.kind, cost: typeof o.cost === "string" ? o.cost : "", roles: o.roles.filter((r): r is string => typeof r === "string") };
    }),
  };
}

export async function readTargets(api: Reader): Promise<Target[]> {
  const targets = await Promise.all(targetIds.map(async (id) => {
    try {
      return targetOf(await api.read(`/normalization/targets/${encodeURIComponent(id)}/fields`), id);
    } catch (error) {
      if (id === usageTarget && error instanceof AdminError && error.code === "unsupported_command") return null;
      throw error;
    }
  }));
  const available = targets.filter((target): target is Target => target !== null);
  const versions = available.flatMap(target => target.versions);
  if (new Set(versions).size !== versions.length) throw bad();
  return available;
}

export const versionsOf = (targets: Target[]): string[] => [...new Set(targets.flatMap((t) => t.versions))].sort();
export const targetFor = (targets: Target[], version: string): Target | null => targets.find((t) => t.versions.includes(version)) ?? null;
export const optionsFor = (target: Target | null, role: string): string[] => (target ? target.fields.filter((f) => f.roles.includes(role)).map((f) => f.name) : []);
export const costColumns = (target: Target | null): [string, string][] => (target ? target.fields.filter((f) => f.roles.includes("cost_basis")).map((f) => [f.name, f.cost] as [string, string]) : []);

export const emptyPicks = (version = ""): Picks => ({ version, class: "", quantity: "", sku: "", service: "", group: "", usage: "", outcome: "" });

export function choose(picks: Picks, role: PickRole | "version", value: string): Picks {
  return role === "version" ? (value === picks.version ? picks : emptyPicks(value)) : { ...picks, [role]: value };
}

export type PickProblem = "" | "loading" | "missing_version" | "missing_class" | PickRole;

export function picksProblem(targets: Target[] | null, picks: Picks): PickProblem {
  if (!targets) return "loading";
  const target = targetFor(targets, picks.version);
  if (!target) return "missing_version";
  if (!picks.class) return "missing_class";
  return pickRoles.find((r) => picks[r] && !optionsFor(target, r).includes(picks[r])) ?? "";
}

const object = (text: string): Record<string, unknown> | null => {
  try {
    const v: unknown = JSON.parse(text);
    return v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : null;
  } catch {
    return null;
  }
};

export function picksFromSpec(text: string, targets: Target[]): Picks {
  const o = object(text);
  const version = o && typeof o.source_version === "string" ? o.source_version : "";
  const target = targetFor(targets, version);
  if (!o || !target) return emptyPicks();
  const fields = (o.fields && typeof o.fields === "object" ? o.fields : {}) as Record<string, unknown>;
  const picks = emptyPicks(version);
  for (const r of pickRoles) {
    const v = fieldMembers.includes(r) ? fields[r] : o[r];
    if (typeof v === "string" && optionsFor(target, r).includes(v)) picks[r] = v;
  }
  return picks;
}

export function mergeSpec(text: string, picks: Picks): string {
  const o = object(text);
  if (!o) return text;
  const fields: Record<string, string> = {};
  for (const r of fieldMembers) if (picks[r]) fields[r] = picks[r];
  const out: Record<string, unknown> = { ...o, source_version: picks.version, fields };
  for (const r of ["usage", "outcome"] as const) {
    if (picks[r]) out[r] = picks[r];
    else delete out[r];
  }
  return JSON.stringify(out, null, 2);
}

const preferred: Record<string, Partial<Record<PickRole, string>>> = {
  [focusVersion]: { class: "charge_category", quantity: "pricing_quantity", sku: "sku_price_id", service: "service_name", usage: "sku_price_id" },
  "synthetic-source-v1": { class: "class" },
};

export function defaultPicks(targets: Target[]): Picks {
  const versions = versionsOf(targets);
  const version = [focusVersion, "synthetic-source-v1"].find((v) => versions.includes(v)) ?? versions[0] ?? "";
  const target = targetFor(targets, version);
  const picks = emptyPicks(version);
  for (const r of pickRoles) {
    const want = preferred[version]?.[r];
    if (want && optionsFor(target, r).includes(want)) picks[r] = want;
  }
  if (!picks.class) picks.class = optionsFor(target, "class")[0] ?? "";
  return picks;
}

export const targetLabel = (id: string): string => (id === focusTarget ? "FOCUS 1.2" : id === usageTarget ? "FOCUS 1.5 · Usage" : id);
export const versionLabel = (targets: Target[], version: string): string => {
  const target = targetFor(targets, version);
  return target ? `${version} · ${targetLabel(target.id)}` : version;
};
export const consumedOnFocus = (sourceVersion: string, fields: Record<string, string>): boolean => sourceVersion === focusVersion && fields.quantity === "consumed_quantity";
export const parses = (text: string): boolean => object(text) !== null;
