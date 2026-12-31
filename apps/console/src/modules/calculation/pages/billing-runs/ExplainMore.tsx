import type { Locale } from "../../../../shared/types";
import type { Evidence, Explanation, Recorded } from "./explain-api";
import { hintHref } from "./explain-model";
import { chargeKind, dataLabel, excludedReason, hintLabel, notChargedReason, sourceLabel, x, xRaw } from "./explain-copy";
import { Amount, Fill, Id, Ltr } from "./RunParts";

export function ExplainExcluded({ l, data }: { l: Locale; data: Explanation }) {
  return (
    <section className="b08x-section" id="b08x-excluded" tabIndex={-1} aria-labelledby="b08x-excluded-title">
      <h3 id="b08x-excluded-title">{x(l, "excludedHead")}</h3>
      {data.excluded.length === 0 ? <p className="b08r-muted">{x(l, "noneExcluded")}</p> : (
        <ul className="b08x-groups">
          {data.excluded.map((g) => (
            <li key={g.reason}>
              <p><strong>{x(l, "excludedGroup", { reason: excludedReason(l, g.reason), n: g.count })}</strong></p>
              <ul className="b08x-refs">
                {g.lines.map((r) => <li key={`${r.candidate}|${r.line}`}><Id v={r.account} /> · <Id v={r.line} /></li>)}
              </ul>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function ExplainFees({ l, data, exact }: { l: Locale; data: Explanation; exact: boolean }) {
  return (
    <section className="b08x-section" id="b08x-fees" tabIndex={-1} aria-labelledby="b08x-fees-title">
      <h3 id="b08x-fees-title">{x(l, "feesHead")}</h3>
      {data.unattached.length === 0 ? <p className="b08r-muted">{x(l, "noFees")}</p> : (
        <ul className="b08x-fees">
          {data.unattached.map((f, i) => (
            <li key={`${f.candidate}|${f.rule}|${i}`}>
              <span><Fill text={xRaw(l, "feeRule")} values={{ rule: <Id v={f.rule} />, kind: chargeKind(l, f.kind) }} /> · <Id v={f.account} /></span>
              <Amount amount={f.amount} currency={f.currency} exact={exact} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function ExplainNotCharged({ l, data, lang }: { l: Locale; data: Explanation; lang: string }) {
  return (
    <section className="b08x-section" id="b08x-nc" tabIndex={-1} aria-labelledby="b08x-nc-title">
      <h3 id="b08x-nc-title">{x(l, "notChargedHead")}</h3>
      {data.notCharged.length === 0 ? <p className="b08r-muted">{x(l, "noneNotCharged")}</p> : (
        <ul className="b08x-accounts">
          {data.notCharged.map((a, i) => {
            const href = a.action ? hintHref(a.action.command, lang) : "";
            const label = a.action ? hintLabel(l, a.action.command) : "";
            return (
              <li key={`${a.provider}|${a.account}|${i}`}>
                <p className="b08x-account-head"><Id v={a.account} /> <span className="b08r-muted">{a.provider ? <Id v={a.provider} /> : x(l, "providerUnknown")}</span></p>
                <p>{notChargedReason(l, a.reason)}</p>
                <p className="b08r-muted">{dataLabel(l, a.data)} · {sourceLabel(l, a.source)}{a.binding && <> · <Id v={a.binding} /></>}</p>
                {a.action && href && label ? (
                  <p className="b08x-hint"><a href={href}>{label}</a> <span className="b08r-muted">{x(l, "hintNote")}</span></p>
                ) : (
                  <p className="b08r-muted">{x(l, "noHint")}</p>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

function RecordedList({ items }: { items: Recorded }) {
  return <dl className="b08x-recorded">{items.map(([k, v]) => <div key={k}><dt><Ltr v={k} /></dt><dd><Id v={v} /></dd></div>)}</dl>;
}

function EvidenceItem({ l, ev }: { l: Locale; ev: Evidence }) {
  const input = new Map(ev.input);
  const reviewer = input.get("confirmed_by");
  const time = input.get("confirmed_at");
  return (
    <div className="b08x-evidence-item">
      <h4><bdi>{ev.account}</bdi> · <bdi>{ev.sourceVersion}</bdi></h4>
      <p>{l==="ko"?"원천 자료 확인 기록":l==="ar"?"سجل مراجعة المصدر":"Source review record"} · {reviewer ? <bdi>{reviewer}</bdi> : x(l,"notGiven")} {time && <time dir="ltr">{time.replace("T"," ").replace(/Z$/, " UTC")}</time>}</p>
      <details className="audit-fold">
      <summary>{l==="ko"?"감사 상세":l==="ar"?"تفاصيل التدقيق":"Audit details"}</summary>
      <p className="b08r-muted">{x(l, "evidenceNote")}</p>
      <Id v={ev.provider} />
      <dl className="b08x-facts">
        <div><dt>{x(l, "evCandidate")}</dt><dd><Id v={ev.candidate} /></dd></div>
        <div><dt>{x(l, "evDigest")}</dt><dd><Id v={ev.digest} /></dd></div>
        <div><dt>{x(l, "evApproval")}</dt><dd><Id v={ev.approval} /></dd></div>
        <div><dt>{x(l, "evRun")}</dt><dd><Id v={ev.run} /> · <Ltr v={ev.sourceVersion} /></dd></div>
        <div><dt>{x(l, "evMapping")}</dt><dd><Id v={ev.target} /> r<Ltr v={ev.mappingRevision} /> · <Id v={ev.mappingDigest} /></dd></div>
        <div><dt>{x(l, "evProfile")}</dt><dd><Id v={ev.profile} /> r<Ltr v={ev.profileRevision} /> · <Id v={ev.targetDigest} /></dd></div>
        <div><dt>{x(l, "evSource")}</dt><dd><Ltr v={ev.source.manifest} /> · <Id v={ev.source.content} /> · <Id v={ev.source.attribution} /></dd></div>
      </dl>
      {ev.input.length > 0 && <><h5>{x(l, "evInput")}</h5><RecordedList items={ev.input} /></>}
      {ev.binding.length > 0 && <><h5>{x(l, "evBinding")}</h5><RecordedList items={ev.binding} /></>}
    </details></div>
  );
}

export function ExplainEvidence({ l, data }: { l: Locale; data: Explanation }) {
  return (
    <details className="b08x-section b08x-evidence" id="b08x-evidence">
      <summary><span className="b08r-summary-title">{x(l, "evidenceHead")}</span></summary>
      {data.evidence.map((ev) => <EvidenceItem key={ev.candidate} l={l} ev={ev} />)}
    </details>
  );
}

export function ExplainBounds({ l, data }: { l: Locale; data: Explanation }) {
  const b = data.bounds;
  const notes: string[] = [];
  if (b.truncated || b.listed < b.candidates) notes.push(x(l, "boundsCandidates", { listed: b.listed, candidates: b.candidates }));
  for (const cut of b.linesTruncated) notes.push(x(l, "boundsLines", { candidate: cut.candidate, listed: cut.listed, total: cut.total }));
  if (b.accountsTruncated) notes.push(x(l, "boundsAccounts", { max: b.accountsMax }));
  if (notes.length === 0) return null;
  return <ul className="b08x-bounds" role="note">{notes.map((n) => <li key={n}>{n}</li>)}</ul>;
}
