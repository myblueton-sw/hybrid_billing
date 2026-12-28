import { listHref } from "../../../issuance/pages/invoices/model";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, type AdminClient } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono } from "../../../../shared/preservation/parts";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { Detail, Facts, Table, useDetail, type Col, type Loaded } from "../../../pricing/pages/fx-records/parts";
import type { Candidate, CandidateDetail, Preview as PreviewData } from "./api";
import { chargeReads } from "./api";
import { c, fxLabel } from "./copy";
import { costShortfall, serviceTotals, bindingFacts, fxFacts, inboxHref, newId, previewHref, previewRefusal, readProblem } from "./model";
import { Button } from "../../../../shared/controls/Button";

type Got<T> = { ok: true; value: T } | { ok: false; error: unknown };
const settle = <T,>(load: () => Promise<T>) => async (): Promise<Got<T>> => { try { return { ok: true, value: await load() }; } catch (error) { return { ok: false, error }; } };
const num = (label: string, v: string) => <td className="cell-num" data-label={label}><bdi dir="ltr" className="cell-id">{v || "—"}</bdi></td>;
const txt = (label: string, v: string) => <td data-label={label}><Mono v={v || "—"} /></td>;

export type Receipt = { candidate: string };
type Ctx = { l: Locale; api: AdminClient; revision: () => Promise<string>; onSignedOut: () => void };

export function ReadFailure({ l, id, error, onRetry, target, request }: { l: Locale; id: string; error: unknown; onRetry?: () => void; target: string; request?: string }) {
  const p = readProblem(error);
  if (p === "denied") return <Denied l={l} id={id} target={target} error={error} onRecheck={onRetry} headingLevel={3} />;
  const reason = previewRefusal(error);
  const text = (reason && c.previewReason(l, reason)) || c.read(l, p === "signed_out" ? "failed" : p);
  return (
    <div className="live-error" role="alert">
      <p>{text}</p>
      {reason === "charge_not_current" && request && <p><a href={inboxHref(request, l)}>{c.openInbox(l)}</a></p>}
      {onRetry && <Button type="button" onClick={onRetry}>{c.tryAgain(l)}</Button>}
    </div>
  );
}

function Lines({ l, d }: { l: Locale; d: CandidateDetail }) {
  const ic = c.inputCols(l), cc = c.chargeCols(l), nc = c.noteCols(l), kc = c.claimCols(l);
  const cols = (labels: string[], nums: number[], dates: number[] = []): Col[] => labels.map((label, i) => ({ label, num: nums.includes(i), col: nums.includes(i) ? "amount" : dates.includes(i) ? "date" : undefined }));
  return (
    <>
      <h4>{c.charges(l)}</h4>
      {d.charges.length === 0 ? <p className="live-empty">{c.none2(l)}</p> : (
        <Table cols={cols(cc, [3])}>{d.charges.map((x, i) => <tr key={i}><th scope="row"><Mono v={x.rule} /></th>{txt(cc[1], x.kind)}{txt(cc[2], x.line)}{num(cc[3], x.amount)}</tr>)}</Table>
      )}
      <h4>{c.inputs(l)}</h4>
      {d.inputs.length === 0 ? <p className="live-empty">{c.noInputs(l)}</p> : (
        <Table cols={cols(ic, [4, 5])}>{d.inputs.map((x) => <tr key={x.id}><th scope="row"><Mono v={x.id} /></th>{txt(ic[1], x.cls)}{txt(ic[2], x.sku)}{txt(ic[3], x.service)}{num(ic[4], x.quantity)}{num(ic[5], x.cost)}{txt(ic[6], x.currency)}</tr>)}</Table>
      )}
      {d.exclusions.length > 0 && <><h4>{c.exclusions(l)}</h4><Table cols={cols(nc, [])}>{d.exclusions.map((x, i) => <tr key={i}><th scope="row"><Mono v={x.line} /></th>{txt(nc[1], x.reason)}</tr>)}</Table></>}
      {d.notSold.length > 0 && <><h4>{c.notSold(l)}</h4><Table cols={cols(nc, [])}>{d.notSold.map((x, i) => <tr key={i}><th scope="row"><Mono v={x.line} /></th>{txt(nc[1], x.outcome)}</tr>)}</Table></>}
      <h4>{c.claims(l)}</h4>
      {d.claims.length === 0 ? <p className="live-empty">{c.none2(l)}</p> : (
        <Table cols={cols(kc, [5, 6], [3, 4])}>{d.claims.map((x) => (
          <tr key={x.row}><th scope="row"><Mono v={x.row} /></th>{txt(kc[1], x.rule)}{txt(kc[2], x.mode)}{txt(kc[3], x.start)}{txt(kc[4], x.end)}{num(kc[5], x.quantity)}{num(kc[6], x.amount && `${x.amount} ${x.currency}`)}
            <td data-label={kc[7]}><Mono v={x.state} />{x.credit && <> · {c.credit(l)}</>}</td></tr>
        ))}</Table>
      )}
    </>
  );
}

function Request({ ctx, d, onPreview }: { ctx: Ctx; d: CandidateDetail; onPreview: (id: string) => void }) {
  const { l, api, revision, onSignedOut } = ctx;
  const [open, setOpen] = useState(false);
  const [target, setTarget] = useState(() => newId("charge", new Date()));
  const [done, setDone] = useState("");
  if (done) return <Requested l={l} id={done} onPreview={onPreview} />;
  if (d.renewal === "blocked") return <p className="live-note-rule">{c.renewalBlocked(l)}</p>;
  const renew = d.renewal === "recalculated";
  const action = renew ? c.renew(l) : c.request(l);
  if (!open) return <div className="live-buttons"><Button type="button" onClick={() => setOpen(true)}>{action}</Button></div>;
  return (
    <CommandPanel l={l} api={api} command="financial_charge.request" target={target} expected={revision} proposal={false} action={action} refusalTitle={c.refused(l)}
      fixed={{ candidate: d.id, digest: d.digest, ...(renew ? { correction: "demo_reapproval" } : {}) }} note={<p>{renew ? c.renewalNote(l) : c.requestNote(l)}</p>}
      facts={[[c.requestId(l), <Mono v={target} />], [c.candidate(l), <Mono v={d.id} />], [c.digest(l), <Mono v={d.digest} />], [c.totals(l), <bdi dir="ltr">{`${d.total} ${d.currency}`}</bdi>]]}
      describe={(err) => (err instanceof AdminError ? c.requestCode(l, err.code) : "")} final={(err) => err instanceof AdminError && err.code === "evidence_stale"} onSignedOut={onSignedOut}
      onClose={() => { setOpen(false); setTarget(newId("charge", new Date())); }} onDone={() => { setOpen(false); setDone(target); }} />
  );
}

function CandidateBody({ ctx, d, onPreview }: { ctx: Ctx; d: CandidateDetail; onPreview: (id: string) => void }) {
  const { l } = ctx;
  const rows: [string, ReactNode][] = [[c.period(l), <Mono v={`${d.from} → ${d.to}`} />], [c.totals(l), <bdi dir="ltr">{`${d.total} ${d.currency}${d.converted ? ` · ${d.converted} ${d.target}` : ""}`}</bdi>],
    [c.digest(l), <Mono v={d.digest} />], [c.source(l), <Mono v={`${d.run || "—"} · ${d.review || "—"}`} />]];
  const bound = bindingFacts(d.binding);
  const gap = costShortfall(d);
  rows.push([c.bindingFact(l), bound ? <Mono v={bound.ref} /> : c.bindingNone(l)]);
  if (bound) rows.push([c.bindingPeriod(l), <Mono v={bound.period} />]);
  return (
    <>
      <Facts rows={rows} />
      {d.held && <p className="live-note-rule">{c.heldRule(l)}</p>}
      {gap && <p role="status" className="live-note-rule"><strong>{l === "ko" ? "청구액이 원가보다 낮습니다." : l === "ar" ? "الرسوم أقل من التكلفة." : "Charges are below cost."}</strong>{" "}
        {l === "ko" ? "전체 입력 원가" : l === "ar" ? "إجمالي تكلفة المدخلات" : "Total input cost"} <bdi dir="ltr">{gap.cost} {d.currency}</bdi> · {l === "ko" ? "청구액과 원가 차이" : l === "ar" ? "الرسوم ناقص التكلفة" : "Charges less cost"} <bdi dir="ltr">{gap.difference} {d.currency}</bdi></p>}
      <Lines l={l} d={d} />
      <Request ctx={ctx} d={d} onPreview={onPreview} />
    </>
  );
}

export function Candidates({ ctx, turn, focus, onPreview }: { ctx: Ctx; turn: number; focus: string; onPreview: (id: string) => void }) {
  const { l, api } = ctx;
  const reads = chargeReads(api);
  const [list, retry] = useDetail(`list|${turn}`, settle(reads.candidates));
  const [open, setPicked] = useState(focus);
  useEffect(() => { if (focus) setPicked(focus); }, [focus]);
  const [detail, retryDetail] = useDetail(open ? `${open}|${turn}` : null, settle(reads.candidate(open)));
  if (list.status !== "ready") return <p className="live-meta" role="status">{c.loading(l)}</p>;
  if (!list.value.ok) return <ReadFailure l={l} id="cc-denied" error={list.value.error} onRetry={retry} target={c.candidates(l)} />;
  const rows: Candidate[] = list.value.value;
  const cols = c.cols(l);
  return (
    <>
      {rows.length === 0 ? <p className="live-empty">{c.empty(l)}</p> : (
        <Table cols={cols.map((label, i) => ({ label, num: i === 4 || i === 6, col: i === 4 ? "amount" : i === 2 || i === 3 ? "date" : i === 6 ? "count" : undefined }))}>
          {rows.map((r) => (
            <tr key={r.id} aria-current={open === r.id ? "true" : undefined}>
              <th scope="row"><Mono v={r.id} /></th>{txt(cols[1], r.customer)}{txt(cols[2], r.from)}{txt(cols[3], r.to)}{num(cols[4], r.total)}{txt(cols[5], r.currency)}{num(cols[6], String(r.lines))}
              <td data-label={cols[7]}><Button type="button" onClick={() => setPicked(r.id)}>{c.open(l)}<span className="sr-only"> {r.id}</span></Button></td>
            </tr>
          ))}
        </Table>
      )}
      {open && (
        <Detail l={l} id={`cc-detail-${open}`} title={<>{c.candidate(l)} <Mono v={open} /></>} state={detail as Loaded<Got<CandidateDetail>>} onRetry={retryDetail} onClose={() => setPicked("")}>
          {(got) => (got.ok ? <CandidateBody ctx={ctx} d={got.value} onPreview={onPreview} /> : <ReadFailure l={l} id="cc-detail-denied" error={got.error} onRetry={retryDetail} target={c.candidate(l)} />)}
        </Detail>
      )}
    </>
  );
}

export function Requested({ l, id, onPreview }: { l: Locale; id: string; onPreview: (id: string) => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => { ref.current?.focus(); }, [id]);
  return (
    <div className="live-note-rule cc-requested" role="status" ref={ref} tabIndex={-1}>
      <p>{c.requested(l)} <Mono v={id} /></p>
      <div className="live-buttons">
        <a href={inboxHref(id, l)}>{c.openInbox(l)}</a>
        <Button type="button" onClick={() => onPreview(id)}>{c.openPreview(l)}</Button>
        <a href={previewHref(id, l)}>{c.shareLink(l)}</a>
      </div>
    </div>
  );
}

export function Preview({ l, api, request }: { l: Locale; api: AdminClient; request: string }) {
  const [state, retry] = useDetail(request ? `preview|${request}` : null, settle(chargeReads(api).preview(request)));
  if (!request) return null;
  if (state.status !== "ready") return <p className="live-meta" role="status">{c.loading(l)}</p>;
  if (!state.value.ok) return <ReadFailure l={l} id="cc-preview-denied" error={state.value.error} onRetry={retry} target={c.previewTitle(l)} request={request} />;
  const p: PreviewData = state.value.value;
  const totals = serviceTotals(p);
  const pc = c.parties(l), lc = c.lineCols(l), kc = c.claimCols(l);
  const fx = fxFacts(p.fx);
  const fxLines = p.lines.some((x) => x.source || x.converted || x.fee);
  return (
    <div className="cc-preview">
      <div className="live-note-rule cc-not-issued" role="status"><p><strong>{c.notIssuedLabel(l)}</strong> {c.notIssued(l)}</p></div>
      <div className="live-buttons">
      <a href={`#/approvals?view=decisions&lang=${l}&approval-q=${encodeURIComponent(request)}`}>{l === "ko" ? "승인 내역과 문서 준비" : l === "ar" ? "الاعتماد وإعداد المستند" : "Approval and document preparation"}</a>
      {p.parties.customer && p.period && <a href={listHref(new URLSearchParams({lang:l}), {customer:p.parties.customer, period:p.period})}>{l === "ko" ? "이 고객의 해당 월 청구서" : l === "ar" ? "فواتير العميل لهذا الشهر" : "Customer invoices for this month"}</a>}
      </div>
      <Facts rows={[
        [c.period(l), <Mono v={p.billing ? `${p.period} · ${p.billing.from} → ${p.billing.to}` : p.period} />],
        ...(["issuer", "buyer", "customer", "contract", "profile"] as const).map((k, i): [string, ReactNode] => [pc[i], <Mono v={p.parties[k]} />]),
        [c.net(l), <bdi dir="ltr">{`${p.net} ${p.currency}`}</bdi>], [c.tax(l), p.tax === "not_computed" ? c.taxNot(l) : <Mono v={p.tax} />],
      ]} />
      <h4>{c.charges(l)}</h4>
      {totals.length > 0 && <Table cols={[{label:lc[4]}, {label:lc[6], num:true, col:"amount"}]}>
        {totals.map(([name, amount]) => <tr key={name}><th scope="row"><bdi>{name}</bdi></th>{num(lc[6], `${amount} ${p.currency}`)}</tr>)}
      </Table>}
      <details open={!totals.length}><summary>{c.itemDetails(l)} ({p.lines.length})</summary>
      <Table cols={[4, 5, 6, ...(fxLines ? [7, 8, 9] : [])].map((i) => ({ label: lc[i], num: i >= 5, col: i >= 6 ? "amount" : undefined }))}>{p.lines.map((x, i) => (
        <tr key={`${x.line}-${i}`}><th scope="row">
          <bdi>{x.productName || x.service || x.kind || "—"}</bdi>
          <details><summary>{c.itemDetails(l)}</summary>
            <Facts rows={[[lc[3], <Mono v={x.sku || "—"} />], [lc[4], <Mono v={x.service || "—"} />], [lc[1], x.kind], [lc[2], <Mono v={x.rule} />], [lc[0], <Mono v={x.line || "—"} />]]} />
          </details>
        </th>
          {num(lc[5], x.quantity && `${x.quantity} ${x.unit}`)}{num(lc[6], `${x.amount} ${p.currency}`)}
          {fxLines && <>{num(lc[7], x.source && `${x.source} ${p.sourceCurrency}`)}{num(lc[8], x.converted && `${x.converted} ${p.currency}`)}{num(lc[9], x.fee && `${x.fee} ${p.currency}`)}</>}</tr>
      ))}</Table>
      </details>
      <details><summary>{c.seal(l)}</summary>
      <Facts rows={[[c.seal(l), <Mono v={`${p.seal} · ${p.request} · ${p.candidate}`} />]]} />
      {fx.length > 0 && <><h4>{c.fx(l)}</h4><Facts rows={fx.map(([k, v]): [string, ReactNode] => [fxLabel(l, k) || k, <Mono v={v} />])} /></>}
      {p.billing && (
        <>
          <h4>{c.billing(l)}</h4>
          <Facts rows={[[c.period(l), <Mono v={`${p.billing.from} → ${p.billing.to}`} />], [c.source(l), <Mono v={`${p.billing.run} · ${p.billing.account}`} />], [c.previewBinding(l), <Mono v={`${p.billing.binding} · v${p.billing.version} · ${p.billing.digest}`} />]]} />
          {p.billing.claims.length > 0 && (
            <Table cols={kc.filter((_, i) => i !== 5 && i !== 6).map((label, i) => ({ label, col: i === 3 || i === 4 ? "date" : undefined }))}>{p.billing.claims.map((x) => (
              <tr key={x.row}><th scope="row"><Mono v={x.row} /></th>{txt(kc[1], x.rule)}{txt(kc[2], x.mode)}{txt(kc[3], x.start)}{txt(kc[4], x.end)}<td data-label={kc[7]}><Mono v={x.state} />{x.credit && <> · {c.credit(l)}</>}</td></tr>
            ))}</Table>
          )}
        </>
      )}
      </details>
    </div>
  );
}
