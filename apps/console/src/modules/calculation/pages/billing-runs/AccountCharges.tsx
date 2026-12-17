import type { Locale } from "../../../../shared/types";
import type { Explanation } from "./explain-api";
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
