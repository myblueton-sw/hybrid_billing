import type { ApprovalRecord } from "./contract";
import { DecisionError, submissionOf, type Preparation, type Receipt, type Submission } from "./decision-api";

export type BulkClient = { prepare(record: ApprovalRecord): Promise<Preparation>; submit(submission: Submission): Promise<Receipt> };
export type RowPhase = "waiting" | "checking" | "sending" | "approved" | "failed" | "unknown" | "not_sent";
export type RowOutcome = Readonly<{ id: string; phase: RowPhase; error: string }>;
export type BulkStage = "identity" | "running" | "done";
export type BulkUpdate = Readonly<{ stage: BulkStage; rows: readonly RowOutcome[] }>;
export type BulkDeps = {
  client: BulkClient;
  stepUp?: () => Promise<boolean>;
  sleep?: (ms: number) => Promise<void>;
  now?: () => number;
  gap?: number;
  signal?: AbortSignal;
};

export const commandGap = 1000;

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

export function pacer(gap: number, now: () => number, sleep: (ms: number) => Promise<void>) {
  let last = Number.NEGATIVE_INFINITY;
  return async () => {
    const left = last + gap - now();
    if (left > 0) await sleep(left);
    last = now();
  };
}

const codeOf = (error: unknown) => (error instanceof DecisionError ? error.code : "service_unavailable");

export async function runBulk(records: readonly ApprovalRecord[], rationale: string, deps: BulkDeps, onUpdate: (u: BulkUpdate) => void = () => {}): Promise<BulkUpdate> {
  const rows: RowOutcome[] = records.map((r) => Object.freeze({ id: r.id, phase: "waiting" as RowPhase, error: "" }));
  let stage: BulkStage = "identity";
  const emit = () => onUpdate(Object.freeze({ stage, rows: Object.freeze([...rows]) }));
  const set = (i: number, phase: RowPhase, error = "") => { rows[i] = Object.freeze({ id: rows[i].id, phase, error }); emit(); };
  const finish = (error: string) => {
    for (let i = 0; i < rows.length; i++) if (["waiting", "checking", "sending"].includes(rows[i].phase)) rows[i] = Object.freeze({ id: rows[i].id, phase: "not_sent", error });
    stage = "done";
    emit();
    return Object.freeze({ stage, rows: Object.freeze([...rows]) });
  };
  emit();
  if (deps.stepUp) {
    let confirmed = false;
    try { confirmed = await deps.stepUp(); } catch { confirmed = false; }
    if (!confirmed) return finish("reauthentication_declined");
  }
  stage = "running";
  emit();
  const pace = pacer(deps.gap ?? commandGap, deps.now ?? Date.now, deps.sleep ?? wait);
  for (let i = 0; i < records.length; i++) {
    if (deps.signal?.aborted) return finish("stopped");
    set(i, "checking");
    let preparation: Preparation;
    try {
      await pace();
      if (deps.signal?.aborted) return finish("stopped");
      preparation = await deps.client.prepare(records[i]);
    } catch (error) {
      set(i, "failed", codeOf(error));
      continue;
    }
    if (preparation.approve !== "eligible") {
      set(i, "failed", preparation.approve);
      continue;
    }
    let submission: Submission;
    try {
      submission = submissionOf(preparation, "approve", rationale, "");
    } catch (error) {
      set(i, "failed", codeOf(error));
      continue;
    }
    if (deps.signal?.aborted) return finish("stopped");
    set(i, "sending");
    try {
      await pace();
      if (deps.signal?.aborted) return finish("stopped");
      await deps.client.submit(submission);
      set(i, "approved");
    } catch (error) {
      const unknown = !(error instanceof DecisionError) || error.effect === "unknown";
      set(i, unknown ? "unknown" : "failed", codeOf(error));
    }
  }
  return finish("");
}

export function tally(rows: readonly RowOutcome[]) {
  const n = (p: RowPhase) => rows.filter((r) => r.phase === p).length;
  return { approved: n("approved"), failed: n("failed"), unknown: n("unknown"), notSent: n("not_sent"), done: rows.filter((r) => !["waiting", "checking", "sending"].includes(r.phase)).length };
}
