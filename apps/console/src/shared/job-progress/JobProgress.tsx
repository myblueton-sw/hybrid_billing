import type { Locale } from "../types";
import { facts, misc, pick } from "../state-view/copy";
import { states, words } from "./copy";
import { jobView, type JobInput } from "./job-progress-model";

const fill = (text: string, values: Record<string, string>) => text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");

export function JobProgress({ l, job, label }: { l: Locale; job: JobInput; label?: string }) {
  const view = jobView(job);
  const tag = l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US";
  const n = (v: number) => new Intl.NumberFormat(tag).format(v);
  const p = job.progress;
  return (
    <section className="job-progress" aria-label={label ?? pick(l, words.job)} data-state={job.state}>
      <dl className="job-progress-facts">
        <div><dt>{pick(l, words.job)}</dt><dd><bdi dir="ltr">{job.id}</bdi></dd></div>
        <div><dt>{pick(l, words.state)}</dt><dd>{pick(l, states[job.state])}</dd></div>
        <div><dt>{pick(l, words.stage)}</dt><dd>{job.stage || pick(l, misc.missing)}</dd></div>
        {job.resumable && <div><dt>{pick(l, words.resumable)}</dt><dd><bdi dir="ltr">{job.resumable}</bdi></dd></div>}
      </dl>
      {p.denominator === "fixed" ? (
        view.balanced ? (
          <>
            <p className="job-progress-line" role="status">{fill(pick(l, words.processedOfTotal), { done: n(view.done ?? 0), total: n(p.counts.targets) })}</p>
            <dl className="job-progress-counts">
              {(["targets", "succeeded", "held", "failed", "unprocessed"] as const).map((k) => <div key={k}><dt>{pick(l, facts[k])}</dt><dd><bdi dir="ltr">{n(p.counts[k])}</bdi></dd></div>)}
            </dl>
          </>
        ) : (
          <p className="job-progress-problem" role="status">{pick(l, misc.unbalanced)}</p>
        )
      ) : (
        <>
          <p className="job-progress-line" role="status">{pick(l, words.openTotal)}</p>
          {!view.balanced && <p className="job-progress-problem" role="status">{pick(l, words.openOff)}</p>}
          {view.balanced && (
            <dl className="job-progress-counts">
              <div><dt>{pick(l, words.processed)}</dt><dd><bdi dir="ltr">{n(p.processed)}</bdi></dd></div>
              {p.files !== undefined && <div><dt>{pick(l, words.files)}</dt><dd><bdi dir="ltr">{n(p.files)}</bdi></dd></div>}
              {p.watermark && <div><dt>{pick(l, words.watermark)}</dt><dd><bdi dir="ltr">{p.watermark}</bdi></dd></div>}
            </dl>
          )}
        </>
      )}
      {job.cancel?.kind === "requested" && <p className="job-progress-cancel" role="status">{pick(l, words.cancelRequested)}</p>}
      {job.cancel?.kind === "accepted" && (
        <div className="job-progress-cancel" role="status">
          <p>{pick(l, words.cancelAccepted)}</p>
          {view.cancelShown ? (
            <dl className="job-progress-counts">
              <div><dt>{pick(l, words.cancelledItems)}</dt><dd><bdi dir="ltr">{n(job.cancel.cancelled)}</bdi></dd></div>
              <div><dt>{pick(l, words.stopping)}</dt><dd><bdi dir="ltr">{n(job.cancel.stopping)}</bdi></dd></div>
              <div><dt>{pick(l, words.applied)}</dt><dd><bdi dir="ltr">{n(job.cancel.applied)}</bdi></dd></div>
            </dl>
          ) : (
            <p className="job-progress-problem">{pick(l, words.cancelCountsOff)}</p>
          )}
        </div>
      )}
    </section>
  );
}
