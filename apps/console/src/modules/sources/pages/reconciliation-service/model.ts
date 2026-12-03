import { AdminError } from "../../../../service/admin";
import type { Readiness } from "./api";

export type BillingState = "ready" | "not_ready" | "unrecognised";
export type CostState = "determined" | "undetermined" | "unrecognised";
export type Indicators = { billing: BillingState; cost: CostState };

export function indicatorsOf(r: Readiness): Indicators {
  const billing: BillingState = r.verdict === "ready" ? "ready" : r.verdict === "not_ready" ? "not_ready" : "unrecognised";
  const cost: CostState = r.cost === "determined" ? "determined" : r.cost === "undetermined" ? "undetermined" : "unrecognised";
  return { billing, cost };
}

export type ReasonGroup = "permanent" | "resolve" | "temporary" | "notes";
export const groupOrder: ReasonGroup[] = ["permanent", "resolve", "temporary", "notes"];

const permanent = new Set(["superseded", "input_superseded", "voided"]);
const temporary = new Set(["inputs_unavailable"]);

export function reasonGroups(r: Readiness): { group: ReasonGroup; codes: string[] }[] {
  const by: Record<ReasonGroup, string[]> = { permanent: [], resolve: [], temporary: [], notes: [...r.notes] };
  for (const code of r.reasons) by[permanent.has(code) ? "permanent" : temporary.has(code) ? "temporary" : "resolve"].push(code);
  return groupOrder.filter((g) => by[g].length > 0).map((group) => ({ group, codes: by[group] }));
}

export type ReadFailure = "permission" | "session" | "notFound" | "notClosed" | "failed";

export function readFailureOf(e: unknown): ReadFailure {
  if (!(e instanceof AdminError)) return "failed";
  if (e.failure === "unauthenticated") return "session";
  if (e.failure === "denied") return "permission";
  if (e.code === "unsupported_command") return "notFound";
  if (e.failure === "stage") return "notClosed";
  return "failed";
}

export function failureDetail(e: unknown): { code: string; request: string } {
  return e instanceof AdminError ? { code: e.code, request: e.request } : { code: "", request: "" };
}

export const sections = ["source", "sales", "allocation", "erp", "parallel"] as const;
export type Section = (typeof sections)[number];
export function sectionOf(view: string): Section {
  return (sections as readonly string[]).includes(view) ? (view as Section) : "source";
}

const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;
export function selectedRun(params: URLSearchParams): string {
  const run = params.get("run") ?? "";
  return idPattern.test(run) ? run : "";
}

export function hashWithRun(hash: string, run: string): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const q = new URLSearchParams(query);
  if (run) q.set("run", run);
  else q.delete("run");
  const text = q.toString();
  return "#" + path + (text ? "?" + text : "");
}

export function itemsFor(section: Section, run: string, evicted: boolean): string[] {
  const head = ["S06:recon:region:header", "S06:recon:field:rights", "S06:recon:field:profile", "S06:recon:link:separate", "S06:recon:state:async"];
  if (section !== "source") return [...head, "S06:recon:region:" + section];
  const list = ["S06:recon:list:runs", "S06:recon:state:list-empty", "S06:recon:state:loading", "S06:recon:state:failed", "S06:recon:state:retry", "S06:recon:state:permission",
    "S06:recon:state:session"];
  if (!run) return [...head, ...list];
  if (evicted) return [...head, ...list, "S06:recon:state:tombstone", "S06:recon:state:not-found"];
  return [...head, ...list, "S06:recon:field:subject", "S06:recon:field:readiness", "S06:recon:field:cost", "S06:recon:field:line-standing", "S06:recon:field:sides",
    "S06:recon:field:residual", "S06:recon:field:recorded", "S06:recon:field:links", "S06:recon:field:refusals", "S06:recon:field:pending-void", "S06:recon:list:parts",
    "S06:recon:list:lines", "S06:recon:list:closes", "S06:recon:state:not-closed", "S06:recon:state:not-found", "S06:recon:field:profile-active", "S06:recon:field:profile-pending"];
}
