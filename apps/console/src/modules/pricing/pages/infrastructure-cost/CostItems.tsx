import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { Component, PoolDetail, Registered, Version } from "./api";
import { assetGate, inclusions, isMultiple, offQuantum, stamp } from "./model";
import { assetKindLabel, bearerLabel, c, coverKindLabel, gradeLabel, kindLabel, measureLabel } from "./copy";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import { Id, Ltr, Money, Section } from "./Parts";

function Table({ head, children, id }: { head: ReactNode[]; children: ReactNode; id?: string }) {
  return (
    <div className="b01-table-wrap">
      <table className="b01-table" id={id}>
        <thead><tr>{head.map((h, i) => <th key={i} scope="col">{h}</th>)}</tr></thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

function ComponentAmount({ l, item, currency, quantum }: { l: Locale; item: Component; currency: string; quantum: string }) {
  if (item.amount && quantum) {
    return (
      <span className="b01-lines">
        <Money amount={item.amount} currency={currency} exact />
        {!item.includedIn && !isMultiple(item.amount, quantum) && <strong data-b01-off-quantum="true">{c.offQuantum(l, quantum)}</strong>}
      </span>
    );
  }
  if (item.amount) return <Money amount={item.amount} currency={currency} />;
  if (item.kind === "depreciation" || item.kind === "lease") return <span className="b01-muted">{c.fromSchedule(l)}</span>;
  return <strong>{c.amountNotKnown(l)}</strong>;
}

function ComponentDetail({ l, item }: { l: Locale; item: Component }) {
  const parts: ReactNode[] = [];
  if (item.includedIn) parts.push(<strong key="in">{c.includedIn(l, item.includedIn)}</strong>);
  if (item.entry) parts.push(<span key="entry">{c.entry(l, stamp(item.entry))}</span>);
  if (item.power) {
    parts.push(<span key="power">{c.power(l, gradeLabel(l, item.power.grade))}{item.power.pue && <> · <Ltr v={c.pue(l, item.power.pue)} /></>}{item.power.source && <> · <Id v={item.power.source} /></>}</span>);
  }
  if (item.target) parts.push(<span key="target">{c.directTo(l, item.target)}</span>);
  return parts.length ? <span className="b01-lines">{parts}</span> : <>—</>;
}

export function Components({ l, v }: { l: Locale; v: Version }) {
  return (
    <Section id="b01-components" title={c.componentsTitle(l)}>
      {v.components.length === 0 ? <p className="b01-text">{c.componentsNone(l)}</p> : (
        <Table id="b01-components-table" head={[c.colItem(l), c.colType(l), <span className="b01-num-head">{c.colAmount(l)}</span>, c.colAsset(l), c.colEvidence(l), c.colDetail(l)]}>
          {v.components.map((item) => (
            <tr key={item.id} data-kind={item.kind} data-included={item.includedIn ? "true" : undefined}>
              <th scope="row"><Id v={item.id} /></th>
              <td>{kindLabel(l, item.kind)}</td>
              <td className="b01-num"><ComponentAmount l={l} item={item} currency={v.currency} quantum={offQuantum(v) ? v.quantum : ""} /></td>
              <td>{item.asset ? <Id v={item.asset} /> : "—"}</td>
              <td><Id v={item.evidence} /></td>
              <td><ComponentDetail l={l} item={item} /></td>
            </tr>
          ))}
        </Table>
      )}
    </Section>
  );
}

export function Assets({ l, v }: { l: Locale; v: Version }) {
  const sums = new Map(v.assetSums.map((s) => [s.asset, s.sum]));
  return (
    <Section id="b01-assets" title={c.assetsTitle(l)}>
      {v.assets.length === 0 ? <p className="b01-text">{c.assetsNone(l)}</p> : (
        <Table head={[c.colAsset(l), c.colKind(l), c.colMethod(l), <span className="b01-num-head">{c.colAcquisition(l)}</span>, <span className="b01-num-head">{c.colAssetSum(l)}</span>]}>
          {v.assets.map((a) => (
            <tr key={a.id}>
              <th scope="row"><Id v={a.id} /></th>
              <td>{assetKindLabel(l, a.kind)}</td>
              <td>{kindLabel(l, a.method)}</td>
              <td className="b01-num">{a.acquisition ? <Money amount={a.acquisition} currency={v.currency} /> : "—"}</td>
              <td className="b01-num">{sums.has(a.id) ? <Money amount={sums.get(a.id)!} currency={v.currency} /> : <span className="b01-muted">{c.notCalculatedYet(l)}</span>}</td>
            </tr>
          ))}
        </Table>
      )}
    </Section>
  );
}

export function RegisteredAssets({ l, assets, viewer, action }: { l: Locale; assets: Registered[]; viewer: string; action: (asset: Registered) => ReactNode }) {
  return (
    <Section id="b01-registered" title={c.registeredTitle(l)} note={c.registeredNote(l)}>
      {assets.length === 0 ? <p className="b01-text">{c.registeredNone(l)}</p> : (
        <ul className="b01-cards">
          {assets.map((a) => (
            <li key={a.id} className="b01-card" data-b01-asset={a.id}>
              <p><strong><Id v={a.id} /></strong> · <span className="b01-muted">{c.colExternal(l)}</span> <Id v={a.external} /></p>
              <p className="b01-muted">{kindLabel(l, a.method)} · <Ltr v={a.currency} /> · {c.usedBy(l, a.used)}</p>
              <dl className="b01-facts">
                <div>
                  <dt>{c.colApproved(l)}</dt>
                  <dd>{a.approved ? <>{c.revisionLine(l, a.approved.number, "\u2068" + moneyText(a.approved.cap, a.currency, false) + "\u2069", "\u2068" + a.approved.approver + "\u2069")} · {c.entries(l, a.approved.entries.length)}</> : c.none(l)}</dd>
                </div>
                <div>
                  <dt>{c.colPending(l)}</dt>
                  <dd>{a.pending ? <>{c.pendingLine(l, a.pending.number, "\u2068" + a.pending.author + "\u2069")}{a.pending.author === viewer && <> <span className="b01-muted">{c.youMark(l)}</span></>} · {c.entries(l, a.pending.entries.length)}</> : c.none(l)}</dd>
                </div>
              </dl>
              {assetGate(a, viewer) && action(a)}
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

export function Covers({ l, v }: { l: Locale; v: Version }) {
  return (
    <Section id="b01-covers" title={c.coversTitle(l)} note={c.coversNote(l)}>
      {v.covers.length === 0 ? <p className="b01-text">{c.coversNone(l)}</p> : (
        <Table head={[c.colKind(l), c.colSource(l), c.colHost(l), c.colExcluding(l)]}>
          {v.covers.map((cv, i) => (
            <tr key={i}>
              <th scope="row">{coverKindLabel(l, cv.kind)}</th>
              <td><Id v={cv.source} /></td>
              <td>{cv.id ? <Id v={cv.id} /> : "—"}</td>
              <td>{cv.excluding.length ? <span className="b01-lines">{cv.excluding.map((x) => <Id key={x} v={x} />)}</span> : "—"}</td>
            </tr>
          ))}
        </Table>
      )}
    </Section>
  );
}

export function BasisSection({ l, v }: { l: Locale; v: Version }) {
  const b = v.basis;
  return (
    <Section id="b01-basis" title={c.basisTitle(l)}>
      {!b ? <p className="b01-text"><strong>{c.basisNone(l)}</strong></p> : (
        <>
          <dl className="b01-facts">
            <div><dt>{c.measure(l)}</dt><dd>{measureLabel(l, b.measure)} · <Id v={b.id} /></dd></div>
            <div><dt>{c.capacity(l)}</dt><dd>{b.capacity ? <Ltr v={b.capacity} /> : "—"}</dd></div>
            {b.withoutWeight > 0 && <div><dt>{c.colWeight(l)}</dt><dd><strong>{c.withoutWeight(l, b.withoutWeight)}</strong></dd></div>}
            {b.provenance.length > 0 && <div><dt>{c.provenance(l)}</dt><dd className="b01-lines">{b.provenance.map((p) => <span key={p.record + p.revision}>{c.provenanceLine(l, "\u2068" + p.record + "\u2069", p.revision)}</span>)}</dd></div>}
          </dl>
          <Table head={[c.colTarget(l), c.colBearer(l), <span className="b01-num-head">{c.colWeight(l)}</span>, c.colIdleFlag(l)]}>
            {b.targets.map((t) => (
              <tr key={t.id} data-bearer={t.bearer}>
                <th scope="row"><Id v={t.id} /></th>
                <td>{bearerLabel(l, t.bearer)}</td>
                <td className="b01-num">{t.weight ? <Ltr v={t.weight} /> : <strong>{c.weightMissing(l)}</strong>}</td>
                <td>{t.idle ? <strong>{c.yes(l)}</strong> : c.no(l)}</td>
              </tr>
            ))}
          </Table>
        </>
      )}
    </Section>
  );
}

export function CostsTab({ l, detail, viewer, assetAction }: { l: Locale; detail: PoolDetail; viewer: string; assetAction: (asset: Registered) => ReactNode }) {
  const v = detail.version;
  return (
    <>
      <Components l={l} v={v} />
      <Assets l={l} v={v} />
      <RegisteredAssets l={l} assets={detail.registered} viewer={viewer} action={assetAction} />
      <Covers l={l} v={v} />
      <BasisSection l={l} v={v} />
    </>
  );
}

export function ProductsTab({ l, detail }: { l: Locale; detail: PoolDetail }) {
  const v = detail.version;
  const rows = inclusions(detail);
  return (
    <Section id="b01-inclusions" title={c.inclusionsTitle(l)} note={c.inclusionsNote(l)}>
      {rows.length === 0 ? <p className="b01-text">{c.inclusionsNone(l)}</p> : (
        <Table head={[c.colItem(l), c.colType(l), <span className="b01-num-head">{c.colAmount(l)}</span>, c.colInto(l)]}>
          {rows.map((r) => (
            <tr key={r.item}>
              <th scope="row"><Id v={r.item} /></th>
              <td>{kindLabel(l, r.kind)}</td>
              <td className="b01-num">{r.amount ? <Money amount={r.amount} currency={v.currency} /> : <strong>{c.amountNotKnown(l)}</strong>}</td>
              <td><Id v={r.into} />{!r.known && <> <span className="b01-muted">({c.missingInto(l)})</span></>}</td>
            </tr>
          ))}
        </Table>
      )}
      {v.figures && <p className="b01-muted b01-text">{c.includedCounts(l, v.figures.includedKnown, v.figures.includedNotKnown)}</p>}
    </Section>
  );
}

