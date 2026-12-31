import type { ArtifactRow, Refused, SheetRow, Subject } from "./api";
import { idPattern } from "../../../../shared/preservation/model";

export const verifyAttemptLimit = 5;
export const intakeSections = ["imports", "quarantine", "completeness", "extraction"] as const;
export type IntakeSection = (typeof intakeSections)[number];

export function intakeSectionOf(view: string): IntakeSection {
  return (intakeSections as readonly string[]).includes(view) ? (view as IntakeSection) : "imports";
}

export function subjectOf(params: URLSearchParams): Subject | null {
  const s = { provider: params.get("provider") ?? "", scope: params.get("scope") ?? "", period: params.get("period") ?? "" };
  return validSubject(s) ? s : null;
}

export const validPeriod = (period: string) => /^\d{4}-(0[1-9]|1[0-2])$/.test(period);

export function validSubject(s: Subject): boolean {
  return idPattern.test(s.provider) && idPattern.test(s.scope) && validPeriod(s.period);
}

export function sameSubject(a: Subject | null, b: Subject | null): boolean {
  return !!a && !!b && a.provider === b.provider && a.scope === b.scope && a.period === b.period;
}

export type FileActions = { abandon: boolean; retire: boolean; reattach: boolean; verify: boolean; download: boolean };

export function fileActions(a: Pick<ArtifactRow, "role" | "state" | "unavailable" | "verified">): FileActions {
  const original = a.role === "original";
  return {
    abandon: a.state === "staging",
    retire: a.state === "sealed",
    reattach: original && a.unavailable,
    verify: a.role === "derived" && !a.verified && a.state !== "abandoned" && a.state !== "retired",
    download: original && !a.unavailable,
  };
}

export type CheckState = "passed" | "failed" | "not_run" | "found";

export function checksOf(a: Pick<ArtifactRow, "scan" | "syntax" | "bodies">): [CheckState, CheckState, CheckState] {
  const one = (v: string): CheckState => (v === "passed" ? "passed" : v === "found" ? "found" : v === "not_run" ? "not_run" : "failed");
  return [one(a.scan), one(a.syntax), one(a.bodies)];
}

export const amountPattern = /^-?\d{1,30}(\.\d{1,30})?$/;
export const currencyPattern = /^[A-Z]{3}$/;

export type Entry = { amount: string; currency: string };
export type EntryProblem = { key: string; field: "amount" | "currency" };

export function entryProblems(rows: SheetRow[], entered: Record<string, Entry>): EntryProblem[] {
  const out: EntryProblem[] = [];
  for (const row of rows) {
    const e = entered[row.key] ?? { amount: "", currency: "" };
    if (!amountPattern.test(e.amount.trim())) out.push({ key: row.key, field: "amount" });
    if (!currencyPattern.test(e.currency.trim())) out.push({ key: row.key, field: "currency" });
  }
  return out;
}

export function entriesOf(rows: SheetRow[], entered: Record<string, Entry>): string {
  return rows.map((row) => `${row.key}=${(entered[row.key]?.amount ?? "").trim()}:${(entered[row.key]?.currency ?? "").trim()}`).join(";");
}

export function totalsProblem(text: string): boolean {
  const seen = new Set<string>();
  const parts = text.split(",").map((p) => p.trim());
  if (parts.length === 0 || parts.some((p) => !p)) return true;
  for (const part of parts) {
    const [currency, amount, extra] = part.split("=");
    if (extra !== undefined || !currencyPattern.test(currency ?? "") || !amountPattern.test(amount ?? "") || seen.has(currency)) return true;
    seen.add(currency);
  }
  return false;
}

export function refusalFor(refusals: Refused[], digest: string): Refused | null {
  let found: Refused | null = null;
  for (const r of refusals) if (r.digest === digest && (!found || r.at > found.at)) found = r;
  return found;
}

export function mib(bytes: number): number {
  return Math.floor(bytes / (1024 * 1024));
}

export type IntakeFailure = { failure: string; fields: string[]; code: string };

export function outcomeCode(command: string, e: IntakeFailure): string {
  const kind = command.replace(/^intake\./, "");
  if (e.failure === "invalid" && e.fields.includes("upload")) return "upload";
  if (e.failure === "self") return kind === "source_publish" ? "self_publish" : kind === "extraction_verify" ? "self_verify" : "self_approve";
  if (e.failure === "approval_stale") return kind === "source_publish" ? "manifest_changed" : kind.endsWith("_approve") ? "stale_proposal" : "";
  if (e.failure === "stage") {
    const stage: Record<string, string> = {
      source_publish: "publish_stage", extraction_verify: "verify_stage", source_reattach: "reattach_stage", source_upload: "upload_stage", source_abandon: "abandon_stage",
      source_retire_propose: "retire_stage", source_revision_withdraw_propose: "withdraw_stage", source_retire_approve: "approve_stage", source_revision_withdraw_approve: "approve_stage",
    };
    return stage[kind] ?? "";
  }
  if (e.failure === "refused") return kind === "extraction_verify" ? "verify_refused" : kind === "source_upload" || kind === "source_reattach" ? "upload_limit" : "";
  return "";
}

const bidiControls = new Set([0x202a, 0x202b, 0x202c, 0x202d, 0x202e, 0x2066, 0x2067, 0x2068, 0x2069, 0x200e, 0x200f, 0x061c]);

export function safeText(text: string): string {
  let out = text !== "" && "=+-@\t\r".includes(text[0]) ? "'" : "";
  for (const ch of text) {
    const code = ch.codePointAt(0) ?? 0;
    out += bidiControls.has(code) ? "\\u" + code.toString(16).toUpperCase().padStart(4, "0") : ch;
  }
  return out;
}
