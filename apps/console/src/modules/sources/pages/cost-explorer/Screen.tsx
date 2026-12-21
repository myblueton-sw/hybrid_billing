import { useEffect } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { PermittedOptions } from "../../../../shared/PermittedOptions";
import SlowReadHint from "../../../../shared/SlowReadHint";
import { DataNote } from "../../../../shared/DataNote";
import { KpiGroup, KpiTile } from "../../../../shared/kpi/KpiTile";
import { Denied, SignedOut, isDenied, requeryBlock } from "../../../../shared/state-view/SignedOut";
import type { OverviewData, Basis } from "../../collected-focus/api";
import { providerNames, providerOptionText, type ProviderNames } from "../../collected-focus/provider-label";
import { collectedRowsHref } from "../../collected-focus/query";
import FocusChart from "./FocusChart";
import Providers from "./Providers";
import Accounts from "./Accounts";
import { Money, MissingCount } from "./Sum";
import { count } from "./focus-values";
import { explorerLabel, xc } from "./copy";
import { useExplorerScope, type ExplorerScope } from "./scope";
import "../../containers.css";
import "./explorer.css";

type Props = { locale: Locale; onState?: (state: string, items: string[]) => void };

export const explorerItems = [
  "S04:overview:scope",
  "S04:overview:summary",
  "S04:overview:monthly-cost",
  "S04:overview:provider-composition",
  "S04:overview:account-mapping",
];

export default function CostExplorer({ locale: l, onState }: Props) {
  const scope = useExplorerScope();
  const { data, error, refresh } = scope;
  const names = providerNames(data);
  useEffect(() => {
    onState?.(
      JSON.stringify({ source: "collected-focus", view: "overview", snapshot: data?.snapshot ?? null, chartCurrency: scope.currency, status: error ?? (data ? "loaded" : "loading") }),
      explorerItems,
    );
  }, [data, error, scope.currency, onState]);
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
          <Button onClick={refresh}>{xc.refresh(l)}</Button>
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
        <Button {...requeryBlock(error === "unauthenticated")} blocked={!data && !error} onClick={error === "unauthenticated" ? undefined : refresh}>{xc.refresh(l)}</Button>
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
