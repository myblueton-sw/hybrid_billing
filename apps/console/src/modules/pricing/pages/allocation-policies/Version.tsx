import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { PoolDetail } from "./api";
import { poolHref } from "./model";
import { bearerLabel, c, commonKeyLabel, denominatorLabel, stepLabel } from "./copy";
import { ApprovalBadge, Facts, Ltr, Money, Period, Person, Section } from "./Parts";

export function VersionSection({ l, detail, viewer }: { l: Locale; detail: PoolDetail; viewer: string }) {
  const v = detail.version;
  const items: [string, ReactNode][] = [
    [c.facts.total(l), <Money amount={v.total} currency={v.currency} />],
    [c.facts.quantum(l), <Ltr v={v.quantum} />],
  ];
  if (v.steps.length === 0) {
    items.push([c.facts.basis(l), denominatorLabel(l, v.denominator)]);
    if (v.capacity) items.push([c.facts.capacity(l), <Ltr v={v.capacity} />]);
    items.push([c.facts.residualBearer(l), bearerLabel(l, v.residualBearer)]);
  }
  items.push([c.facts.algorithm(l), <Ltr v={v.algorithm} />], [c.facts.opener(l), <Person l={l} id={v.opener} viewer={viewer} />], [c.facts.approver(l), <Person l={l} id={v.approver} viewer={viewer} />]);
  return (
    <Section id="b03-version" title={c.versionTitle(l)}>
      <Facts items={items} />
      {v.steps.length > 0 && (
        <>
          <h4>{c.stepsTitle(l)}</h4>
          <p className="b03-muted b03-text">{c.stepsNote(l)}</p>
          <div className="b03-table-wrap">
            <table className="b03-table" id="b03-steps">
              <thead><tr><th scope="col">{c.colStep(l)}</th><th scope="col" className="b03-num">{c.colAmount(l)}</th><th scope="col">{c.colRule(l)}</th></tr></thead>
              <tbody>
                {v.steps.map((s, i) => (
                  <tr key={s.kind + i}>
                    <th scope="row">{stepLabel(l, s.kind)}</th>
                    <td className="b03-num"><Money amount={s.amount} currency={v.currency} /></td>
                    <td>
                      {s.key ? commonKeyLabel(l, s.key) : denominatorLabel(l, s.denominator)}
                      {s.capacity && <> · {c.facts.capacity(l)} <Ltr v={s.capacity} /></>}
                      {s.residualBearer && <> · {c.facts.residualBearer(l)} {bearerLabel(l, s.residualBearer)}</>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </Section>
  );
}

export function History({ l, detail, query, viewer }: { l: Locale; detail: PoolDetail; query: URLSearchParams; viewer: string }) {
  const shown = detail.version.version;
  return (
    <Section id="b03-history" title={c.historyTitle(l)}>
      <div className="b03-table-wrap">
        <table className="b03-table" id="b03-versions">
          <thead>
            <tr>
              <th scope="col">{c.colVersion(l)}</th><th scope="col">{c.colPeriod(l)}</th><th scope="col" className="b03-num">{c.colTotal(l)}</th><th scope="col">{c.facts.approval(l)}</th><th scope="col">{c.facts.opener(l)}</th>
            </tr>
          </thead>
          <tbody>
            {[...detail.versions].reverse().map((r) => (
              <tr key={r.version} aria-current={r.version === shown ? "true" : undefined}>
                <th scope="row">
                  {r.version === shown ? <strong><Ltr v={"v" + r.version} /> <span className="b03-muted">({c.shown(l)})</span></strong> : <a href={poolHref(query, detail.id, r.version)}><Ltr v={"v" + r.version} /></a>}
                </th>
                <td><Period l={l} start={r.start} end={r.end} /></td>
                <td className="b03-num"><Money amount={r.total} currency={r.currency} /></td>
                <td><ApprovalBadge l={l} approval={r.approval} /></td>
                <td><Person l={l} id={r.opener} viewer={viewer} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Section>
  );
}
