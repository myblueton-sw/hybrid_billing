import type { Locale } from "../../../../shared/types";
import type { Amount, Basis, OverviewData } from "../../collected-focus/api";
import { ProviderLabel, type ProviderNames } from "../../collected-focus/provider-label";
import { Money, MissingCount } from "./Sum";
import { count } from "./focus-values";
import { xc } from "./copy";

function Measure({ a, basis, l }: { a: Amount; basis: Basis; l: Locale }) {
  return (
    <>
      <Money value={a[basis].coefficient} currency={a.currency} locale={l} />
      {a[basis].missing > 0 && <small className="cx-sub"><MissingCount count={a[basis].missing} locale={l} /></small>}
    </>
  );
}

export default function Providers({ data, basis, names, locale: l, onProvider }: {
  data: OverviewData; basis: Basis; names: ProviderNames; locale: Locale; onProvider: (id: string) => void;
}) {
  const label = xc.basisLabel(l, basis);
  const rows = data.providers.flatMap(p => p.amounts.map(a => ({ provider: p.provider, a })));
  const peak = new Map<string, bigint>();
  for (const {a} of rows) {
    const value = BigInt(a[basis].coefficient ?? "0");
    if (value > (peak.get(a.currency) ?? 0n)) peak.set(a.currency, value);
  }
  rows.sort((x,y) => {
    if (x.a.currency !== y.a.currency) return x.a.currency.localeCompare(y.a.currency);
    const left = x.a[basis].coefficient, right = y.a[basis].coefficient;
    if (left === null || right === null) return left === right ? 0 : left === null ? 1 : -1;
    return BigInt(left) === BigInt(right) ? 0 : BigInt(left) > BigInt(right) ? -1 : 1;
  });
  return (
    <section className="src-box cx-providers" aria-labelledby="cx-providers-title">
      <header className="cx-head">
        <h2 id="cx-providers-title">{xc.composition(l)}</h2>
        <span className="cx-muted">{label}</span>
      </header>
      <div className="cx-table-wrap" role="region" aria-label={xc.compositionTable(l)} tabIndex={0}>
        <table className="cx-table">
          <thead>
            <tr><th scope="col" className="cx-provider-col">{xc.provider(l)}</th><th scope="col" className="cx-num">{label}</th><th scope="col" className="cx-num">{xc.rows(l)}</th></tr>
          </thead>
          <tbody>
            {data.amounts.map((a) => (
              <tr className="cx-subtotal" key={a.currency}>
                <th scope="row">{xc.total(l, a.currency)}</th>
                <td className="cx-num" data-label={label}><Measure a={a} basis={basis} l={l} /></td>
                <td className="cx-num" data-label={xc.rows(l)}>{count(a.rows, l)}</td>
              </tr>
            ))}
            {rows.map(({provider, a}) => {
              const value = BigInt(a[basis].coefficient ?? "0");
              const max = peak.get(a.currency);
              return (
                <tr key={provider + a.currency}>
                  <th scope="row">
                    <div className="cost-driver">
                    <button type="button" className="cx-link" onClick={() => onProvider(provider)}>
                      <ProviderLabel id={provider} names={names} />
                    </button>
                    {max !== undefined && max > 0n && value > 0n && !a[basis].missing && <span aria-hidden="true" className="cost-magnitude"><span style={{inlineSize: String(value * 10000n / max / 100n) + "%"}} /></span>}
                    </div>
                  </th>
                  <td className="cx-num" data-label={label}><Measure a={a} basis={basis} l={l} /></td>
                  <td className="cx-num" data-label={xc.rows(l)}>{count(a.rows, l)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </section>
  );
}
