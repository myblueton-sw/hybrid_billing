import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { groupDigits } from "./explain-model";
import { ChargeCell } from "./ExplainParts";
import type { Explanation, Line } from "./explain-api";
import { x } from "./explain-copy";
import { c } from "./runs-copy";
import { Amount, MoneyLines } from "./RunParts";

function ServiceList({ l, names }: { l: Locale; names: string[] }) {
  if (!names.length) return <span className="b08r-muted">{x(l, "notGiven")}</span>;
  const renderNames = (values: string[]) => values.map((name, i) => <span key={i}>{i > 0 && " · "}<bdi>{name}</bdi></span>);
  return (
    <div className="b08x-services">
      {renderNames(names.slice(0, 3))}
      {names.length > 3 && <details>
        <summary>{x(l, "moreServices", { count: names.length - 3 })}</summary>
        {renderNames(names.slice(3))}
      </details>}
    </div>
  );
}

export function AccountCharges({ l, data, exact }: { l: Locale; data: Explanation; exact: boolean }) {
  const layers = new Map(data.layers.map((layer) => [layer.candidate, layer]));
  return (
    <section className="b08x-accounts-view" aria-labelledby="b08x-charge-title">
      <div className="b08x-charge-total">
        <h2 id="b08x-charge-title">{c.colCharge(l)}</h2>
        <MoneyLines l={l} money={data.top.charge} exact={exact} />
      </div>
      {data.top.candidates.length > 0 && <>
        <h3>{x(l, "accountAmounts")}</h3>
        <div className="b08x-account-row b08x-account-labels" aria-hidden="true">
          <span>{x(l, "providerAccount")}</span><span>{x(l, "sourceServices")}</span><span>{c.colCharge(l)}</span>
        </div>
        <ul>
          {data.top.candidates.map((item) => {
            const layer = layers.get(item.id);
            return (
              <li key={item.id} className="b08x-account-row">
                <div>
                  <span className="sr-only">{x(l, "providerAccount")}</span>
                  <strong><bdi>{layer?.providerName || layer?.provider || x(l, "notGiven")}</bdi></strong>
                  {layer?.account && <bdi className="b08r-muted" dir="ltr">{layer.account}</bdi>}
                </div>
                <div>
                  <span className="sr-only">{x(l, "sourceServices")}</span>
                  <ServiceList l={l} names={layer?.services ?? []} />
                </div>
                <div>
                  <span className="sr-only">{c.colCharge(l)}</span>
                  <Amount amount={item.total} currency={item.currency} exact={exact} />
                </div>
              </li>
            );
          })}
        </ul>
        <p className="b08r-muted">{x(l, "amountNote")}</p>
      </>}
    </section>
  );
}

export function ProductCharges({ l, data, items, exact, hasMore, more, moreFailed, onMore }: {
  l: Locale; data: Explanation; items: readonly Line[]; exact: boolean; hasMore: boolean; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  if (data.withheld || !data.lines) return null;
  const totals = data.lines.totals;
  if (!items.length && !totals.unattached.length && !hasMore) return null;
  const charged = (line: Line) => !line.excluded && line.charges.length > 0;
  const rows = [...items.filter(charged), ...items.filter((line) => !charged(line))];
  return (
    <section className="product-charges" aria-labelledby="product-charges-heading">
      <h3 id="product-charges-heading">{x(l, "productCharges")}</h3>
      <p className="b08r-muted">{x(l, "lineScope")}</p>
      <p className="b08r-count" role="status">{x(l, "shownOf", { shown: items.length, listed: totals.listed })}</p>
      {totals.unattached.length > 0 && <p>{x(l, "totalsFees")} <MoneyLines l={l} money={totals.unattached} exact={exact} /></p>}
      {rows.length > 0 && <>
        <div className="product-charge-row product-charge-labels" aria-hidden="true">
          <span>{x(l, "colService")}</span><span>{x(l, "colAccount")}</span><span>{x(l, "colQuantity")}</span><span>{x(l, "colCharge")}</span>
        </div>
        <ul tabIndex={0} aria-labelledby="product-charges-heading">
          {rows.map((line) => (
            <li key={line.candidate + "|" + line.id} className="product-charge-row">
              <div>
                <strong><bdi>{line.productName || line.service || line.sku || x(l, "notGiven")}</bdi></strong>
                {line.productName && line.service && line.productName !== line.service && <bdi className="b08r-muted">{line.service}</bdi>}
              </div>
              <div><span className="sr-only">{x(l, "colAccount")}</span><bdi dir="ltr">{line.account || x(l, "notGiven")}</bdi></div>
              <div><span className="product-qty">{x(l, "colQuantity")} </span><bdi dir="ltr">{line.quantity ? groupDigits(line.quantity) : x(l, "notGiven")}</bdi></div>
              <div><span className="sr-only">{x(l, "colCharge")}</span><ChargeCell l={l} line={line} exact={exact} /></div>
            </li>
          ))}
        </ul>
      </>}
      {!totals.complete && <p>{x(l, "totalsIncomplete")}</p>}
      {moreFailed && <p role="alert">{x(l, "moreFailed")}</p>}
      {hasMore && <Button busy={more} onClick={onMore}>{x(l, "moreLines")}</Button>}
    </section>
  );
}
