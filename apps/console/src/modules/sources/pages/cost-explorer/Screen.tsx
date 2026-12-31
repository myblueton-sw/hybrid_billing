import { PersonalStatement } from "./PersonalStatement";
import { BillingHome } from "./BillingHome";
import { MonthList } from "./MonthList";
import { useEffect } from "react";
import type { Locale } from "../../../../shared/types";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { PermittedOptions } from "../../../../shared/PermittedOptions";
import SlowReadHint from "../../../../shared/SlowReadHint";
import { DataNote } from "../../../../shared/DataNote";
import { KpiGroup, KpiTile } from "../../../../shared/kpi/KpiTile";
import { Denied, SignedOut, isDenied, requeryBlock } from "../../../../shared/state-view/SignedOut";
import type { OverviewData, Basis } from "../../collected-focus/api";
import { providerNames, providerOptionText, type ProviderNames } from "../../collected-focus/provider-label";
import { collectedRowsHref } from "../../collected-focus/query";
import AWSMonthView from "./AWSMonthView";
import { text as t } from "../../../../shared/copy";
import FocusChart from "./FocusChart";
import Providers from "./Providers";
import Accounts from "./Accounts";
import { Money, MissingCount } from "./Sum";
import { count } from "./focus-values";
import { explorerLabel, xc } from "./copy";
import { useExplorerScope, type ExplorerScope } from "./scope";
import "../../containers.css";
import "./explorer.css";

type Props = { mode?: "collection" | "report" | "home" | "statement"; locale: Locale; onState?: (state: string, items: string[]) => void };

export const explorerItems = [
  "S04:overview:scope",
  "S04:overview:summary",
  "S04:overview:monthly-cost",
  "S04:overview:provider-composition",
  "S04:overview:account-mapping",
];

export default function CostExplorer({ locale: l, onState, mode }: Props) {
  const scope = useExplorerScope();
  const { data, error, refresh } = scope;
  useEffect(() => {
    onState?.(
      JSON.stringify({ source: "collected-focus", view: "overview", snapshot: data?.snapshot ?? null, chartCurrency: scope.currency, status: error ?? (data || scope.aws ? "loaded" : "loading") }),
      explorerItems,
    );
  }, [data, error, scope.currency, scope.aws, onState]);
  if (!scope.live) return <DemoExplorer scope={scope} l={l}/>;
  if (scope.aws?.[0]?.costs && mode==="statement") return <PersonalStatement l={l} months={scope.aws} params={scope.params} change={scope.change} refresh={refresh}/>;
  if (scope.aws?.[0]?.costs && (mode==="collection" || mode==="report")) return <MonthList months={scope.aws} mode={mode} l={l} refresh={refresh}/>;
  if (scope.aws?.[0]?.costs && mode==="home") return <BillingHome months={scope.aws} l={l} refresh={refresh}/>;
  if (scope.aws?.[0]?.costs) return <AWSMonthView l={l} months={scope.aws} params={scope.params} change={scope.change} refresh={refresh}/>;
  const denied = error==="permission_denied" || error==="unauthenticated";
  return <section className="src-box" role="status">
    {!error ? xc.reading(l) : denied ? <>
      <p>{t(l,"Sign in again to view AWS costs.","AWS 비용을 보려면 다시 로그인하세요.","سجّل الدخول مجددًا لعرض تكاليف AWS.")}</p>
      <Button onClick={scope.endSession}>{t(l,"Sign in again","다시 로그인","تسجيل الدخول مجددًا")}</Button>
    </> : <div className="cx-head">
      <div><h2>{t(l,"AWS costs unavailable","AWS 비용 조회 지연","تعذّر عرض تكاليف AWS")}</h2>
        <p>{t(l,"Check the connection and try again.","연결 상태를 확인한 후 다시 시도하세요.","تحقق من الاتصال ثم أعد المحاولة.")} <a href={"#/connections?lang="+l}>{t(l,"Connection status","연결 상태 보기","حالة الاتصال")}</a></p>
      </div>
      <RefreshButton onClick={refresh}>{xc.refresh(l)}</RefreshButton>
    </div>}
  </section>;
}

function DemoExplorer({scope,l}:{scope:ExplorerScope;l:Locale}) {
  const {data,error,refresh}=scope;
  const names=providerNames(data);
  return (
    <div className="src-containers cx-explorer" data-layout="containers" data-focus-state={error ? "error" : data ? "loaded" : "loading"} dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
      {!isDenied(error) && <Filters l={l} scope={scope} names={names} />}
      {!data && !error && (
        <section role="status" className="src-box">
          <h2>{xc.reading(l)}</h2>
          <p>{xc.readingNote(l)}<SlowReadHint locale={l} /></p>
        </section>
      )}
      {error === "unauthenticated" && <SignedOut l={l} />}
      {isDenied(error) && <Denied l={l} target={explorerTitle(l)} error={error} onRecheck={refresh} wholePage />}
      {error && error !== "unauthenticated" && !isDenied(error) && (
        <section role="alert" className="src-box">
          <h2>{xc.unavailable(l)}</h2>
          <p>{xc.unavailableNote(l)}</p>
          <p><bdi dir="ltr">{error}</bdi></p>
          <RefreshButton onClick={refresh}>{xc.refresh(l)}</RefreshButton>
        </section>
      )}
      {data && <Loaded l={l} scope={scope} data={data} names={names} />}
    </div>
  );
}

function explorerTitle(l: Locale): string {
  return l === "ko" ? explorerLabel[0] : l === "ar" ? explorerLabel[2] : explorerLabel[1];
}

function Filters({ l, scope, names }: { l: Locale; scope: ExplorerScope; names: ProviderNames }) {
  const { data, query, basis, change, error, refresh, reset } = scope;
  return (
    <section className="src-box cx-filters" aria-label={xc.filters(l)}>
      <label>
        <span>{xc.month(l)}</span>
        <select id="cx-period" disabled={!data} value={query.get("period") ?? "all"} onChange={(e) => change({ period: e.target.value })}>
          <option value="all">{xc.allMonths(l)}</option>
          <PermittedOptions l={l} current={query.get("period") ?? ""} listed={data?.options.periods} skip={["all"]} />
        </select>
      </label>
      <label>
        <span>{xc.provider(l)}</span>
        <select id="cx-provider" disabled={!data} value={query.get("provider") ?? ""} onChange={(e) => change({ provider: e.target.value, account: "" })}>
          <option value="">{xc.allProviders(l)}</option>
          <PermittedOptions l={l} current={query.get("provider") ?? ""} listed={data?.options.providers} label={(v) => providerOptionText(names, v)} />
        </select>
      </label>
      <fieldset className="cx-basis">
        <legend>{xc.basis(l)}</legend>
        {(["billed_cost", "effective_cost"] as const).map((b) => (
          <label key={b}>
            <input type="radio" name="cx-basis" value={b} checked={basis === b} onChange={() => change({ basis: b })} />
            {xc.basisLabel(l, b)}
          </label>
        ))}
      </fieldset>
      <div className="cx-actions">
        <Button onClick={reset}>{xc.reset(l)}</Button>
        <RefreshButton {...requeryBlock(error === "unauthenticated")} blocked={!data && !error} onClick={error === "unauthenticated" ? undefined : refresh}>{xc.refresh(l)}</RefreshButton>
      </div>
    </section>
  );
}

function Loaded({ l, scope, data, names }: { l: Locale; scope: ExplorerScope; data: OverviewData; names: ProviderNames }) {
  const { basis, change, params, currency } = scope;
  const rowsHref = collectedRowsHref(params, data.snapshot);
  return (
    <>
      <DataNote className="cx-muted">
        {xc.samples(l)} <bdi dir="ltr">{data.versions.join(", ")}</bdi> · {xc.noFx(l)}
      </DataNote>
      <div className="cx-summary">
        <Summary l={l} data={data} basis={basis} />
        <section className="src-box cx-scope" aria-labelledby="cx-scope-title">
          <h2 id="cx-scope-title">{xc.scope(l)}</h2>
          <p>
            <span className="cx-fact">{xc.rowFact(l, count(data.row_count, l), count(data.authorized_rows, l))}</span> ·{" "}
            <span className="cx-fact">{xc.accountFact(l, count(data.account_count, l))}</span> ·{" "}
            <span className="cx-fact">{xc.providerFact(l, count(data.providers.length, l))}</span>
          </p>
          <a href={rowsHref}>{xc.openRows(l)}</a>
        </section>
      </div>
      <p className="cx-note">{xc.notCharges(l)}</p>
      <div className="cx-analysis" data-single={data.months.length <= 1}>
        {data.months.length > 1 && <>
        <FocusChart data={data} currency={currency} locale={l} onCurrency={(v) => change({ currency: v })} onMonth={(v) => change({ period: v })} />
        </>}
        <Providers data={data} basis={basis} names={names} locale={l} onProvider={(p) => change({ provider: p, account: "" })} />
      </div>
      <Accounts data={data} names={names} locale={l} search={scope.query.get("q") ?? ""} onChange={change} />
    </>
  );
}

function Summary({ l, data, basis }: { l: Locale; data: OverviewData; basis: Basis }) {
  const label = xc.basisLabel(l, basis);
  return (
    <KpiGroup className="cx-amounts" width="wide" label={xc.summary(l)}>
      {data.amounts.map((a) => {
        const sum = <Money value={a[basis].coefficient} currency={a.currency} locale={l} />;
        return (
          <KpiTile
            key={a.currency}
            locale={l}
            label={`${a.currency} · ${label}`}
            state={a[basis].coefficient === null ? "unavailable" : "ready"}
            value={sum}
            message={sum}
            note={<><span className="cx-fact">{xc.rowCount(l, count(a.rows, l))}</span> · {a[basis].missing ? <MissingCount count={a[basis].missing} locale={l} /> : xc.noneMissing(l)}</>}
          />
        );
      })}
      {!data.amounts.length && <KpiTile locale={l} label={label} state="empty" message={xc.noRows(l)} />}
    </KpiGroup>
  );
}
