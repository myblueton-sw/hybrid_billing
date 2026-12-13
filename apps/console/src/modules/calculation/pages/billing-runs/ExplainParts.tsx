import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { DataTable, type Column } from "../../../../shared/table/DataTable";
import type { Explanation, Layer, Line, Lines, Step } from "./explain-api";
import { numberText, percentOf, rateOf, sourceHref, unitCost } from "./explain-model";
import { chargeKind, excludedReason, stepLabel, x, xRaw } from "./explain-copy";
import { approvalLabel, c } from "./runs-copy";
import { Amount, Fill, Id, Ltr, MarginTable, MoneyLines, RowBadge, when } from "./RunParts";

const Num = ({ v }: { v: string }) => {
  const n = numberText(v);
  return <bdi dir="ltr" className="b08x-num" title={v}>{n.exact ? n.text : `≈ ${n.text}`}</bdi>;
};

export function ExplainTop({ l, data, exact }: { l: Locale; data: Explanation; exact: boolean }) {
  const top = data.top;
  return (
    <section className="b08x-section b08x-top" aria-labelledby="b08x-top-title">
      <h3 id="b08x-top-title">{x(l, "topHead")}</h3>
      <dl className="b08x-figures">
        <div><dt>{c.colCharge(l)}</dt><dd className="b08x-kpi"><MoneyLines l={l} money={top.charge} exact={exact} /></dd></div>
        <div className="b08x-wide"><dt>{c.costMarginHead(l)}</dt><dd><MarginTable l={l} margins={top.margin} exact={exact} /></dd></div>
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

function StepItem({ l, step }: { l: Locale; step: Step }) {
  return (
    <li>
      <span className="b08x-step-name">{stepLabel(l, step.name)}</span>{" "}
      <Num v={step.outcome || "—"} />
      {(step.basis || step.parameter) && (
        <span className="b08x-step-detail">
          {step.basis && <Fill text={xRaw(l, "stepFrom")} values={{ basis: <Num v={step.basis} /> }} />}
          {step.basis && step.parameter && " · "}
          {step.parameter && <Fill text={xRaw(l, "stepParam")} values={{ parameter: <Ltr v={step.parameter} /> }} />}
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
          <p className="b08x-rule"><Fill text={xRaw(l, "ruleTotal")} values={{ rule: <Id v={t.rule} />, total: <Ltr v={t.total ? `${t.total} ${layer.currency}` : "—"} /> }} /></p>
          <ol className="b08x-steps">{t.steps.map((s, j) => <StepItem key={s.name + j} l={l} step={s} />)}</ol>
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

function ChargeCell({ l, line, exact }: { l: Locale; line: Line; exact: boolean }) {
  if (line.excluded) return <span>{x(l, "excludedLine", { reason: excludedReason(l, line.excluded) })}</span>;
  if (line.charges.length === 0) return <span className="b08r-muted">{line.notSold ? x(l, "notSoldLine", { outcome: line.notSold }) : x(l, "noCharge")}</span>;
  return <span className="b08r-lines">{line.charges.map((ch, i) => <Amount key={i} amount={ch.amount} currency={ch.currency} exact={exact} />)}</span>;
}

function SourceCell({ l, line, period, lang }: { l: Locale; line: Line; period: string; lang: string }) {
  const first = line.sources[0];
  if (!first) return <span className="b08r-muted">{x(l, "noSource")}</span>;
  return (
    <a href={sourceHref(line, period, lang)} title={x(l, "sourceLink")}>
      <Fill text={xRaw(l, "sourceRow")} values={{ position: <Ltr v={first.position} />, document: <Id v={first.document} /> }} />
      {line.sources.length > 1 && <> <Ltr v={`(+${line.sources.length - 1})`} /></>}
    </a>
  );
}

export function ExplainLines({ l, data, lines, items, next, exact, lang, more, moreFailed, onMore }: {
  l: Locale; data: Explanation; lines: Lines; items: readonly Line[]; next: string; exact: boolean; lang: string; more: boolean; moreFailed: boolean; onMore: () => void;
}) {
  const t = lines.totals;
  const columns: Column<Line>[] = [
    { key: "account", col: "b08x-c-account", header: x(l, "colAccount"), label: x(l, "colAccount"), rowHeader: true, cell: (r) => <Id v={r.account} /> },
    { key: "service", col: "b08x-c-service", header: x(l, "colService"), label: x(l, "colService"), cell: (r) => (r.service ? <span dir="auto">{r.service}</span> : <span className="b08r-muted">{x(l, "notGiven")}</span>) },
    { key: "sku", col: "b08x-c-sku", header: x(l, "colSku"), label: x(l, "colSku"), cell: (r) => (r.sku ? <Id v={r.sku} /> : <span className="b08r-muted">{x(l, "notGiven")}</span>) },
    { key: "quantity", col: "b08x-c-quantity", header: x(l, "colQuantity"), label: x(l, "colQuantity"), kind: "num", cell: (r) => (r.quantity ? <Ltr v={r.quantity} /> : <span className="b08r-muted">{x(l, "notGiven")}</span>) },
    { key: "unit", col: "b08x-c-unit", header: x(l, "colUnit"), label: x(l, "colUnit"), kind: "num", cell: (r) => { const u = unitCost(r.cost, r.quantity); return u ? <Ltr v={`${u} ${r.currency}`} /> : ""; } },
    { key: "cost", col: "b08x-c-cost", header: x(l, "colCost"), label: x(l, "colCost"), kind: "num", cell: (r) => (r.cost ? <Amount amount={r.cost} currency={r.currency} exact={exact} /> : <span className="b08r-muted">{x(l, "notGiven")}</span>) },
    { key: "rule", col: "b08x-c-rule", header: x(l, "colRule"), label: x(l, "colRule"), cell: (r) => <RuleCell l={l} line={r} layers={data.layers} /> },
    { key: "charge", col: "b08x-c-charge", header: x(l, "colCharge"), label: x(l, "colCharge"), kind: "num", cell: (r) => <ChargeCell l={l} line={r} exact={exact} /> },
    { key: "source", col: "b08x-c-source", header: x(l, "colSource"), label: x(l, "colSource"), cell: (r) => <SourceCell l={l} line={r} period={data.period} lang={lang} /> },
  ];
  return (
    <section className="b08x-section" aria-labelledby="b08x-lines-title">
      <h3 id="b08x-lines-title">{x(l, "linesHead")}</h3>
      <div className="b08x-totals" aria-labelledby="b08x-totals-title">
        <h4 id="b08x-totals-title">{x(l, "totalsHead")}</h4>
        <p>{x(l, "totalsCount", { count: t.count, listed: t.listed, excluded: t.excluded, notSold: t.notSold })}</p>
        <dl className="b08x-facts">
          <div><dt>{x(l, "totalsCost")}</dt><dd>{t.cost.length ? <MoneyLines l={l} money={t.cost} exact={exact} /> : x(l, "totalsNone")}</dd></div>
          <div><dt>{x(l, "totalsCharge")}</dt><dd>{t.lineCharge.length ? <MoneyLines l={l} money={t.lineCharge} exact={exact} /> : x(l, "totalsNone")}</dd></div>
          <div><dt>{x(l, "totalsFees")}</dt><dd>{t.unattached.length ? <MoneyLines l={l} money={t.unattached} exact={exact} /> : x(l, "totalsNone")}</dd></div>
        </dl>
        <p className="b08r-muted">{t.complete ? x(l, "totalsServer") : x(l, "totalsIncomplete")}</p>
      </div>
      <p className="b08r-muted b08x-unit-note">{x(l, "unitNote")}</p>
      {items.length === 0 ? <p>{x(l, "noLines")}</p> : (
        <DataTable id="b08x-lines" l={l} label={x(l, "linesHead")} columns={columns} rows={items} rowKey={(r) => `${r.candidate}|${r.id}`} className="b08x-lines-table" />
      )}
      <p className="b08r-count" role="status">{x(l, "shownOf", { shown: items.length, listed: t.listed })}</p>
      {moreFailed && <p className="b08r-error-line" role="alert">{x(l, "moreFailed")}</p>}
      {next && <Button busy={more} onClick={onMore}>{x(l, "moreLines")}</Button>}
    </section>
  );
}
