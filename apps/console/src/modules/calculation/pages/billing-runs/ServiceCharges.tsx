import { useId } from "react";
import type { Locale } from "../../../../shared/types";
import type { Explanation } from "./explain-api";
import { x } from "./explain-copy";
import { groupDigits, percentOf, rateOf } from "./explain-model";
import { Amount, MoneyLines } from "./RunParts";
import { feeBreakdown, type Provider } from "./service-charges";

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

function ContractRate({data, services, l}: {data:Explanation; services:Provider["services"]; l:Locale}) {
  const values = new Set<string>();
  for (const service of services) {
    for (const {line} of service.entries) {
      for (const charge of line.charges) {
        const rate = rateOf(data.layers,line.candidate,charge.rule);
        values.add(rate ? percentOf(rate) : "");
      }
    }
  }
  const mixed = l==="ko" ? "항목별 상이" : l==="ar" ? "تختلف حسب البند" : "Varies by item";
  return <bdi className="ledger-rate"><span className="rate-key">{l==="ko"?"계약 기준율":l==="ar"?"نسبة العقد":"Rate"} </span>{!values.size || values.has("") ? "—" : values.size===1 ? [...values][0] : mixed}</bdi>;
}

export function StatementFees({ l, data, providers = [], exact }: {
  l: Locale; data: Explanation; providers?: Provider[]; exact: boolean;
}) {
  const totals = data.lines?.totals.unattached;
  if (!totals?.length || data.withheld) return null;
  const rows = feeBreakdown(data);
  if (!rows) return <div className="statement-fees"><span>{x(l,"totalsFees")}</span><MoneyLines l={l} money={totals} exact={exact}/></div>;
  return <>{rows.map((row,index) => {
    const discount = row.kind === "discount";
    const label = discount
      ? (l === "ko" ? "계약 할인" : l === "ar" ? "خصم العقد" : "Contract discount")
      : (l === "ko" ? "고정 요금" : l === "ar" ? "رسوم ثابتة" : "Fixed fee");
    const names = discount ? providers.flatMap(p => p.services.filter(s =>
      s.currency === row.currency && s.entries.some(({line}) =>
        line.candidate === row.candidate && line.charges.some(c => c.rule === row.rule))
    ).map(s => serviceLabel(p.name,s.name))) : [];
    return <div className="statement-fees" key={index}>
      <span>{label}{names.length===1 && <> · <bdi>{names[0]}</bdi></>}</span>
      <Amount amount={row.amount} currency={row.currency} exact={exact}/>
    </div>;
  })}</>;
}

export function ServiceCharges({ l, data, providers, exact, monthly, blocked }: {
  l: Locale; data: Explanation; providers: Provider[]; exact: boolean; monthly?: boolean; blocked?: boolean;
}) {
  const titleId = useId();
  if (data.withheld || !data.lines) return null;
  const fees = data.lines.totals.unattached;
  if (!providers.length && !fees.length) return null;
  return (
    <section className={monthly?"service-statement monthly-ledger":"service-statement"} aria-labelledby={titleId}>
      <h2 id={titleId}>{x(l, "serviceSummary")}</h2>
      {monthly && <>
        <div className="ledger-scope"><bdi>{data.period}</bdi> · <bdi>{data.top.contract}</bdi></div>
        <div className="ledger-head">
          <span>{l==="ko"?"서비스 및 계약 항목":l==="ar"?"الخدمات وبنود العقد":"Services and contract items"}</span>
          <span>{l==="ko"?"계약 기준율":l==="ar"?"نسبة العقد الأساسية":"Contract rate"}</span>
          <span>{l==="ko"?"청구 금액":l==="ar"?"المبلغ":"Charge"}</span>
        </div>
      </>}
      {!monthly && <>
      <div className="statement-total">
        <strong>{x(l, "calculatedCharge")}</strong>
        <MoneyLines l={l} money={data.top.charge} exact={exact} />
      </div>
      <StatementFees l={l} data={data} providers={providers} exact={exact}/>
      </>}
      {providers.map((provider) => (
        <details key={provider.key} className="statement-provider" open={monthly && providers.length === 1 && provider.services.length > 1 && provider.services.length <= 4}>
          <summary>
            <bdi>{provider.name || x(l, "notGiven")}</bdi>
            {monthly && <ContractRate l={l} data={data} services={provider.services}/>}
            <Amount amount={provider.amount} currency={provider.currency} exact={exact} />
          </summary>
          {provider.services.map((service) => (
            <details key={service.key}>
              <summary>
                <bdi>{serviceLabel(provider.name, service.name) || x(l, "notGiven")}</bdi>
                {monthly && <ContractRate l={l} data={data} services={[service]}/>}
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
        </details>
      ))}
      {monthly && <StatementFees l={l} data={data} providers={providers} exact={exact}/>}
      {monthly && !blocked && data.lines.totals.complete && data.top.charge.length>0 && <div className="statement-subtotal">
        <span>{l==="ko"?"조정 전 계산액":l==="ar"?"الإجمالي قبل التسويات":"Total before adjustments"}</span>
        <MoneyLines l={l} money={data.top.charge} exact={exact}/>
      </div>}
    </section>
  );
}
