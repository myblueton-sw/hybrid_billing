import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { Fill, RunBadge } from "../../../calculation/pages/billing-runs/RunParts";
import { basisLabel, blockerText } from "../../../calculation/pages/billing-runs/runs-copy";
import { percentText } from "../../../calculation/pages/billing-runs/runs-model";
import type { RunStatus } from "../../../calculation/pages/billing-runs/runs-api";
import type { ChargeFigure, ContractPanel, Detail, Header, MarginFigure, Pricing, Summary } from "./hub-api";
import { contractHref, monthHref, pricingHref, screenHref } from "./hub-model";
import { contractStateLabel, cycleLabel, partialText, pathLabel, roundingLabel, typeLabel, unavailableReason, t, useHubCopy } from "./hub-copy";
import { Amount, Change, Ltr, NextLink, Status } from "./Parts";

const runStatuses = ["no_bill_run", "open", "calculated", "in_review", "approved", "closed"];

export function CustomerHeader({ l, header, level = 2, titleId }: { l: Locale; header: Header; level?: 2 | 3; titleId: string }) {
  const Title = level === 2 ? "h2" : "h3";
  return (
    <header className="o04-header">
      <div className="o04-title-row">
        <Title id={titleId} className="o04-title" dir="auto">{header.name || header.id}</Title>
        <span className="o04-muted">{typeLabel(l, header.type)}</span>
      </div>
      <HeaderFacts l={l} header={header} />
    </header>
  );
}

export function HeaderFacts({ l, header }: { l: Locale; header: Header }) {
  const { t } = useHubCopy();
  return (
      <dl className="o04-facts">
        <div>
          <dt>{t(l, "legalEntity")}</dt>
          <dd dir="auto">{header.legalEntity ? header.legalEntity.name || <Ltr v={header.legalEntity.id} /> : "—"}</dd>
        </div>
        {header.parent && (
          <div>
            <dt>{t(l, "parent")}</dt>
            <dd dir="auto">{header.parent.name || <Ltr v={header.parent.id} />}</dd>
          </div>
        )}
        <div className="o04-fact-wide">
          <dt>{t(l, "billingProfile")} <span className="o04-muted">({t(l, "issuerBuyerPayer")})</span></dt>
          <dd>
            {header.profiles.length === 0 ? <span className="o04-muted">{t(l, "noProfile")}</span> : (
              <ul className="o04-plain">
                {header.profiles.map((p) => (
                  <li key={p.id}>
                    <span dir="auto">{p.issuer.name || p.issuer.id}</span>{" → "}<span dir="auto">{p.buyer.name || p.buyer.id}</span>{" → "}
                    {p.payer ? <span dir="auto">{p.payer.name || p.payer.id}</span> : <span className="o04-unknown">{t(l, "payerNotSet")}</span>}
                    <span className="o04-muted"> · {pathLabel(l, p.path)}{p.currency ? <> · <Ltr v={p.currency} /></> : null}</span>
                  </li>
                ))}
              </ul>
            )}
          </dd>
        </div>
        <div>
          <dt>{t(l, "currency")}</dt>
          <dd>{header.currencies.length ? header.currencies.map((c, i) => <Fragment key={c}>{i > 0 && ", "}<Ltr v={c} /></Fragment>) : "—"}</dd>
        </div>
      </dl>
  );
}

function Tile({ label, value, note }: { label: ReactNode; value: ReactNode; note?: ReactNode }) {
  return (
    <div className="o04-tile">
      <dt>{label}</dt>
      <dd>
        <span className="o04-value">{value}</span>
        {note && <span className="o04-note">{note}</span>}
      </dd>
    </div>
  );
}

function Versus({ l, change, previous, currency }: { l: Locale; change: string; previous: string; currency: string }) {
  const { raw } = useHubCopy();
  return <Fill text={raw(l, "versus")} values={{ change: <Change amount={change} currency={currency} />, previous: previous ? <Amount amount={previous} currency={currency} /> : "—" }} />;
}

function chargeNote(l: Locale, c: ChargeFigure, quiet: boolean, absentText: (l: Locale, code: string) => string) {
  if (c.change) return <Versus l={l} change={c.change} previous={c.previous} currency={c.currency} />;
  if (c.changeAbsent && !quiet) return absentText(l, c.changeAbsent);
  return null;
}

function marginTiles(l: Locale, m: MarginFigure) {
  const absent = <span className="o04-unknown">—</span>;
  return (
    <Fragment key={m.currency + m.basis}>
      <Tile
        label={t(l, "costOf", { basis: basisLabel(l, m.basis) })}
        value={m.absent ? absent : <Amount amount={m.cost} currency={m.currency} />}
        note={m.absent ? t(l, "marginDifferent") : m.costChange ? <Versus l={l} change={m.costChange} previous={m.previousCost} currency={m.currency} /> : null}
      />
      <Tile
        label={t(l, "margin")}
        value={m.absent ? absent : <Amount amount={m.margin} currency={m.currency} />}
        note={m.absent ? t(l, "marginDifferent") : m.marginChange ? <Versus l={l} change={m.marginChange} previous={m.previousMargin} currency={m.currency} /> : null}
      />
      <Tile label={t(l, "marginPercent")} value={m.absent ? absent : m.percent ? <Ltr v={percentText(m.percent)} /> : <span className="o04-muted">{t(l, "noPercent")}</span>} />
    </Fragment>
  );
}

export function MoneyBlock({ l, summary, withheld }: { l: Locale; summary: Summary | null; withheld: boolean }) {
  const { t, raw, chargeAbsentText, changeAbsentText } = useHubCopy();
  if (!summary) return <p className="o04-unknown">{withheld ? t(l, "moneyWithheld") : chargeAbsentText(l, "")}</p>;
  const charge = (summary.charge ?? []).filter((c) => c.amount);
  const margins = summary.margin ?? [];
  const quiet = !!summary.changeAbsent;
  return (
    <div className="o04-money">
      {summary.chargeAbsent && <p className={summary.chargeAbsent === "not_calculated" ? "o04-unknown" : ""}>{chargeAbsentText(l, summary.chargeAbsent)}</p>}
      {summary.changeAbsent && charge.length > 0 && <p className="o04-muted">{changeAbsentText(l, summary.changeAbsent)}</p>}
      {charge.map((c) => (
        <div key={c.currency} className="o04-currency">
          <h4 className="o04-currency-head"><Ltr v={c.currency} /></h4>
          <dl className="o04-tiles">
            <Tile label={t(l, "charge")} value={<Amount amount={c.amount} currency={c.currency} />} note={chargeNote(l, c, quiet, changeAbsentText)} />
            {margins.filter((m) => m.currency === c.currency).map((m) => marginTiles(l, m))}
          </dl>
        </div>
      ))}
      {(summary.charge ?? []).filter((c) => !c.amount && c.changeAbsent).map((c) => (
        <p key={"gone" + c.currency} className="o04-muted"><Ltr v={c.currency} /> {changeAbsentText(l, c.changeAbsent)}{c.previous ? <> (<Amount amount={c.previous} currency={c.currency} />)</> : null}</p>
      ))}
      {summary.waived.map((w) => (
        <p key={"w" + w.currency}><Fill text={raw(l, "waivedLine")} values={{ amount: <Amount amount={w.amount} currency={w.currency} /> }} /></p>
      ))}
      {summary.partial.map((p) => <p key={"p" + p} className="o04-unknown">{partialText(l, p)}</p>)}
      {summary.previousPartial.length > 0 && <p className="o04-muted">{t(l, "previousNotFinal")}</p>}
    </div>
  );
}

function RunBlock({ l, summary, period, query, pane }: { l: Locale; summary: Summary; period: string; query: URLSearchParams; pane: boolean }) {
  const { t } = useHubCopy();
  const runStatus = summary.run?.status ?? "no_bill_run";
  const detailed = summary.contracts.length > 1 || summary.contracts.some((c) => c.blockers.length > 0);
  return (
    <div className="o04-run">
      <dl className="o04-facts">
        <div><dt>{t(l, "runLine", { period })}</dt><dd>{runStatuses.includes(runStatus) ? <RunBadge l={l} status={runStatus as RunStatus} /> : "—"}</dd></div>
        <div><dt>{t(l, "customerStatus")}</dt><dd><Status l={l} status={summary.status} /></dd></div>
      </dl>
      {pane && summary.contracts.length > 0 && (
        <ul className="o04-plain o04-contract-lines">
          {summary.contracts.map((c) => (
            <li key={c.contract}>
              <span dir="auto">{c.name || c.contract}</span> <Status l={l} status={c.status} />
              {c.blockers.map((b) => <span key={b} className="o04-block-line o04-muted">{blockerText(l, b)}</span>)}
            </li>
          ))}
        </ul>
      )}
      {!pane && detailed && (
        <div className="o04-mini-wrap">
          <table className="o04-mini">
            <thead>
              <tr><th scope="col">{t(l, "contractCol")}</th><th scope="col">{t(l, "runStatusShort")}</th><th scope="col">{t(l, "blockersCol")}</th></tr>
            </thead>
            <tbody>
              {summary.contracts.map((c) => (
                <tr key={c.contract}>
                  <th scope="row" dir="auto">{c.name || c.contract}</th>
                  <td><Status l={l} status={c.status} /></td>
                  <td>{c.blockers.length ? c.blockers.map((b) => <span key={b} className="o04-block-line">{blockerText(l, b)}</span>) : <span className="o04-muted">{t(l, "noBlockers")}</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {summary.run && summary.contracts.map(c => (
        <p key={c.contract}><a href={monthHref(period, query, c.contract)}>
          {l === "ko" ? "월별 청구 열기" : l === "ar" ? "فتح الفوترة الشهرية" : "Open monthly billing"}
          {summary.contracts.length > 1 && <> · <bdi>{c.name || c.contract}</bdi></>}
        </a></p>
      ))}
      {summary.run && summary.contracts.length!==1 && <p><a href={monthHref(period, query)}>{t(l, "runOpen", { period })}</a></p>}
    </div>
  );
}

function ContractBlock({ l, contracts, customer, query, period }: { l: Locale; period:string; contracts: ContractPanel[]; customer: string; query: URLSearchParams }) {
  const { t } = useHubCopy();
  if (contracts.length === 0) {
    return <p>{t(l, "noContract")} <a href={screenHref("/contracts", query, { buyer: customer })}>{t(l, "startContract")}</a></p>;
  }
  return (
    <ul className="o04-plain o04-contracts">
      {contracts.map((c) => (
        <li key={c.id} className="o04-contract">
          <div className="o04-title-row">
            <h4 dir="auto">{c.name || c.id}</h4>
            <span className="o04-state">{contractStateLabel(l, c.state)}</span>
          </div>
          <dl className="o04-facts">
            <div><dt>{t(l, "start")}</dt><dd>{c.start ? <Ltr v={c.start} /> : "—"}</dd></div>
            <div><dt>{t(l, "end")}</dt><dd>{c.end ? <Ltr v={c.end} /> : <span className="o04-muted">{t(l, "noEnd")}</span>}</dd></div>
            <div><dt>{t(l, "currency")}</dt><dd>{c.currency ? <Ltr v={c.currency} /> : "—"}</dd></div>
            <div><dt>{t(l, "cycle")}</dt><dd>{c.cycle ? cycleLabel(l, c.cycle) : "—"}</dd></div>
            <div className="o04-fact-wide">
              <dt>{t(l, "terms")}</dt>
              <dd>{c.terms ? t(l, "termsLine", { revision: c.terms.revision, components: c.terms.components.length, billable: c.terms.components.filter((x) => x.billable).length }) : <span className="o04-unknown">{unavailableReason(l, "contract_unreadable")}</span>}</dd>
            </div>
            <div className="o04-fact-wide">
              <dt>{t(l, "paymentTerms")}</dt>
              <dd><a href={screenHref("/contracts",query,{contract:c.id,buyer:customer,view:"payment-terms",on:period+"-01"})}>
                {l==="ko"?"적용 조건 확인":l==="ar"?"عرض الشروط السارية":"View applicable terms"}
              </a></dd>
            </div>
          </dl>
          <p><a href={contractHref(c.id, query)}>{t(l, "openContract")}</a></p>
        </li>
      ))}
    </ul>
  );
}

function PricingBlock({ l, pricing, omitted, query }: { l: Locale; pricing: Pricing[] | null; omitted: boolean; query: URLSearchParams }) {
  const { t, raw } = useHubCopy();
  if (omitted || !pricing) return <p className="o04-unknown">{t(l, "pricingOmitted")}</p>;
  return (
    <>
      {pricing.length === 0 && <p className="o04-muted">{t(l, "noPricing")}</p>}
      {pricing.map((p) => (
        <div key={p.contract + p.candidate} className="o04-pricing">
          <p className="o04-muted"><Fill text={raw(l, "forContract")} values={{ contract: <Ltr v={p.contract} /> }} /></p>
          <dl className="o04-facts">
            <div className="o04-fact-wide"><dt>{t(l, "appliedRule")}</dt><dd><Fill text={raw(l, "ruleLine")} values={{ policy: <Ltr v={p.policy || "—"} />, version: <Ltr v={p.version || "—"} /> }} /></dd></div>
            <div><dt>{t(l, "rounding")}</dt><dd>{p.mode ? roundingLabel(l, p.mode) : "—"}</dd></div>
            <div><dt>{t(l, "costBasis")}</dt><dd>{p.basis ? basisLabel(l, p.basis) : "—"}</dd></div>
            <div><dt>{t(l, "currency")}</dt><dd>{p.currency ? <Ltr v={p.currency} /> : "—"}</dd></div>
          </dl>
          {p.layers.length > 0 && (
            <>
              <h5 className="o04-sub-head">{t(l, "layerOrder")}</h5>
              <ol className="o04-layers">
                {p.layers.map((x, i) => <li key={i}><Ltr v={x.level} />{x.rules.length > 0 && <span className="o04-muted"> · <Ltr v={x.rules.join(", ")} /></span>}</li>)}
              </ol>
            </>
          )}
        </div>
      ))}
      <p><a href={pricingHref(query)}>{t(l, "openPricing")}</a></p>
    </>
  );
}

export function SummaryBody({ l, detail, query, pane = false }: { l: Locale; detail: Detail; query: URLSearchParams; pane?: boolean }) {
  const { t } = useHubCopy();
  const s = detail.summary;
  const moneyOmitted = detail.omitted.includes("money");
  const run = (
    <section className="o04-block" aria-labelledby="o04-run-title">
      <h3 id="o04-run-title">{t(l, "runHeading")}</h3>
      {s ? <RunBlock l={l} summary={s} period={detail.period} query={query} pane={pane} /> : <p className="o04-unknown">{t(l, "moneyWithheld")}</p>}
    </section>
  );
  return (
    <div className="o04-summary">
      <section className="o04-block" aria-labelledby="o04-money-title">
        <h3 id="o04-money-title">{t(l, "money", { period: detail.period })}</h3>
        <MoneyBlock l={l} summary={s} withheld={moneyOmitted} />
      </section>
      {pane ? (
        <>
          <section className="o04-block" aria-labelledby="o04-next-title">
            <h3 id="o04-next-title">{t(l, "nextHeading")}</h3>
            {!s ? <p className="o04-unknown">{t(l, "moneyWithheld")}</p>
              : s.next ? <p><NextLink l={l} next={s.next} customer={detail.header.id} query={query} period={detail.period} /></p>
              : <p className="o04-muted">{s.run && s.contracts.length
                ? (l==="ko"?"아래 계약에서 청구와 발행 상태를 확인하세요.":l==="ar"?"راجع الفوترة وحالة الإصدار لكل عقد أدناه.":"Review billing and issuance for each contract below.")
                : t(l,"nothingNext")}</p>}
          </section>
          {run}
        </>
      ) : (
        <>
          {run}
          <div className="o04-pair">
            <section id="o04-panel-contract" className="o04-block o04-anchor" aria-labelledby="o04-contract-title" tabIndex={-1}>
              <h3 id="o04-contract-title">{t(l, "contractHeading")}</h3>
              <ContractBlock l={l} period={detail.period} contracts={detail.contracts} customer={detail.header.id} query={query} />
            </section>
            <section id="o04-panel-pricing" className="o04-block o04-anchor" aria-labelledby="o04-pricing-title" tabIndex={-1}>
              <h3 id="o04-pricing-title">{t(l, "pricingHeading")}</h3>
              <PricingBlock l={l} pricing={detail.pricing} omitted={detail.omitted.includes("pricing")} query={query} />
            </section>
          </div>
        </>
      )}
    </div>
  );
}
