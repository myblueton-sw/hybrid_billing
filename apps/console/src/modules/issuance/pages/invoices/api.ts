import { AdminError } from "../../../../service/admin";
import { DraftError, type Page, type Summary } from "../approval-inbox/drafts/contract";
import type { Inspection, Line } from "../approval-inbox/drafts/inspection";
import { loadRun, Malformed, type Reader, type Row, type Run } from "../../../calculation/pages/billing-runs/runs-api";
import { problemOf as runProblemOf, type Problem } from "../../../calculation/pages/billing-runs/runs-read";

export type { Problem, Reader, Row, Run, Summary, Inspection, Line };

export type DraftReader = {
  list(after?: string, snapshot?: string): Promise<Page<Summary>>;
  inspect(draft: string, after?: string, snapshot?: string): Promise<Inspection>;
};

export type Documents = { rows: Summary[]; count: number; snapshot: string };

export const maxListPages = 10;
export const maxRunPages = 5;

const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
export const validId = (v: string) => idForm.test(v);

export async function loadDocuments(client: DraftReader): Promise<Documents> {
  const first = await client.list();
  const rows = [...first.rows];
  let next = first.next;
  let pages = 1;
  while (next) {
    if (pages >= maxListPages) throw new DraftError("invalid_draft_response");
    const page = await client.list(next, first.snapshot);
    rows.push(...page.rows);
    next = page.next;
    pages++;
  }
  if (rows.length !== first.count || new Set(rows.map((r) => r.draft)).size !== rows.length) throw new DraftError("invalid_draft_response");
  return { rows, count: first.count, snapshot: first.snapshot };
}

export type RunRead =
  | { kind: "loaded"; run: Run; rows: Row[]; partial: boolean }
  | { kind: "missing" }
  | { kind: "denied" }
  | { kind: "failed"; code: string };

export async function loadRunRows(reader: Reader, period: string): Promise<RunRead> {
  try {
    const first = await loadRun(reader, period);
    const rows = [...first.rows];
    let next = first.next;
    let pages = 1;
    while (next && pages < maxRunPages) {
      const page = await loadRun(reader, period, next);
      rows.push(...page.rows);
      next = page.next;
      pages++;
    }
    return { kind: "loaded", run: first.run, rows, partial: !!next };
  } catch (error) {
    const p = runProblemOf(error);
    if (p.kind === "missing") return { kind: "missing" };
    if (p.kind === "denied" || p.kind === "signed-out") return { kind: "denied" };
    return { kind: "failed", code: p.code };
  }
}

export function problemOf(error: unknown): Problem {
  if (error instanceof DraftError) {
    if (error.code === "permission_denied" || error.code === "scope_denied") return { kind: "denied", error };
    if (error.code === "unauthenticated" || error.code === "session_changed") return { kind: "signed-out" };
    if (error.code === "evidence_stale") return { kind: "missing" };
    return { kind: "failed", code: error.code };
  }
  if (error instanceof AdminError || error instanceof Malformed) return runProblemOf(error);
  return { kind: "failed", code: "unavailable" };
}

export async function loadLines(client: DraftReader, first: Inspection): Promise<Inspection> {
  if (!first.next) return first;
  const more = await client.inspect(first.draft, first.next, first.snapshot);
  return { ...more, lines: [...first.lines, ...more.lines] };
}
