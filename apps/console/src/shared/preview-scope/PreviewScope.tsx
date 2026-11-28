import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { words } from "./copy";
import { previewView, type PreviewInput } from "./preview-scope-model";

const fill = (text: string, values: Record<string, string>) => text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");

export function PreviewScope({ l, preview, label }: { l: Locale; preview: PreviewInput; label?: string }) {
  const view = previewView(preview);
  const tag = l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US";
  const n = (v: number) => new Intl.NumberFormat(tag).format(v);
  const line = view.line;
  const result =
    line.kind === "not-run" ? pick(l, words.notRun)
    : line.kind === "running" ? fill(pick(l, words.running), { checked: n(line.checked) })
    : line.kind === "passed" ? fill(pick(l, words.passed), { total: n(line.total) })
    : line.kind === "failed" ? fill(pick(l, words.failed), { failed: n(line.failed), checked: n(line.checked) })
    : line.kind === "incomplete" ? fill(pick(l, words.incomplete), { checked: n(line.checked), total: n(line.total) })
    : pick(l, words.countsOff);
  return (
    <section className="preview-scope" aria-label={label ?? pick(l, words.heading)} data-check={line.kind}>
      {view.valid && (
        <p className="preview-scope-sample">
          {preview.total === null ? fill(pick(l, words.sampleOpen), { shown: n(preview.shown) }) : fill(pick(l, words.sample), { shown: n(preview.shown), total: n(preview.total) })}
        </p>
      )}
      <p className="preview-scope-note">{pick(l, words.sampleNote)}</p>
      <p className="preview-scope-check" role="status"><span className="preview-scope-label">{pick(l, words.check)}:</span> {result}</p>
    </section>
  );
}
