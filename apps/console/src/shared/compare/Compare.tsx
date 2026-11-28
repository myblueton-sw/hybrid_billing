import type { ReactNode } from "react";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { words } from "./copy";
import { refusal, type Refusal, type Side } from "./compare-model";

export type CompareRow = Readonly<{ key: string; label: ReactNode; before: ReactNode | null; after: ReactNode | null; change?: ReactNode }>;

const refusalWords: Record<Refusal, keyof typeof words> = { "missing-revision": "missingRevision", "same-revision": "sameRevision", "other-scope": "otherScope" };

function stamp(l: Locale, iso: string): string | null {
  const d = new Date(iso);
  if (!iso || Number.isNaN(d.getTime())) return null;
  const tag = l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US";
  return new Intl.DateTimeFormat(tag, { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(d);
}

export function Compare({ l, before, after, rows, label, level = 3 }: { l: Locale; before: Side; after: Side; rows: readonly CompareRow[]; label?: string; level?: 3 | 4 | 5 }) {
  const refused = refusal(before, after);
  const Heading = `h${level}` as const;
  const side = (s: Side, key: string) => (
    <div key={key} className="compare-side" data-side={key}>
      <Heading>{s.label}</Heading>
      <dl className="compare-facts">
        <div><dt>{pick(l, words.revision)}</dt><dd>{s.revision.trim() ? <bdi dir="ltr" className="live-mono">{s.revision}</bdi> : pick(l, words.noChange)}</dd></div>
        <div><dt>{pick(l, words.readAt)}</dt><dd>{stamp(l, s.readAt) ? <bdi dir="ltr">{stamp(l, s.readAt)}</bdi> : pick(l, words.noChange)}</dd></div>
      </dl>
    </div>
  );
  const absent = <span className="compare-absent">{pick(l, words.absent)}</span>;
  return (
    <section className="compare" aria-label={label ?? pick(l, words.heading)} data-refused={refused ?? undefined}>
      <div className="compare-sides">{side(before, "before")}{side(after, "after")}</div>
      {refused ? (
        <p className="compare-refused" role="status">{pick(l, words[refusalWords[refused]])}</p>
      ) : rows.length === 0 ? (
        <p className="compare-empty">{pick(l, words.noRows)}</p>
      ) : (
        <div className="live-table compare-table">
          <table>
            <thead><tr><th scope="col">{pick(l, words.item)}</th><th scope="col">{before.label}</th><th scope="col">{after.label}</th><th scope="col">{pick(l, words.change)}</th></tr></thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.key}>
                  <th scope="row">{r.label}</th>
                  <td>{r.before ?? absent}</td>
                  <td>{r.after ?? absent}</td>
                  <td>{r.change ?? pick(l, words.noChange)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
