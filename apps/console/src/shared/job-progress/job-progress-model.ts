import { partialBalanced, type Counts, type JobState } from "../state-view/vocabulary";

export type Progress =
  | { denominator: "fixed"; counts: Counts }
  | { denominator: "open"; processed: number; files?: number; watermark?: string };

export type Cancel =
  | { kind: "none" }
  | { kind: "requested" }
  | { kind: "accepted"; cancelled: number; stopping: number; applied: number };

export type JobInput = { id: string; state: JobState; stage?: string; progress: Progress; resumable?: string; cancel?: Cancel };

export type JobView = {
  balanced: boolean;
  done: number | null;
  cancelShown: boolean;
};

const whole = (n: number) => Number.isInteger(n) && n >= 0;

export function jobView(job: JobInput): JobView {
  const p = job.progress;
  if (p.denominator === "open") {
    const balanced = whole(p.processed) && (p.files === undefined || whole(p.files));
    return { balanced, done: null, cancelShown: balanced && cancelFits(job.cancel, null) };
  }
  const c = p.counts;
  const balanced = [c.targets, c.succeeded, c.held, c.failed, c.unprocessed].every(whole) && partialBalanced(c);
  return { balanced, done: balanced ? c.targets - c.unprocessed : null, cancelShown: balanced && cancelFits(job.cancel, c) };
}

function cancelFits(cancel: Cancel | undefined, c: Counts | null): boolean {
  if (!cancel || cancel.kind !== "accepted") return true;
  if (![cancel.cancelled, cancel.stopping, cancel.applied].every(whole)) return false;
  return c === null || (cancel.cancelled + cancel.stopping <= c.unprocessed && cancel.applied <= c.targets - c.unprocessed);
}
