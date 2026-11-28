import type { Locale } from "../types";
import { Amount } from "../amount/Amount";
import { say } from "../amount/copy";
import { ranges, words } from "./copy";
import { totalsView, type Problem, type RangeTotal } from "./totals-model";

const problemWords: Record<Problem, keyof typeof words> = { "duplicate-currency": "duplicate", "currency-mismatch": "mismatch", "missing-currency": "missing", "repeated-range": "repeated" };

export function Totals({ l, totals, label, level = 3, decimalComma = false }: { l: Locale; totals: readonly RangeTotal[]; label?: string; level?: 2 | 3 | 4 | 5; decimalComma?: boolean }) {
  const view = totalsView(totals);
  const Heading = `h${level}` as const;
  const tag = l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US";
  return (
    <section className="totals" aria-label={label ?? say(l, words.heading)}>
      {view.separated && <p className="totals-separated">{say(l, words.notCombined)}</p>}
      {view.ranges.map(({ total, problems, lines }, i) => (
        <div key={total.range + i} className="totals-range" data-range={total.range} data-state={total.state}>
          <Heading>{say(l, ranges[total.range])}</Heading>
          {problems.includes("repeated-range") ? (
            <p className="totals-problem" role="status">{say(l, words.repeated)}</p>
          ) : total.state === "waiting" ? (
            <p className="totals-waiting" role="status">{say(l, words.waiting)}</p>
          ) : (
            <>
              <dl className="totals-facts">
                <div><dt>{say(l, words.rows)}</dt><dd><bdi dir="ltr">{new Intl.NumberFormat(tag).format(total.rows)}</bdi></dd></div>
                <div><dt>{say(l, words.revision)}</dt><dd><bdi dir="ltr">{total.revision}</bdi></dd></div>
                <div><dt>{say(l, words.audience)}</dt><dd><bdi dir="ltr">{total.audience}</bdi></dd></div>
              </dl>
              {problems.length > 0 ? (
                <p className="totals-problem" role="status">{say(l, words[problemWords[problems[0]]])}</p>
              ) : lines.length === 0 ? (
                <p className="totals-empty">{say(l, words.noLines)}</p>
              ) : (
                <ul className="totals-lines">
                  {lines.map((line) => <li key={line.currency}><Amount l={l} input={{ ...line.amount, currency: line.currency }} decimalComma={decimalComma} /></li>)}
                </ul>
              )}
            </>
          )}
        </div>
      ))}
    </section>
  );
}
