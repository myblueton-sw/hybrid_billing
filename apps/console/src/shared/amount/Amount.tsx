import type { Locale } from "../types";
import { ValueMark } from "../state-view/ValueMark";
import { say, words } from "./copy";
import { amountText, type AmountInput } from "./amount-model";

export function Amount({ l, input, decimalComma = false }: { l: Locale; input: AmountInput; decimalComma?: boolean }) {
  const t = amountText(input, l, decimalComma);
  return (
    <span className="amount" data-note={t.notes.join(" ") || undefined}>
      <span className={t.meaningMissing ? "amount-meaning amount-missing" : "amount-meaning"}>{t.meaning}</span>
      {t.basis && <span className="amount-basis">{t.basis}</span>}
      <span className="amount-figure">
        <bdi dir="ltr" className={t.currencyMissing ? "amount-missing" : "amount-currency"}>{t.currency}</bdi>{" "}
        {t.mark ? <ValueMark l={l} value={{ mark: t.mark }} /> : t.verifiedBasis ? <ValueMark l={l} value={{ mark: "verified-zero", value: t.display, basis: t.verifiedBasis }} /> : <bdi dir="ltr" className="amount-value">{t.display}</bdi>}
      </span>
      {t.notes.map((n, i) => (
        <span key={n} className="amount-note" data-kind={n} role={n === "mismatch" ? "alert" : undefined}>{t.noteTexts[i]}</span>
      ))}
      {t.conversion && ("line" in t.conversion ? <span className="amount-conversion">{t.conversion.line.map((part) => <bdi key={part} dir="ltr">{part}</bdi>)}</span> : <span className="amount-conversion amount-missing">{t.conversion.missing}</span>)}
      {t.exact && (
        <details className="amount-exact">
          <summary>{say(l, words.showExact)}</summary>
          <bdi dir="ltr">{t.exact}</bdi>
        </details>
      )}
    </span>
  );
}
