import { AdminError } from "../../../../service/admin";
import type { LiveRun, Readiness, Rights } from "./api";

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

const documentItems = ["S06:recon:field:document-current", "S06:recon:list:superseded", "S06:recon:field:correction-pending", "S06:recon:list:corrections", "S06:recon:list:correction-blockers",
  "S06:recon:action:correction-propose", "S06:recon:action:correction-approve", "S06:recon:action:correction-withdraw"];
const profileItems = ["S06:recon:field:profile-active", "S06:recon:field:profile-pending", "S06:recon:action:profile-propose", "S06:recon:action:profile-approve", "S06:recon:action:profile-withdraw"];
const voidItems = ["S06:recon:action:void-propose", "S06:recon:action:void-approve", "S06:recon:action:void-withdraw"];

export function itemsFor(section: Section, run: string, evicted: boolean, document = false, profile = true): string[] {
  const head = ["S06:recon:region:header", "S06:recon:field:rights", "S06:recon:field:profile", "S06:recon:link:separate", "S06:recon:state:async"];
  if (section !== "source") return [...head, "S06:recon:region:" + section];
  const list = ["S06:recon:list:runs", "S06:recon:action:open", "S06:recon:state:list-empty", "S06:recon:state:loading", "S06:recon:state:failed", "S06:recon:state:retry", "S06:recon:state:permission",
    "S06:recon:state:session", "S06:recon:action:document-read", ...(document ? documentItems : []), ...(profile ? profileItems : [])];
  if (!run) return [...head, ...list];
  if (evicted) return [...head, ...list, "S06:recon:state:tombstone", "S06:recon:state:not-found"];
  return [...head, ...list, "S06:recon:field:subject", "S06:recon:field:readiness", "S06:recon:field:cost", "S06:recon:field:line-standing", "S06:recon:field:sides",
    "S06:recon:field:residual", "S06:recon:field:recorded", ...actionItems, "S06:recon:field:links", "S06:recon:field:refusals", "S06:recon:field:pending-void", ...voidItems,
    "S06:recon:list:parts", "S06:recon:list:lines", "S06:recon:list:closes", "S06:recon:state:not-closed", "S06:recon:state:not-found"];
}

export function selectedDocument(params: URLSearchParams): { issuer: string; account: string; document: string } | null {
  const k = { issuer: params.get("issuer") ?? "", account: params.get("account") ?? "", document: params.get("document") ?? "" };
  return idPattern.test(k.issuer) && idPattern.test(k.account) && idPattern.test(k.document) ? k : null;
}

export const documentName = (k: { issuer: string; account: string; document: string } | null): string => (k ? [k.issuer, k.account, k.document].join("\u0000") : "");

export function documentOfName(name: string): { issuer: string; account: string; document: string } | null {
  const [issuer = "", account = "", document = ""] = name.split("\u0000");
  return name ? { issuer, account, document } : null;
}

export function hashWithDocument(hash: string, k: { issuer: string; account: string; document: string } | null): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const q = new URLSearchParams(query);
  for (const name of ["issuer", "account", "document"] as const) {
    if (k) q.set(name, k[name]);
    else q.delete(name);
  }
  const text = q.toString();
  return "#" + path + (text ? "?" + text : "");
}

export const runActionKinds = ["lineAdd", "lineCheck", "close", "reopen"] as const;
export type RunActionKind = (typeof runActionKinds)[number];
export const actionItem: Record<RunActionKind, string> = {
  lineAdd: "S06:recon:action:line-add", lineCheck: "S06:recon:action:line-check", close: "S06:recon:action:close", reopen: "S06:recon:action:reopen",
};
const actionItems = runActionKinds.map((k) => actionItem[k]);

export const commandKind = {
  open: "reconciliation_open", lineAdd: "reconciliation_line_add", lineCheck: "reconciliation_line_check", close: "reconciliation_close", reopen: "reconciliation_complete",
} as const satisfies Record<RunActionKind | "open", string>;

export type Unavailable = "noRunRight" | "noExplainRight" | "voided" | "superseded" | "notOpen" | "notOpenOrClosed" | "notClosed" | "explained" | "basis" | "noLines" | "noDocument";
export type RunAction = { kind: RunActionKind; offer: true } | { kind: RunActionKind; offer: false; why: Unavailable };

const needs: Record<RunActionKind, "run" | "explain"> = { lineAdd: "explain", lineCheck: "explain", close: "run", reopen: "run" };

function blocked(kind: RunActionKind, d: LiveRun): Unavailable | null {
  if (d.state === "voided") return "voided";
  if (d.superseded) return "superseded";
  switch (kind) {
    case "lineAdd":
    case "close":
      return d.state === "open" ? null : "notOpen";
    case "lineCheck":
      if (d.state !== "open" && d.state !== "closed") return "notOpenOrClosed";
      if (!d.documentLink) return "noDocument";
      return d.lines > 0 ? null : "noLines";
    case "reopen":
      if (d.state !== "closed") return "notClosed";
      if (d.basis !== "provider_document") return "basis";
      return d.recorded.verdict === "unexplained" ? null : "explained";
  }
}

export function runActions(d: LiveRun, rights: Rights | null): RunAction[] {
  return runActionKinds.map((kind) => {
    if (rights && !rights[needs[kind]]) return { kind, offer: false, why: needs[kind] === "run" ? "noRunRight" : "noExplainRight" };
    const why = blocked(kind, d);
    return why ? { kind, offer: false, why } : { kind, offer: true };
  });
}

export type CommandRefusal = "stage" | "limit" | "busy" | "lineExists" | "openExists" | "checkConflict" | "invalid" | "";

export function commandRefusalOf(kind: RunActionKind | "open", e: unknown): CommandRefusal {
  if (!(e instanceof AdminError)) return "";
  if (e.failure === "stage") return "stage";
  if (e.failure === "refused") return "limit";
  if (e.failure === "busy") return "busy";
  if (e.failure === "conflict" && kind === "lineAdd") return "lineExists";
  if (e.failure === "conflict" && kind === "open") return "openExists";
  if (e.failure === "conflict" && kind === "lineCheck") return "checkConflict";
  if (e.failure === "invalid" && e.fields.length === 0) return "invalid";
  return "";
}

const runIdChars = "abcdefghijklmnopqrstuvwxyz0123456789";
export function suggestedRunId(random: (n: number) => number = (n) => Math.floor(Math.random() * n)): string {
  return "rc-" + Array.from({ length: 10 }, () => runIdChars[random(runIdChars.length)]).join("");
}
