import { useEffect, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import type { OverviewData } from "../../collected-focus/api";
import { ProviderLabel, type ProviderNames } from "../../collected-focus/provider-label";
import { SourceText } from "../../collected-focus/SourceValues";
import { fieldLabel } from "../../collected-focus/labels";
import Sum, { MissingCount } from "./Sum";
import { xc } from "./copy";

export const accountPage = 25;

export default function Accounts({ data, names, locale: l, search: initial, onChange }: {
  data: OverviewData; names: ProviderNames; locale: Locale; search: string; onChange: (values: Record<string, string>, continuation?: boolean) => void;
}) {
  const [search, setSearch] = useState(initial);
  useEffect(() => setSearch(initial), [initial]);
  const heads = [xc.tenant(l), xc.provider(l), fieldLabel(l, "billing_account"), fieldLabel(l, "sub_account"), xc.billedEffective(l), xc.rows(l)];
  const offset = data.account_after, total = data.account_matches, next = data.next_account_after;
  const page = (value: number) => onChange({ account_after: String(value), snapshot: data.snapshot }, true);
  return (
    <section className="src-box cx-accounts" aria-labelledby="cx-accounts-title">
      <header className="cx-head">
        <div>
          <h2 id="cx-accounts-title">{xc.accounts(l)}</h2>
          <p className="cx-muted">{xc.accountsNote(l)}</p>
        </div>
        {data.selection.account && <Button onClick={() => onChange({ account: "" })}>{xc.clearAccount(l)}</Button>}
      </header>
      <form className="cx-search" role="search" onSubmit={(e) => { e.preventDefault(); onChange({ q: search.trim() }); }}>
        <label htmlFor="cx-account-search">{xc.search(l)}</label>
        <input id="cx-account-search" type="search" maxLength={128} value={search} onChange={(e) => setSearch(e.target.value)} />
        <Button type="submit">{xc.searchAction(l)}</Button>
        <span className="cx-muted"><bdi dir="ltr">{data.account_matches} / {data.account_count}</bdi></span>
      </form>
      <div className="cx-table-wrap" role="region" aria-label={xc.accountTable(l)} tabIndex={0}>
        <table className="cx-table cx-account-rows">
          <thead><tr>{heads.map((h, i) => <th key={h} scope="col" className={i >= 4 ? "cx-num" : undefined}>{h}</th>)}</tr></thead>
          <tbody>
            {data.accounts.map((a) => (
              <tr key={a.id}>
                <td data-label={heads[0]}><bdi>{a.tenant}</bdi></td>
                <td data-label={heads[1]}><ProviderLabel id={a.provider} names={names} /></td>
                <th scope="row" data-label={heads[2]}>
                  <button type="button" className="cx-link cx-id" onClick={() => onChange({ account: a.id, q: "" })}><bdi dir="ltr">{a.billing_account}</bdi></button>
                </th>
                <td data-label={heads[3]} className="cx-id"><SourceText value={a.sub_account} locale={l} /></td>
                <td data-label={heads[4]} className="cx-num">
                  {a.amounts.map((v) => (
                    <div className="cx-money" key={v.currency}>
                      <Sum value={v.billed_cost.coefficient} currency={v.currency} locale={l} />
                      {v.billed_cost.missing > 0 && <> · <MissingCount count={v.billed_cost.missing} locale={l} /></>}
                      <small className="cx-sub">
                        <Sum value={v.effective_cost.coefficient} currency={v.currency} locale={l} />
                        {v.effective_cost.missing > 0 && <> · <MissingCount count={v.effective_cost.missing} locale={l} /></>}
                      </small>
                    </div>
                  ))}
                </td>
                <td data-label={heads[5]} className="cx-num">{a.rows}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!total && <p role="status">{xc.noAccounts(l)}</p>}
      <nav className="cx-paging" aria-label={xc.accountPages(l)}>
        <span><bdi dir="ltr">{total ? offset + 1 : 0}–{Math.min(offset + accountPage, total)} / {total}</bdi></span>
        <Button blocked={offset === 0} onClick={() => page(Math.max(0, offset - accountPage))}>{xc.previous(l)}</Button>
        <Button blocked={next === null} onClick={() => next !== null && page(next)}>{xc.next(l)}</Button>
      </nav>
    </section>
  );
}
