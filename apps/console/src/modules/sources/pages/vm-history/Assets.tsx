import { useId, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import type { Asset, AssetDetail, AssetPage, Dimension, Outcome, Paged, Usage } from "./api";
import { vc, type Key } from "./copy";
import { grouped, megajoulesOfJoules, seconds, stampText, validPeriod } from "./format";
import { currentHash, hashWith } from "./model";
import { Code, End, Facts, Num, Stamp, Worded } from "./parts";
import { basisWords, kindWords, quantityWords, reasonWords, roleWords } from "./words";

const kindText = (l: Locale, kind: string) => (kind === "vm" ? vc(l, "kindVM") : kind === "host" ? vc(l, "kindHost") : <Code l={l} v={kind} />);
const billable = (o: Outcome) => o.result === "complete" || o.result === "settled";
const cols = (widths: number[]) => <colgroup>{widths.map((w, n) => <col key={n} className={"vm-w" + w} />)}</colgroup>;

function Lifetime({ l, a }: { l: Locale; a: Asset }) {
  return a.deleted ? <><Stamp l={l} at={a.created} /> – <Stamp l={l} at={a.deleted} /></> : <time dateTime={a.created}>{vc(l, "since", { from: stampText(l, a.created) })}</time>;
}

export function AssetList({ l, page, after, selected, onSelect }: { l: Locale; page: AssetPage; after: string; selected: string; onSelect: (id: string) => void }) {
  if (page.assets.length === 0) return <p id="vm-assets-count" tabIndex={-1} className="vm-empty">{after ? vc(l, "noneShown") : vc(l, "noAssets")}</p>;
  return (
    <>
      <p id="vm-assets-count" tabIndex={-1} className="vm-count" role="status">{vc(l, page.more ? "shownMore" : "shownEnd", { n: page.assets.length })}</p>
      <div className="table-wrap">
        <table className="data-table row-list vm-assets">
          <caption className="visually-hidden">{vc(l, "assets")}</caption>
          {cols([50, 18, 32])}
          <thead><tr><th scope="col">{vc(l, "colAsset")}</th><th scope="col">{vc(l, "colKind")}</th><th scope="col">{vc(l, "colLifetime")}</th></tr></thead>
          <tbody>{page.assets.map((a) => (
            <tr key={a.id} aria-current={a.id === selected ? "true" : undefined}>
              <th scope="row" data-label={vc(l, "colAsset")}>
                <button type="button" className="vm-link cell-id" data-asset-button={a.id} aria-label={vc(l, "open", { id: a.id })} onClick={() => onSelect(a.id)}><bdi dir="ltr">{a.id}</bdi></button>
              </th>
              <td data-label={vc(l, "colKind")}>{kindText(l, a.kind)}</td>
              <td data-label={vc(l, "colLifetime")}><Lifetime l={l} a={a} /></td>
            </tr>
          ))}</tbody>
        </table>
      </div>
    </>
  );
}

export function AssetPager({ l, after, more, busy, onFirst, onNext }: { l: Locale; after: string; more: boolean; busy: boolean; onFirst: () => void; onNext: () => void }) {
  if (!after && !more) return null;
  const act = (f: () => void) => () => { if (!busy) f(); };
  return (
    <div className="vm-pager">
      {after && <button type="button" className="live-secondary vm-button" aria-disabled={busy ? "true" : undefined} onClick={act(onFirst)}>{vc(l, "firstPage")}</button>}
      {more && <button type="button" className="live-secondary vm-button" aria-disabled={busy ? "true" : undefined} onClick={act(onNext)}>{vc(l, "nextPage")}</button>}
    </div>
  );
}

function Table({ l, title, heads, widths, rows, lead, more, onMore }: {
  l: Locale; title: Key; heads: [Key, boolean?][]; widths?: number[]; rows: ReactNode[][]; lead?: ReactNode; more?: boolean; onMore?: () => void;
}) {
  return (
    <section className="vm-block" aria-label={vc(l, title)}>
      <h4>{vc(l, title)}</h4>
      {lead}
      {rows.length === 0 ? <p className="vm-empty">{vc(l, "noneShown")}</p> : (
        <div className="table-wrap">
          <table className="data-table row-list">
            <caption className="visually-hidden">{vc(l, title)}</caption>
            {widths && cols(widths)}
            <thead><tr>{heads.map(([h, numeric]) => <th key={h} scope="col" className={numeric ? "cell-num" : undefined}>{vc(l, h)}</th>)}</tr></thead>
            <tbody>{rows.map((cells, n) => (
              <tr key={n}>{cells.map((c, i) => <td key={i} data-label={vc(l, heads[i][0])} className={heads[i][1] ? "cell-num" : undefined}>{c}</td>)}</tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {more && onMore && <button type="button" className="live-secondary vm-button" onClick={onMore}>{vc(l, "showMore", { what: vc(l, title) })}</button>}
    </section>
  );
}

const size = (l: Locale, s: { value: string; unit: string }) => (s.value ? <bdi dir="ltr">{s.value} {s.unit}</bdi> : vc(l, "notStated"));
const dim = (l: Locale, d: Dimension) => <Num l={l} v={grouped(d.integral)} />;

export function resultText(l: Locale, o: Outcome, settled = 0): ReactNode {
  if (o.covered === 0 && o.uncovered === 0) return vc(l, "resultNoData");
  if (o.result === "complete") return vc(l, "resultComplete");
  if (o.result === "settled") return vc(l, "resultSettled", { n: seconds(settled) });
  if (o.result === "incomplete") return vc(l, "resultIncomplete");
  if (o.result === "not_applicable") return vc(l, "resultNotApplicable");
  return <Code l={l} v={o.result} />;
}

const reasons = (l: Locale, r: string[]) => (r.length ? <ul className="vm-codes">{r.map((c) => <li key={c}><Worded l={l} words={reasonWords} code={c} /></li>)}</ul> : vc(l, "none"));

export function UsageResult({ l, usage, synthetic }: { l: Locale; usage: Usage; synthetic: boolean }) {
  const amount = (o: Outcome, value: string) => (!billable(o) ? <span className="vm-secondary">{vc(l, "amountWithheld")}</span> : <Num l={l} v={value} />);
  const rows: [ReactNode, Outcome, ReactNode, number][] = [
    [vc(l, "measureConfiguration"), usage.configuration, <span key="e" className="vm-secondary">{vc(l, "seeEntries")}</span>, 0],
    [vc(l, "measureEnergy"), usage.energy, amount(usage.energy, usage.energy.joules ? megajoulesOfJoules(usage.energy.joules) : ""), usage.energy.settled],
    ...usage.used.map((u) => [<Worded key="q" l={l} words={quantityWords} code={u.quantity} values={{ unit: u.unit }} />, u, amount(u, grouped(u.total)), 0] as [ReactNode, Outcome, ReactNode, number]),
  ];
  const c = usage.configuration;
  return (
    <div className="vm-usage" data-usage="">
      {synthetic && <p><StatusWord l={l} kind="note" />{vc(l, "syntheticResult")}</p>}
      <div className="table-wrap">
        <table className="data-table row-list">
          <caption className="visually-hidden">{vc(l, "usage")}</caption>
          {cols([18, 14, 12, 12, 16, 28])}
          <thead><tr>
            <th scope="col">{vc(l, "colMeasure")}</th><th scope="col">{vc(l, "colResult")}</th><th scope="col" className="cell-num">{vc(l, "colCovered")}</th>
            <th scope="col" className="cell-num">{vc(l, "colUncovered")}</th><th scope="col" className="cell-num">{vc(l, "colAmount")}</th><th scope="col">{vc(l, "colReasons")}</th>
          </tr></thead>
          <tbody>{rows.map(([label, o, value, settled], n) => (
            <tr key={n} data-result={o.result}>
              <th scope="row" data-label={vc(l, "colMeasure")}>{label}</th>
              <td data-label={vc(l, "colResult")}>{resultText(l, o, settled)}</td>
              <td data-label={vc(l, "colCovered")} className="cell-num"><Num l={l} v={seconds(o.covered)} /></td>
              <td data-label={vc(l, "colUncovered")} className="cell-num"><Num l={l} v={seconds(o.uncovered)} /></td>
              <td data-label={vc(l, "colAmount")} className="cell-num">{value}</td>
              <td data-label={vc(l, "colReasons")}>{reasons(l, o.reasons)}</td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <Table l={l} title="entries" heads={[["colOrganisation"], ["colSeconds", true], ["colCPU", true], ["colMemory", true], ["colDisk", true]]} widths={[22, 12, 18, 24, 24]}
        lead={c.result === "incomplete" ? <p><StatusWord l={l} kind="note" />{vc(l, "entriesIncomplete")}</p> : undefined}
        rows={[...c.entries.map((e) => [<Code key="o" l={l} v={e.organization} />, <Num key="s" l={l} v={seconds(e.seconds)} />, dim(l, e.cpu), dim(l, e.memory), dim(l, e.disk)]),
          ...(c.none ? [[<span key="n" data-none="">{vc(l, "noKey")}</span>, <Num key="s" l={l} v={seconds(c.none.seconds)} />, dim(l, c.none.cpu), dim(l, c.none.memory), dim(l, c.none.disk)]] : [])]} />
      {usage.energy.counters.length > 0 && (
        <Table l={l} title="counterEnergy" heads={[["colCounter"], ["colRole"], ["colSeconds", true], ["colEnergy", true]]}
          rows={usage.energy.counters.map((k) => [<Code key="c" l={l} v={k.counter} />, <Worded key="r" l={l} words={roleWords} code={k.role} />, <Num key="s" l={l} v={seconds(k.seconds)} />,
            k.joules ? <Num key="e" l={l} v={megajoulesOfJoules(k.joules)} /> : <span key="e" className="vm-secondary">{vc(l, "notCounted")}</span>])} />
      )}
    </div>
  );
}

export function UsageForm({ l, from, to, onShow }: { l: Locale; from: string; to: string; onShow: (from: string, to: string) => void }) {
  const [a, setA] = useState(from), [b, setB] = useState(to);
  const [wrong, setWrong] = useState(false);
  const hint = useId(), error = useId();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const ok = validPeriod(a.trim(), b.trim());
    setWrong(!ok);
    if (ok) onShow(a.trim(), b.trim());
  };
  const described = wrong ? `${hint} ${error}` : hint;
  return (
    <form className="vm-form" onSubmit={submit} noValidate>
      <label className="vm-field"><span>{vc(l, "from")}</span><input dir="ltr" value={a} onChange={(e) => setA(e.target.value)} spellCheck={false} aria-describedby={described} aria-invalid={wrong ? "true" : undefined} /></label>
      <label className="vm-field"><span>{vc(l, "to")}</span><input dir="ltr" value={b} onChange={(e) => setB(e.target.value)} spellCheck={false} aria-describedby={described} aria-invalid={wrong ? "true" : undefined} /></label>
      <button type="submit" className="live-secondary vm-button">{vc(l, "showUsage")}</button>
      <p id={hint} className="vm-secondary vm-form-note">{vc(l, "periodHint")} {vc(l, "usageWindow")}</p>
      {wrong && <p id={error} className="vm-form-note service-field-error" role="alert">{vc(l, "periodError")}</p>}
    </form>
  );
}

export function AssetFacts({ l, source, detail, onMore, usage }: {
  l: Locale; source: string; detail: AssetDetail; onMore: (name: "spans_after" | "placements_after" | "counters_after", value: string) => void; usage: ReactNode;
}) {
  const a = detail.asset;
  const lastOf = <T,>(p: Paged<T>, key: (x: T) => string) => (p.items.length ? key(p.items[p.items.length - 1]) : "");
  return (
    <div className="vm-detail" data-asset={a.id}>
      <Facts rows={[
        [vc(l, "colKind"), kindText(l, a.kind)],
        [vc(l, "created"), <Stamp key="c" l={l} at={a.created} />], [vc(l, "deleted"), a.deleted ? <Stamp key="d" l={l} at={a.deleted} /> : vc(l, "stillPresent")],
        [vc(l, "reportedLabel"), a.origins > 0 ? vc(l, "reportedBy", { n: a.origins }) : vc(l, "notStated")],
        ...(a.instanceUuid ? [[vc(l, "instance"), <Code key="u" l={l} v={a.instanceUuid} />] as [string, ReactNode]] : []),
      ]} />
      <p className="vm-links">
        <a href={hashWith(currentHash(), { view: "intervals", source, asset: a.id })}>{vc(l, "linkRecords")}</a>
        {a.kind === "host" && <> · <a href={hashWith(currentHash(), { view: "attribution", source, host: a.id, asset: "" })}>{vc(l, "linkAttribution")}</a></>}
      </p>
      <section className="vm-block" aria-label={vc(l, "usage")}>
        <h4>{vc(l, "usage")}</h4>
        {usage}
      </section>
      <Table l={l} title="spans" heads={[["from"], ["to"], ["colCPUs", true], ["colMemorySize", true], ["colDiskSize", true], ["colOrganisation"], ["colBasis"]]} widths={[15, 15, 8, 12, 12, 20, 18]}
        rows={detail.spans.items.map((s) => [<Stamp key="f" l={l} at={s.from} />, <End key="t" l={l} at={s.to} />, <Num key="c" l={l} v={s.cpus} />, size(l, s.memory), size(l, s.disk),
          <Code key="o" l={l} v={s.organization} />, <Worded key="b" l={l} words={basisWords} code={s.basis} />])}
        more={detail.spans.more} onMore={() => onMore("spans_after", lastOf(detail.spans, (s) => s.from))} />
      <Table l={l} title="placements" heads={[[a.kind === "host" ? "colVM" : "colHost"], ["from"], ["to"], ["colBasis"]]} widths={[34, 22, 22, 22]}
        rows={detail.placements.items.map((p) => [<Code key="o" l={l} v={a.kind === "host" ? p.vm : p.host} />, <Stamp key="f" l={l} at={p.from} />, <End key="t" l={l} at={p.to} />,
          <Worded key="b" l={l} words={basisWords} code={p.basis} />])}
        more={detail.placements.more} onMore={() => onMore("placements_after", lastOf(detail.placements, (p) => p.from))} />
      <Table l={l} title="counters" heads={[["colCounter"], ["colQuantity"], ["colUnit"], ["colInterval", true], ["colKind"], ["colMeter"], ["colRole"]]} widths={[22, 12, 12, 8, 16, 10, 20]}
        rows={detail.counters.items.map((k) => [<Code key="i" l={l} v={k.id} />, <Worded key="q" l={l} words={quantityWords} code={k.quantity} values={{ unit: k.unit }} />, <Code key="u" l={l} v={k.unit} />,
          <Num key="n" l={l} v={k.interval ? seconds(k.interval) : ""} />, <Worded key="k" l={l} words={kindWords} code={k.kind} />, k.meter ? <Code key="m" l={l} v={k.meter} /> : vc(l, "notStated"), <Worded key="r" l={l} words={roleWords} code={k.role} />])}
        more={detail.counters.more} onMore={() => onMore("counters_after", lastOf(detail.counters, (k) => k.id))} />
    </div>
  );
}
