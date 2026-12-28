import { LiveFilterForm } from "../../../../shared/controls/LiveFilterForm";
import { useEffect, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import type { Amount, OverviewData } from "../../collected-focus/api";
import { ProviderLabel, type ProviderNames } from "../../collected-focus/provider-label";
import { Missing } from "../../collected-focus/SourceValues";
import { fieldLabel } from "../../collected-focus/labels";
import { Money, MissingCount } from "./Sum";
import { count } from "./focus-values";
import { xc } from "./copy";

export const accountPage = 25;

export function Ident({ value }: { value: string }) {
  return /^\d+$/.test(value)
    ? <bdi dir="ltr" className="cx-ident cx-numeric">{value}</bdi>
    : <bdi dir="ltr" className="cx-ident" title={value}>{value}</bdi>;
}

function Line({ a, field, l }: { a: Amount; field: "billed_cost" | "effective_cost"; l: Locale }) {
  return (
    <>
      <Money value={a[field].coefficient} currency={a.currency} locale={l} />
      {a[field].missing > 0 && <> · <MissingCount count={a[field].missing} locale={l} /></>}
    </>
  );
}

function Lines({ amounts, render }: { amounts: Amount[]; render: (a: Amount) => ReactNode }) {
  return <>{amounts.map((a) => <div className="cx-money" key={a.currency}>{render(a)}</div>)}</>;
}

export default function Accounts({ data, names, locale: l, search: initial, onChange }: {
  data: OverviewData; names: ProviderNames; locale: Locale; search: string; onChange: (values: Record<string, string>, continuation?: boolean) => void;
}) {
  const [search, setSearch] = useState(initial);
  useEffect(() => setSearch(initial), [initial]);
  const tenants = [...new Set(data.accounts.map((a) => a.tenant))];
  const single = tenants.length === 1;
  const billed = xc.basisLabel(l, "billed_cost"), effective = xc.basisLabel(l, "effective_cost");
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
      <LiveFilterForm className="cx-search" role="search" onSubmit={(e) => { e.preventDefault(); onChange({ q: search.trim() }); }}>
        <label htmlFor="cx-account-search">{xc.search(l)}</label>
        <input id="cx-account-search" type="search" maxLength={128} value={search} onChange={(e) => setSearch(e.target.value)} />
        <span className="cx-muted"><bdi dir="ltr">{count(data.account_matches, l)} / {count(data.account_count, l)}</bdi></span>
      </LiveFilterForm>
      {single && <p className="cx-tenant-caption">{xc.tenantCaption(l, tenants[0])}</p>}
      <div className="cx-table-wrap" role="region" aria-label={xc.accountTable(l)} tabIndex={0}>
        <table className={single ? "cx-table cx-account-rows cx-one-tenant" : "cx-table cx-account-rows"}>
          <thead>
            <tr>
              <th scope="col" className="cx-col-tenant">{xc.tenant(l)}</th>
              <th scope="col" className="cx-col-provider">{xc.provider(l)}</th>
              <th scope="col" className="cx-col-account">{fieldLabel(l, "billing_account")}</th>
              <th scope="col" className="cx-col-sub">{fieldLabel(l, "sub_account")}</th>
              <th scope="col" className="cx-num cx-col-billed">{billed}</th>
              <th scope="col" className="cx-num cx-col-effective">{effective}</th>
              <th scope="col" className="cx-num cx-col-both">{xc.billedEffective(l)}</th>
              <th scope="col" className="cx-num cx-col-rows">{xc.rows(l)}</th>
            </tr>
          </thead>
          <tbody>
            {data.accounts.map((a) => (
              <tr key={a.id}>
                <td className="cx-col-tenant"><bdi>{a.tenant}</bdi></td>
                <td className="cx-col-provider"><ProviderLabel id={a.provider} names={names} /></td>
                <th scope="row" className="cx-col-account">
                  <button type="button" className="cx-link" aria-label={a.billing_account} onClick={() => onChange({ account: a.id, q: "" })}><Ident value={a.billing_account} /></button>
                </th>
                <td className="cx-col-sub" data-label={fieldLabel(l, "sub_account")}>{a.sub_account === null ? <Missing locale={l} /> : <Ident value={a.sub_account} />}</td>
                <td className="cx-num cx-col-billed"><Lines amounts={a.amounts} render={(v) => <Line a={v} field="billed_cost" l={l} />} /></td>
                <td className="cx-num cx-col-effective"><Lines amounts={a.amounts} render={(v) => <Line a={v} field="effective_cost" l={l} />} /></td>
                <td className="cx-num cx-col-both">
                  <Lines amounts={a.amounts} render={(v) => (
                    <>
                      <span className="cx-prefix">{xc.billedShort(l)}</span> <Line a={v} field="billed_cost" l={l} />
                      <span className="cx-sub"><span className="cx-prefix">{xc.effectiveShort(l)}</span> <Line a={v} field="effective_cost" l={l} /></span>
                    </>
                  )} />
                </td>
                <td className="cx-num cx-col-rows">
                  <span className="cx-wide-only">{count(a.rows, l)}</span>
                  <span className="cx-narrow-only">{xc.rowCount(l, count(a.rows, l))}</span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!total && <p role="status">{xc.noAccounts(l)}</p>}
      <nav className="cx-paging" aria-label={xc.accountPages(l)}>
        <span><bdi dir="ltr">{count(total ? offset + 1 : 0, l)}–{count(Math.min(offset + accountPage, total), l)} / {count(total, l)}</bdi></span>
        <Button blocked={offset === 0} onClick={() => page(Math.max(0, offset - accountPage))}>{xc.previous(l)}</Button>
        <Button blocked={next === null} onClick={() => next !== null && page(next)}>{xc.next(l)}</Button>
      </nav>
    </section>
  );
}
