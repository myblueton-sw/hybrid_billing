import { useLocation } from "../../../../shared/navigation";
import { operationsSuffix } from "../../../../shared/scope-query";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import type { Explanation, Layer, Line, Lines, Step } from "./explain-api";
import { groupDigits, paramOf, percentOf, rateOf, recordedMoney, sourceHref, stepValue, unitCostOf, type ParamKind } from "./explain-model";
import { chargeKind, excludedReason, stepLabel, x, xRaw, type ExplainKey } from "./explain-copy";
import { approvalLabel, basisLabel, c } from "./runs-copy";
import { percentText } from "./runs-model";
import { Amount, Fill, Id, Ltr, MoneyLines, RowBadge, when } from "./RunParts";

const Num = ({ v, step, currency }: { v: string; step: string; currency: string }) => {
  const n = stepValue(v, step, currency);
  return <bdi dir="ltr" className="b08x-num" title={n.raw}>{n.exact ? n.text : `≈ ${n.text}`}</bdi>;
};

const paramKey: Record<ParamKind, ExplainKey> = { rate: "paramRate", unit: "paramUnit", value: "paramValue" };

export function ExplainTop({ l, data, exact }: { l: Locale; data: Explanation; exact: boolean }) {
  const top = data.top;
  return (
    <section className="b08x-section b08x-top" aria-labelledby="b08x-top-title">
      <h3 id="b08x-top-title">{x(l, "topHead")}</h3>
      <dl className="b08x-figures">
        <div><dt>{c.colCharge(l)}</dt><dd className="b08x-kpi"><MoneyLines l={l} money={top.charge} exact={exact} /></dd></div>
        <div>
          <dt>{x(l, "kpiCost", { basis: top.margin[0] ? basisLabel(l, top.margin[0].basis) : "—" })}</dt>
          <dd className="b08x-kpi">{top.margin.length ? <span className="b08r-lines">{top.margin.map((m) => (m.absent ? <span key={m.currency}>{c.noMargin(l)}</span> : <Amount key={m.currency} amount={m.cost} currency={m.currency} exact={exact} />))}</span> : <span className="b08r-muted">{c.noMargin(l)}</span>}</dd>
        </div>
        <div>
          <dt>{x(l, "kpiMargin")}</dt>
          <dd className="b08x-kpi">{top.margin.length ? (
            <span className="b08r-lines">{top.margin.map((m) => (m.absent ? <span key={m.currency}>{c.noMargin(l)} <span className="b08r-muted">{c.marginAbsent(l)}</span></span> : (
              <span key={m.currency}>{m.margin.startsWith("-") && /[1-9]/.test(m.margin) && <strong className="loss-note">{l==="ko"?"청구액보다 원가가 높습니다":l==="ar"?"التكلفة أعلى من الرسوم":"Cost exceeds charge"}</strong>}<Amount amount={m.margin} currency={m.currency} exact={exact} /> <span className="b08x-kpi-sub">· <bdi dir="ltr">{m.percent ? percentText(m.percent) : "—"}</bdi></span></span>
            )))}</span>
          ) : <span className="b08r-muted">{c.noMargin(l)}</span>}</dd>
        </div>
      </dl>
      <dl className="b08x-facts">
        <div><dt>{c.colStatus(l)}</dt><dd><RowBadge l={l} status={top.status} /></dd></div>
        <div><dt>{x(l, "approval")}</dt><dd>{approvalLabel(l, top.approval)}</dd></div>
        <div><dt>{x(l, "asOf")}</dt><dd><Ltr v={when(top.asOf)} /></dd></div>
        <div><dt>{x(l, "contract")}</dt><dd><span dir="auto">{top.name || "—"}</span> <Id v={top.contract} /></dd></div>
      </dl>
    </section>
  );
}

function StepItem({ l, step, currency }: { l: Locale; step: Step; currency: string }) {
  const param = paramOf(step.name, step.parameter);
  return (
    <li>
      <span className="b08x-step-name">{stepLabel(l, step.name)}</span>{" "}
      {step.outcome ? <Num v={step.outcome} step={step.name} currency={currency} /> : "—"}
      {(step.basis || param) && (
        <span className="b08x-step-detail">
          {step.basis && <Fill text={xRaw(l, "stepFrom")} values={{ basis: <Num v={step.basis} step={step.name} currency={currency} /> }} />}
          {step.basis && param && " · "}
          {param && <Fill text={xRaw(l, paramKey[param.kind])} values={{ value: <bdi dir="ltr" title={step.parameter}>{param.text}</bdi> }} />}
        </span>
      )}
    </li>
  );
}

function LayerBlock({ l, layer }: { l: Locale; layer: Layer }) {
  return (
    <div className="b08x-layer">
      <h4><Fill text={xRaw(l, "layerFor")} values={{ account: <Id v={layer.account} />, provider: <Id v={layer.provider} />, currency: <Ltr v={layer.currency} /> }} /></h4>
      {layer.held && <p className="b08x-held" role="note">{x(l, "heldRule")}</p>}
      {layer.traces.map((t, i) => (
        <div key={t.rule + i} className="b08x-trace">
          <p className="b08x-rule"><Fill text={xRaw(l, "ruleTotal")} values={{ rule: <Id v={t.rule} />, total: <Ltr v={t.total ? recordedMoney(t.total, layer.currency) : "—"} /> }} /></p>
          <ol className="b08x-steps">{t.steps.map((s, j) => <StepItem key={s.name + j} l={l} step={s} currency={layer.currency} />)}</ol>
        </div>
      ))}
    </div>
  );
}

export function ExplainLayers({ l, data }: { l: Locale; data: Explanation }) {
  return (
    <section className="b08x-section" aria-labelledby="b08x-layers-title">
      <h3 id="b08x-layers-title">{x(l, "layersHead")}</h3>
      <p className="b08r-muted">{x(l, "layersNote")}</p>
      {data.layers.length === 0 ? <p>{x(l, "noLayers")}</p> : data.layers.map((layer) => <LayerBlock key={layer.candidate} l={l} layer={layer} />)}
    </section>
  );
}

function RuleCell({ l, line, layers }: { l: Locale; line: Line; layers: readonly Layer[] }) {
  if (line.charges.length === 0) return <span className="b08r-muted">—</span>;
  return (
    <span className="b08r-lines">
      {line.charges.map((ch, i) => {
        const rate = rateOf(layers, line.candidate, ch.rule);
        return (
          <span key={ch.rule + i}>
            <Id v={ch.rule} /> <span className="b08r-muted">{chargeKind(l, ch.kind)}</span>
            {rate && <> · <Fill text={xRaw(l, "rate")} values={{ rate: <Ltr v={percentOf(rate)} /> }} /></>}
          </span>
        );
      })}
    </span>
  );
}

export function ChargeCell({ l, line, exact }: { l: Locale; line: Line; exact: boolean }) {
  if (line.excluded) return <span>{x(l, "excludedLine", { reason: excludedReason(l, line.excluded) })}</span>;
  if (line.charges.length === 0) return <span className="b08r-muted">{line.notSold ? x(l, "notSoldLine", { outcome: line.notSold }) : x(l, "noCharge")}</span>;
  return <span className="b08r-lines">{line.charges.map((ch, i) => <Amount key={i} amount={ch.amount} currency={ch.currency} exact={exact} />)}</span>;
}

function SourceCell({ l, line, period, lang, context }: { context: string; l: Locale; line: Line; period: string; lang: string }) {
  const first = line.sources[0];
  if (!first) return <span className="b08r-muted">{x(l, "noSource")}</span>;
  return (
    <a href={sourceHref(line, period, lang) + context} title={x(l, "sourceLink")}>
      <Fill text={xRaw(l, "sourceRow")} values={{ position: <Ltr v={first.position} />, document: <Id v={first.document} /> }} />
      {line.sources.length > 1 && <> <Ltr v={`(+${line.sources.length - 1})`} /></>}
    </a>
  );
}

export function ExplainTotals({ l, data, lines, exact }: { l: Locale; data: Explanation; lines: Lines; exact: boolean }) {
  const t = lines.totals;
  const accounts = accountsOf(data, lines.items);
  return (
    <div className="b08x-totals" aria-labelledby="b08x-totals-title">
      <h4 id="b08x-totals-title">{x(l, "totalsHead")}</h4>
      {accounts.length === 1 && <p><Fill text={xRaw(l, "oneAccount")} values={{ account: <Id v={accounts[0].account} />, provider: <Id v={accounts[0].provider} /> }} /></p>}
      <p>{x(l, "totalsCount", { count: t.count, listed: t.listed, excluded: t.excluded, notSold: t.notSold })}</p>
      <dl className="b08x-facts">
        <div><dt>{x(l, "totalsCost")}</dt><dd>{t.cost.length ? <MoneyLines l={l} money={t.cost} exact={exact} /> : x(l, "totalsNone")}</dd></div>
        <div><dt>{x(l, "totalsCharge")}</dt><dd>{t.lineCharge.length ? <MoneyLines l={l} money={t.lineCharge} exact={exact} /> : x(l, "totalsNone")}</dd></div>
        <div><dt>{x(l, "totalsFees")}</dt><dd>{t.unattached.length ? <MoneyLines l={l} money={t.unattached} exact={exact} /> : x(l, "totalsNone")}</dd></div>
      </dl>
      <p className="b08r-muted">{t.complete ? x(l, "totalsServer") : x(l, "totalsIncomplete")}</p>
    </div>
  );
}

export function accountsOf(data: Explanation, items: readonly Line[]): { account: string; provider: string }[] {
  const seen = new Map<string, string>();
  for (const layer of data.layers) if (!seen.has(layer.account)) seen.set(layer.account, layer.provider);
  for (const line of items) if (!seen.has(line.account)) seen.set(line.account, line.provider);
  return [...seen].map(([account, provider]) => ({ account, provider }));
}

export const linesStep = 50;

export function ExplainLines({ l, data, lines, items, shown, next, exact, lang, more, moreFailed, onMore }: {
  l: Locale; data: Explanation; lines: Lines; items: readonly Line[]; shown: number; next: string; exact: boolean; lang: string; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  const context = operationsSuffix(new URLSearchParams(useLocation().split("?")[1]));
  const t = lines.totals;
  const accounts = accountsOf(data, items);
  const single = accounts.length <= 1;
  const visible = items.slice(0, shown);
  const columns: Column<Line>[] = [
    ...(single ? [] : [{ key: "account", col: "b08x-c-account", header: x(l, "colAccount"), label: x(l, "colAccount"), rowHeader: true, cell: (r: Line) => <Id v={r.account} /> } as Column<Line>]),
    { key: "service", col: "b08x-c-service", header: x(l, "colService"), label: x(l, "colService"), rowHeader: single, cell: (r) => (
      <span className="charge-product">
        <bdi dir="auto">{r.productName || r.service || (r.sku ? "" : x(l, "notGiven"))}</bdi>
        {r.productName && r.service && r.service !== r.productName && <Id v={r.service} />}
        {r.sku && <span>{x(l, "colSku")} <Id v={r.sku} /></span>}
      </span>
    ) },
    { key: "charge", col: "b08x-c-charge", header: x(l, "colCharge"), label: x(l, "colCharge"), kind: "num", cell: (r) => <ChargeCell l={l} line={r} exact={exact} /> },
    { key: "quantity", col: "b08x-c-quantity", header: x(l, "colQuantity"), label: x(l, "colQuantity"), kind: "num", cell: (r) => (r.quantity ? <Ltr v={groupDigits(r.quantity)} /> : <span className="b08r-muted">{x(l, "notGiven")}</span>) },
    { key: "unit", col: "b08x-c-unit", header: x(l, "colUnit"), label: x(l, "colUnit"), kind: "num", cell: (r) => { const u = unitCostOf(r.cost, r.quantity); return u ? <bdi dir="ltr" title={u.exact ? undefined : `${r.cost} / ${r.quantity}`}>{`${u.exact ? "" : "≈ "}${groupDigits(u.text)} ${r.currency}`}</bdi> : ""; } },
    { key: "cost", col: "b08x-c-cost", header: x(l, "colCost"), label: x(l, "colCost"), kind: "num", cell: (r) => (r.cost ? <Amount amount={r.cost} currency={r.currency} exact={exact} /> : <span className="b08r-muted">{x(l, "notGiven")}</span>) },
    { key: "rule", col: "b08x-c-rule", header: x(l, "colRule"), label: x(l, "colRule"), cell: (r) => <RuleCell l={l} line={r} layers={data.layers} /> },
    { key: "source", col: "b08x-c-source", header: x(l, "colSource"), label: x(l, "colSource"), cell: (r) => <SourceCell context={context} l={l} line={r} period={data.period} lang={lang} /> },
  ];
  const groups = single ? [{ account: "", rows: visible }] : accounts.map((a) => ({ account: a.account, rows: visible.filter((r) => r.account === a.account) })).filter((g) => g.rows.length > 0);
  return (
    <section className="b08x-section" aria-labelledby="b08x-lines-title">
      <h3 id="b08x-lines-title">{x(l, "linesHead")}</h3>
      {visible.length === 0 ? <p>{x(l, "noLines")}</p> : groups.map((g) => (
        <div key={g.account || "all"} className="b08x-account-group">
          {g.account && <h4><Fill text={xRaw(l, "accountHead")} values={{ account: <Id v={g.account} /> }} /></h4>}
          <DataTable id={`b08x-lines-${g.account || "all"}`} l={l} label={x(l, "linesHead")} columns={columns} rows={g.rows} rowKey={(r) => `${r.candidate}|${r.id}`} className="b08x-lines-table" />
        </div>
      ))}
      <p className="b08r-muted b08x-unit-note">{x(l, "unitNote")}</p>
      <ExplainTotals l={l} data={data} lines={lines} exact={exact} />
      <p className="b08r-count" role="status">{x(l, "shownOf", { shown: visible.length, listed: t.listed })}</p>
      {moreFailed && <p className="b08r-error-line" role="alert">{x(l, "moreFailed")}</p>}
      {(next || shown < items.length) && <Button busy={more} onClick={onMore}>{x(l, "moreLines")}</Button>}
    </section>
  );
}
