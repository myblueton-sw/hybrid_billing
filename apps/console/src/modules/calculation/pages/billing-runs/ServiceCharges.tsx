import type { Locale } from "../../../../shared/types";
import type { Explanation } from "./explain-api";
import { x } from "./explain-copy";
import { groupDigits } from "./explain-model";
import { Amount, MoneyLines } from "./RunParts";
import type { Provider } from "./service-charges";

const oracleLabels = new Map([
  ["COMPUTE", "Compute"],
  ["OPENSEARCH", "OpenSearch"],
  ["OKE_CONTROL_PLANE", "OKE Control Plane"],
  ["IDENTITY_AND_ACCESS_MANAGEMENT", "Identity and Access Management"],
  ["ORACLE_STREAMING_SERVICE", "Oracle Streaming Service"],
]);

function serviceLabel(provider: string, name: string) {
  return provider === "Oracle" ? oracleLabels.get(name) ?? name : name;
}

export function ServiceCharges({ l, data, providers, exact }: {
  l: Locale; data: Explanation; providers: Provider[]; exact: boolean;
}) {
  if (data.withheld || !data.lines) return null;
  const fees = data.lines.totals.unattached;
  const adjustment = data.unattached.length === 1 ? data.unattached[0] : null;
  const discount = adjustment?.kind === "discount" && fees.length === 1 && fees[0].currency === adjustment.currency
    && fees[0].amount === adjustment.amount ? adjustment : null;
  const matches = discount && data.lines.totals.complete ? providers.flatMap(p => p.services.filter(s =>
    s.entries.some(({ line }) => line.candidate === discount.candidate && line.charges.some(c => c.rule === discount.rule))
  ).map(s => serviceLabel(p.name, s.name))) : [];
  const label = l === "ko" ? "계약 할인" : l === "ar" ? "خصم العقد" : "Contract discount";
  if (!providers.length && !fees.length) return null;
  return (
    <section className="service-statement" aria-labelledby="service-statement-title">
      <h2 id="service-statement-title">{x(l, "serviceSummary")}</h2>
      {providers.map((provider) => (
        <section key={provider.key} className="statement-provider">
          <h3>
            <bdi>{provider.name || x(l, "notGiven")}</bdi>
            <Amount amount={provider.amount} currency={provider.currency} exact={exact} />
          </h3>
          {provider.services.map((service) => (
            <details key={service.key}>
              <summary>
                <bdi>{serviceLabel(provider.name, service.name) || x(l, "notGiven")}</bdi>
                <Amount amount={service.amount} currency={service.currency} exact={exact} />
              </summary>
              <ul>
                {service.entries.map(({ line, amount }) => (
                  <li key={JSON.stringify([line.candidate, line.id])}>
                    <div>
                      <strong><bdi>{line.productName || line.service || line.sku || x(l, "notGiven")}</bdi></strong>
                      {line.sku && (line.productName || line.service) && <span>{x(l, "colSku")} <bdi dir="ltr">{line.sku}</bdi></span>}
                      <span>{x(l, "colAccount")} <bdi dir="ltr">{line.account || x(l, "notGiven")}</bdi></span>
                    </div>
                    <span>{x(l, "colQuantity")} <bdi dir="ltr">{line.quantity ? groupDigits(line.quantity) : x(l, "notGiven")}</bdi></span>
                    <Amount amount={amount} currency={service.currency} exact={exact} />
                  </li>
                ))}
              </ul>
            </details>
          ))}
        </section>
      ))}
      {fees.length > 0 && <div className="statement-fees"><span>{discount ? label : x(l, "totalsFees")}{matches.length === 1 && <> · <bdi>{matches[0]}</bdi></>}</span><MoneyLines l={l} money={fees} exact={exact} /></div>}
      <div className="statement-total">
        <strong>{x(l, "calculatedCharge")}</strong>
        <MoneyLines l={l} money={data.top.charge} exact={exact} />
      </div>
    </section>
  );
}
