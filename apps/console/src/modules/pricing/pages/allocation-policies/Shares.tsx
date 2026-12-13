import type { Locale } from "../../../../shared/types";
import type { Run } from "./api";
import { bearerLabel, c, residualReasonLabel, stepLabel } from "./copy";
import { Id, Ltr, Money, Section, When } from "./Parts";

function Target({ l, id, residual, reason }: { l: Locale; id: string; residual: boolean; reason: string }) {
  if (!residual) return <Id v={id} />;
  return <strong data-b03-residual="true">{c.remainderRow(l, reason ? residualReasonLabel(l, reason) : "")}</strong>;
}

export function SharesSection({ l, run, currency }: { l: Locale; run: Run; currency: string }) {
  const stepped = run.shares.some((s) => s.step);
  return (
    <Section id="b03-shares" title={c.sharesTitle(l)} note={c.sharesNote(l)}>
      {run.shares.length === 0 ? <p className="b03-text">{c.sharesNone(l)}</p> : (
        <div className="b03-table-wrap">
          <table className="b03-table" id="b03-share-table">
            <thead>
              <tr>
                <th scope="col">{c.colTarget(l)}</th>{stepped && <th scope="col">{c.colStep(l)}</th>}<th scope="col">{c.colBearer(l)}</th>
                <th scope="col" className="b03-num">{c.colWeight(l)}</th><th scope="col" className="b03-num">{c.colAmount(l)}</th>
              </tr>
            </thead>
            <tbody>
              {run.shares.map((s) => (
                <tr key={s.step + "|" + s.target} data-bearer={s.bearer} data-b03-residual={s.residual ? "true" : undefined}>
                  <th scope="row"><Target l={l} id={s.target} residual={s.residual} reason={run.residualReason} /></th>
                  {stepped && <td>{s.step ? stepLabel(l, s.step) : "—"}</td>}
                  <td>{bearerLabel(l, s.bearer)}{s.bearer !== "organization" && <> · <strong>{c.notBilled(l)}</strong></>}</td>
                  <td className="b03-num">{s.weight ? <Ltr v={s.weight} /> : "—"}</td>
                  <td className="b03-num"><Money amount={s.amount} currency={currency} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export function TotalsSection({ l, run, currency }: { l: Locale; run: Run; currency: string }) {
  return (
    <Section id="b03-totals" title={c.totalsTitle(l)} note={c.totalsNote(l)}>
      {run.totals.length === 0 ? <p className="b03-text">{c.totalsNone(l)}</p> : (
        <div className="b03-table-wrap">
          <table className="b03-table" id="b03-total-table">
            <thead><tr><th scope="col">{c.colTarget(l)}</th><th scope="col">{c.colBearer(l)}</th><th scope="col" className="b03-num">{c.colAmount(l)}</th></tr></thead>
            <tbody>
              {run.totals.map((t) => (
                <tr key={t.target} data-bearer={t.bearer}>
                  <th scope="row"><Target l={l} id={t.target} residual={t.target.startsWith(":")} reason={run.residualReason} /></th>
                  <td>{bearerLabel(l, t.bearer)}{t.bearer !== "organization" && <> · <strong>{c.notBilled(l)}</strong></>}</td>
                  <td className="b03-num"><Money amount={t.amount} currency={currency} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export function UsesSection({ l, run }: { l: Locale; run: Run }) {
  return (
    <Section id="b03-uses" title={c.usesTitle(l)} note={c.usesNote(l)}>
      {!run.wasPublished ? <p className="b03-text">{c.usesNotYet(l)}</p> : run.uses.length === 0 ? <p className="b03-text">{c.usesNone(l)}</p> : (
        <div className="b03-table-wrap">
          <table className="b03-table" id="b03-use-table">
            <thead><tr><th scope="col">{c.colTarget(l)}</th><th scope="col">{c.colConsumer(l)}</th><th scope="col">{c.colActor(l)}</th><th scope="col">{c.colTaken(l)}</th></tr></thead>
            <tbody>
              {run.uses.map((u) => (
                <tr key={u.sequence}>
                  <th scope="row"><Id v={u.target} /></th>
                  <td><Id v={u.consumerKind + ":" + u.consumerId} /></td>
                  <td><Id v={u.actor} /></td>
                  <td><When v={u.taken} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}
