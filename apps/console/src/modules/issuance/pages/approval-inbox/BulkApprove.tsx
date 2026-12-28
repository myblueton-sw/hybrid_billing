import { useEffect, useRef } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { moneyText, padMinor } from "../../../calculation/pages/billing-runs/runs-model";
import type { ApprovalRecord } from "./contract";
import { customerOf, totalsByCurrency } from "./inbox-model";
import { tally, type RowOutcome } from "./bulk";
import type { BulkBinding } from "./use-bulk";
import { ix, refusalText, type InboxKey } from "./inbox-copy";
import { dc, decisionMessage } from "./decision-copy";
import { unknown as notProvided } from "./copy";

export const Exact = ({ amount, currency }: { amount: string; currency: string }) => <bdi dir="ltr" className="b09-amount">{moneyText(padMinor(amount, currency), currency, true)}</bdi>;

export function customerText(l: Locale, r: ApprovalRecord): string {
  const c = customerOf(r);
  return c.kind === "name" ? c.name : c.kind === "id" ? ix(l, "idMarked", { id: c.id }) : notProvided(l);
}

function RowFacts({ l, r }: { l: Locale; r: ApprovalRecord }) {
  const a = r.amounts[0];
  return (
    <>
      <th scope="row"><span dir="auto">{customerText(l, r)}</span></th>
      <td><bdi dir="ltr">{r.target.period ?? notProvided(l)}</bdi></td>
      <td className="b09-num">{a && a.candidate !== null ? <Exact amount={a.candidate} currency={a.currency} /> : notProvided(l)}</td>
    </>
  );
}

export function BulkBar({ l, count, leftOut, blocked, onApprove, onClear }: { l: Locale; count: number; leftOut: number; blocked: boolean; onApprove: () => void; onClear: () => void }) {
  return (
    <div className="b09-bulk-bar">
      {count > 0 && <Button variant="primary" blocked={blocked} onClick={onApprove}>{ix(l, "approveSelected", { n: count })}</Button>}
      {count > 0 && <Button onClick={onClear}>{ix(l, "clearSelection")}</Button>}
      {leftOut > 0 && <p className="b09-meta">{ix(l, "leftOut", { n: leftOut })}</p>}
    </div>
  );
}

export function BulkConfirm({ l, bulk }: { l: Locale; bulk: BulkBinding }) {
  const s = bulk.state;
  const head = useRef<HTMLHeadingElement>(null);
  const area = useRef<HTMLTextAreaElement>(null);
  const open = s.phase === "confirm";
  useEffect(() => { if (open) head.current?.focus(); }, [open]);
  if (s.phase !== "confirm") return null;
  const totals = totalsByCurrency(s.ready);
  return (
    <section className="b09-bulk" aria-labelledby="b09-bulk-head" onKeyDown={(e) => { if (e.key === "Escape") { e.preventDefault(); bulk.cancel(); } }}>
      <h2 id="b09-bulk-head" tabIndex={-1} ref={head}>{ix(l, "confirmHead", { n: s.ready.length })}</h2>
      <p>{ix(l, "confirmNote")}</p>
      <p>{ix(l, "identityNote")}</p>
      {s.ready.length === 0 ? <p role="alert">{ix(l, "nothingReady")}</p> : (
        <div className="b09-bulk-scroll">
          <table className="b09-bulk-table">
            <thead><tr><th scope="col">{ix(l, "colCustomer")}</th><th scope="col">{ix(l, "colPeriod")}</th><th scope="col" className="b09-num">{ix(l, "colAmount")}</th></tr></thead>
            <tbody>{s.ready.map((r) => <tr key={r.id}><RowFacts l={l} r={r} /></tr>)}</tbody>
          </table>
        </div>
      )}
      {totals.length > 0 && (
        <div className="b09-bulk-totals">
          <h3>{ix(l, "totalsHead")}</h3>
          <dl>{totals.map((t) => <div key={t.currency}><dt>{ix(l, "totalIn", { count: t.count, currency: t.currency })}</dt><dd><Exact amount={t.amount} currency={t.currency} /></dd></div>)}</dl>
          <p className="b09-meta">{ix(l, "noCrossSum")}</p>
        </div>
      )}
      {s.excluded.length > 0 && (
        <div className="b09-bulk-excluded">
          <h3>{ix(l, "excludedHead")}</h3>
          <ul>{s.excluded.map((e) => <li key={e.record.id}><span dir="auto">{customerText(l, e.record)}</span> <bdi dir="ltr">{e.record.target.period ?? ""}</bdi>: {refusalText(l, e.reason)}</li>)}</ul>
        </div>
      )}
      {s.ready.length > 0 && (
        <form noValidate onSubmit={(e) => { e.preventDefault(); void bulk.start(); if (s.invalid) area.current?.focus(); }}>
          {s.invalid && <p className="b09-error" role="alert" id="b09-bulk-invalid">{dc(l, "validation")}: {dc(l, "rationale")}</p>}
          <label htmlFor="b09-bulk-rationale">{dc(l, "rationale")}
            <textarea id="b09-bulk-rationale" ref={area} rows={4} required value={s.rationale} aria-invalid={s.invalid} aria-describedby={s.invalid ? "b09-bulk-invalid b09-bulk-hint" : "b09-bulk-hint"} onChange={(e) => bulk.edit(e.target.value)} />
          </label>
          <p className="b09-meta" id="b09-bulk-hint">{dc(l, "rationaleHint")}</p>
          <p>{dc(l, "boundary")}</p>
          <div className="b09-actions">
            <Button type="submit" variant="primary" data-b09-bulk-confirm>{ix(l, "confirm", { n: s.ready.length })}</Button>
            <Button onClick={bulk.cancel}>{ix(l, "cancel")}</Button>
          </div>
        </form>
      )}
      {s.ready.length === 0 && <div className="b09-actions"><Button onClick={bulk.cancel}>{ix(l, "cancel")}</Button></div>}
    </section>
  );
}

const phaseKey: Record<RowOutcome["phase"], InboxKey> = {
  waiting: "rowWaiting", checking: "rowChecking", sending: "rowSending", approved: "rowApproved", failed: "rowFailed", unknown: "rowUnknown", not_sent: "rowNotSent",
};

function reasonText(l: Locale, row: RowOutcome): string {
  if (!row.error) return "";
  if (row.error === "reauthentication_declined") return ix(l, "declined");
  if (row.error === "stopped") return ix(l, "stopped");
  if (row.error === "reauthentication_required") return ix(l, "reauthLater");
  if (row.error === "rate_limited") return ix(l, "rateLimited");
  return decisionMessage(l, row.error);
}

export function BulkProgress({ l, bulk, refresh }: { l: Locale; bulk: BulkBinding; refresh: () => void }) {
  const s = bulk.state;
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (s.phase !== "done") return;
    const frame = requestAnimationFrame(() => {
      if (document.activeElement === document.body) heading.current?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [s.phase]);
  if (s.phase !== "running" && s.phase !== "done") return null;
  const t = tally(s.update.rows);
  const status = s.update.stage === "identity" ? ix(l, "identity") : s.phase === "done" ? ix(l, "finished", { approved: t.approved, failed: t.failed, unknown: t.unknown, notSent: t.notSent }) : ix(l, "progress", { done: Math.min(t.done + 1, s.ready.length), n: s.ready.length });
  const byId = new Map(s.ready.map((r) => [r.id, r]));
  return (
    <section className="b09-bulk" aria-labelledby="b09-bulk-progress-head" aria-busy={s.phase === "running"}>
      <h2 id="b09-bulk-progress-head" ref={heading} tabIndex={-1}>{ix(l, "progressHead")}</h2>
      <p className="b09-bulk-status" role="status" aria-live="polite">{status}</p>
      <h3>{ix(l, "resultsHead")}</h3>
      <ol className="b09-bulk-results" aria-live="polite">
        {s.update.rows.map((row) => {
          const r = byId.get(row.id);
          const reason = reasonText(l, row);
          return (
            <li key={row.id} data-b09-bulk-row={row.phase}>
              <span className="b09-bulk-who">{r ? <><span dir="auto">{customerText(l, r)}</span> <bdi dir="ltr">{r.target.period ?? ""}</bdi> {r.amounts[0]?.candidate != null && <Exact amount={r.amounts[0].candidate} currency={r.amounts[0].currency} />}</> : <bdi dir="ltr">{row.id}</bdi>}</span>
              <strong>{ix(l, phaseKey[row.phase])}</strong>
              {reason && <span className="b09-bulk-reason">{reason}</span>}
              {row.phase === "unknown" && <span className="b09-bulk-reason">{ix(l, "unknownHelp")}</span>}
            </li>
          );
        })}
      </ol>
      {s.phase === "done" && (
        <div className="b09-actions">
          <Button onClick={refresh}>{ix(l, "reload")}</Button>
          <Button onClick={bulk.clear}>{ix(l, "clearResults")}</Button>
        </div>
      )}
    </section>
  );
}

