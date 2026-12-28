import { editKind, entryLabels, entryTitle } from "./EntryFields";
import { AdjustmentStart, type EntryInput } from "./AdjustmentStart";
import { ScopedEditor, type Proposed } from "./ScopedEditor";
import { sumDecimals } from "../../../calculation/pages/claim-history/model";
import { postingScope,quoteEdit } from "./scoped-edit";
import type { Explanation } from "../../../calculation/pages/billing-runs/explain-api";
import "../../../../shared/amount/amount.css";
import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useOperatingMode, useService } from "../../../../service/context";
import { AdminError, type CommandId } from "../../../../service/admin";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import { revisionOf } from "../../../calculation/pages/billing-runs/CloseActions";
import { correctionsHref } from "../../../issuance/pages/invoices/corrections-model";
import { translator } from "./adjustments-copy";
import { chargeBlock, latestRead, readPage, type Page, type Totals, type Adjustment } from "./adjustments-api";
import "./adjustments.css";
type Props = { exact:boolean; explanation:Explanation|null; locked: import("../../../calculation/pages/billing-runs/runs-api").Row; released:()=>void; l: Locale; params: URLSearchParams; onState: (s: string, i: string[]) => void; onDirty: (dirty: boolean) => void };
type Op = Extract<CommandId, `adjustment.${string}`> extends `adjustment.${infer K}` ? K : never;
type Transfer = EntryInput & { id: string; candidate: string; digest: string; currency: string; period: string; customer: string; contract: string; total: string };
type Intent = { transfer?: Transfer; edit?:Proposed; op: Op; label: string; target: string; fixed: Record<string, string>; fields: FieldSpec[]; reference: string };
const items = ["B11:scope:read-query", "B11:data:adjustments", "B11:action:inspect", "B11:state:async"];
const unique = () => crypto.randomUUID();
const status = (r: Adjustment) => r.resolution || (r.request ? "pending" : r.state);
function ChangeSummary({ edit, l }: { edit: Proposed; l: Locale }) {
  const tr = translator(l);
  const { before, currency, effect: { delta, after, net } } = edit;
  const large = !delta.startsWith("-") && !sumDecimals([delta, "-" + before]).startsWith("-");
  const amount = (value: string) => <Amount amount={value} currency={currency} exact />;
  return <div className="adj-summary">
    <strong>{edit.label} · {edit.alias && <><bdi>{edit.alias}</bdi> · </>}<bdi>{edit.description}</bdi></strong>
    {edit.calculation && <bdi>{edit.calculation}</bdi>}
    <dl>
      <div><dt>{tr("beforeLine")}</dt><dd>{amount(before)}</dd></div>
      <div><dt>{tr("adjustment")}</dt><dd><bdi dir="ltr">{!delta.startsWith("-") && "+"}{amount(delta)}</bdi></dd></div>
      <div><dt>{tr("total")}</dt><dd><strong>{amount(after)}</strong></dd></div>
      {sumDecimals([net, "-" + after]) !== "0" && <div><dt>{tr("newSubtotal")}</dt><dd>{amount(net)}</dd></div>}
    </dl>
    {large && <p role="alert">{tr("largeIncrease")}</p>}
    <details><summary>{tr("lineRef")}</summary><bdi>{edit.line}</bdi></details>
  </div>;
}

export default function Adjustments(props: Props) {
  const { params, onDirty, onState, l } = props;
  const api = useAdminClient(),
    tr = translator(l);
  const [scope, setScope] = useState({ month: params.get("period") || "", contract: props.locked.contract, after: "", selected: "", version: 0 });
  const [data, setData] = useState<{ page?: Page; error?: string; request?: string }>({});
  const [transfer, setTransfer] = useState<Transfer>();
  const [saved, setSaved] = useState(false);
  const guard = useRef(latestRead());
  const change = (next: Partial<typeof scope>, done = false, entry?: Transfer) => {
    setTransfer(entry);
    guard.current.cancel();
    setSaved(done);
    setData({});
    setScope({ ...scope, ...next, version: scope.version + 1 });
  };
  useEffect(() => {
    const current = guard.current.start();
    readPage(api, scope.month, scope.contract, scope.after, scope.selected).then(
      (page) => {
        if (!current()) return;
        const live=page.rows.filter(r=>["open","submitted","released"].includes(r.state) && !r.resolution);
        if (!scope.version && !page.partial && !page.next && live.length===1) change({selected:live[0].id});
        else setData({ page });
      },
      (e) => {
        if (current())
          setData({
            error: e instanceof AdminError && e.failure === "denied" ? "denied" : "unknown",
            request: e instanceof AdminError ? e.request : "",
          });
      },
    );
    return () => guard.current.cancel();
  }, [api, scope]);
  const p = data.page;
  const locked=props.locked;
  const candidate=locked.candidates[0];
  const current=p?.contracts.find(r=>r.contract===locked.contract);
  const mismatch=p && (p.period!==scope.month || !candidate || locked.candidates.length!==1 ||
    !current || current.customer!==locked.customer || current.candidates.length!==1 ||
    current.candidates[0].id!==candidate.id || current.candidates[0].digest!==candidate.digest ||
    p.rows.some(r=>r.customer!==locked.customer || r.contract!==locked.contract) ||
    (p.detail && (p.detail.customer!==locked.customer || p.detail.candidate!==candidate.id || p.detail.candidate_digest!==candidate.digest)));
  useEffect(() => {
    if (transfer && (data.error || mismatch)) {
      setTransfer(undefined);
      onDirty(false);
    }
  }, [transfer, data.error, mismatch, onDirty]);
  const phase = data.error || (data.page ? (data.page.partial ? "unknown" : data.page.rows.length ? "ready" : "empty") : "loading");
  useEffect(() => onState(phase, items), [phase, onState]);
  useEffect(() => () => onDirty(false), [onDirty]);
  const reset = () => change({ selected: "", after: "", contract: props.locked.contract, month: params.get("period") || "" });
  return (
    <section className="b11-adjust" data-layout="containers">
      {saved && <p role="status">{tr("saved")}</p>}
      {mismatch ? <p role="alert">{tr("unknown")}</p> : data.page ? (
        <AdjustmentView {...props} transfer={transfer} page={data.page} contract={scope.contract} after={scope.after} change={change} />
      ) : (
        <>
          <p role={data.error ? "alert" : "status"}>
            {tr(phase)} <bdi>{data.request}</bdi>
          </p>
          {data.error && <Button onClick={reset}>{tr("refresh")}</Button>}
        </>
      )}
    </section>
  );
}
type Change = (next: Partial<{ month: string; contract: string; after: string; selected: string }>, done?: boolean, entry?: Transfer) => void;
export function AdjustmentView({
  l,
  params,
  locked, released, explanation, exact,
  page,
  contract,
  after,
  transfer,
  change,
  onDirty,
}: Props & { page: Page; transfer?: Transfer; contract: string; after: string; change: Change }) {
  const api = useAdminClient(),
    user = useService()?.session.user,
    mode = useOperatingMode().profile,
    tr = translator(l);
  const d = page.detail;
  const scope=d?postingScope(d,explanation):null;
  const service=(id:string)=>{
    if(id==="monthly-service-fee")return tr("fee");
    const row=scope?.rows.find(x=>x.id===id);
    return row?[scope?.provider,scope?.account,row.bundle?tr("bundle"):row.name,row.sku,scope?.rows.some(x=>x.id!==id&&x.name===row.name&&x.sku===row.sku)?id:""].filter(Boolean).join(" · "):tr("line")+" · "+id;
  };
  const writable = !page.partial && !page.closed && !page.missing;
  const block = chargeBlock(page.contracts.find((r) => r.contract === contract));
  const stale = d?.flags.includes("superseded");
  const [consumed, setConsumed] = useState(false);
  const initial = !consumed && writable && !block && !stale && d && !d.resolution && scope && transfer && d.state === "open" && !d.entries.length &&
    transfer.id === d.id && transfer.digest === d.candidate_digest && transfer.candidate === d.candidate &&
    transfer.currency === d.currency && transfer.period === d.period && transfer.customer === d.customer &&
    transfer.contract === d.contract && sumDecimals([d.total]) === sumDecimals([transfer.total]) ? transfer : undefined;
  const [unsaved, setUnsaved] = useState(!!initial?.input);
  const checked = useRef(false);
  useEffect(() => {
    if (!transfer || checked.current) return;
    checked.current = true;
    onDirty(!!initial?.input);
    if (!initial) setConsumed(true);
  }, [initial, transfer, onDirty]);
  const [intent, setIntent] = useState<Intent>();
  const pick=locked.candidates[0]?.id;
  const customer = tr(mode === "single_enterprise" ? "department" : mode === "group" ? "company" : "customer");
  const money = (currency: string, value: string, k: "source" | "adjustment" | "total") => (
    <span className="adj-money" dir="ltr">{k==="adjustment" && /^[0-9.]+$/.test(value) && /[1-9]/.test(value) ? "+" : ""}<Amount amount={value} currency={currency} exact={exact}/></span>
  );
  const figures = (r: Totals) => (
    <>
      {(["source", "adjustment", "total"] as const).map((k) => (
        <td key={k} data-label={tr(k)}>
          {money(r.currency, r[k], k)}
        </td>
      ))}
    </>
  );
  const headings = ["source", "adjustment", "total"].map((k) => (
    <th scope="col" key={k}>
      {tr(k)}
    </th>
  ));
  const flags = (r: Adjustment) => (page.partial ? tr("unchecked") : r.flags.map(tr).join(" · "));
  const reset = { month: page.period, contract, after: "", selected: "" };
  const replace = !!d && stale && d.state === "released" && !d.resolution;
  const choices = page.contracts
    .filter((r) => (!contract || contract === r.contract) && (!d || d.contract === r.contract) && !chargeBlock(r))
    .flatMap((r) =>
      r.candidates
        .filter((c) => c.id !== d?.candidate || c.digest !== d?.candidate_digest)
        .map((c) => ({ c, contract: r.contract, customer: r.customer })),
    );
  const choice = choices.find((x) => x.c.id === pick);
  const begin = (next?: Intent) => {
    if (unsaved && next && next.op !== "add") return;
    setUnsaved(false);
    setConsumed(true);
    setIntent(next);
    onDirty(!!next);
  };
  const reason = (why: string, key: string) => (why ? <small id={"adj-" + key}>{tr(why)}</small> : null);
  const action = (op: Op, fixed: Record<string, string>, why = "", fields: FieldSpec[] = [], label: string = op) => {
    if (!d) return null;
    if (["submit", "add", "remove", "release"].includes(op) && block) why = block;
    if (unsaved) why = "unsaved";
    const key = label + (fixed.entry ?? "");
    return (
      <div>
        <Button
          variant={op === "release" || op === "submit" ? "primary" : "secondary"}
          blocked={!!why}
          reasonId={why ? "adj-" + key : undefined}
          onClick={() => begin({ op, label, target: d.id, fixed, fields, reference: d.id })}
        >
          {op === "remove" && <span aria-hidden="true">− </span>}{tr(label)}
        </Button>
        {reason(why, key)}
      </div>
    );
  };
  const rev = { revision: String(d?.revision) };
  const independent = d?.history.some((h) => h.actor === user) || !user ? "independent" : "";
  const request = { subject: d?.subject ?? "", request: d?.request ?? "", request_digest: d?.request_digest ?? "" };
  const history = {months:page.months,period:page.period,contract,customer:locked.customer,current:d};
  const used = d?.entries.length ?? 0;
  const remaining = Math.max(0,100-used);
  const add = (edit:Proposed) => {
    if (!remaining || !d || !scope || block || !writable || stale || !scope.rows.some(x=>x.id===edit.line)) return;
    const target=edit.kind==="target_total";
    begin({op:"add",label:edit.kind,target:d.id,reference:edit.description,edit,
      fixed:{...rev,...(edit.alias?{alias:edit.alias}:{}),...(edit.method!=="fixed"?{input_basis:edit.method==="scope"?"base_scope":"base_line",input_rate:edit.input}:{}),kind:target?"target_total":"fixed",entry:(edit.kind==="discount" ? "discount-"+edit.type : edit.kind)+"-"+unique(),line:edit.line,[target?"target":"amount"]:edit.amount},
      fields:[{
          name: "reason",
          label: tr("reason"),
          kind: "select",
          required: true,
          options: ["contract_term", "source_error", "goodwill", "measurement", "rounding", "other"].map((value) => ({
            value,
            label: tr(value),
          })),
        },
        { name: "evidence", label: tr("evidence"), hint: tr("evidenceHelp"), kind: "text", required: true },
        { name: "finding", label: tr("finding"), kind: "id", required: true, when: {field:"reason", value:"source_error"} },
      ]});
  };
  const canStart = writable && !!choice && !d && !after && !page.next &&
    !page.rows.some(r => ["open","submitted","released"].includes(r.state) && !r.resolution);
  const rateBase=choice?.c.rateBase;
  const first=intent?.transfer;
  const preview=first?.input && rateBase && first.type!=="target_total" ? quoteEdit(editKind(first.type),first.input,first.method!=="fixed",rateBase.amount,first.total,rateBase.amount,rateBase.scale,rateBase.mode):null;
  const postingLabel=(id:string)=>{
    const line=scope?.rows.find(x=>x.id===id);
    return line?.bundle ? tr("bundle") : line?.name && line.name!==id ? line.name : tr("line");
  };
  const History = canStart ? "details" : "div";
  const editable = d && ["open", "submitted"].includes(d.state);
  const removal = intent?.op === "remove" && d?.entries.find(e => e.active && e.id === intent.fixed.entry);
  const difference = removal && d?.differences.find(x => x.entry === removal.id)?.amount;
  if (intent)
    return (
      <>
      <CommandPanel
        api={api}
        l={l}
        command={`adjustment.${intent.op}`}
        expected={revisionOf(api)}
        proposal={false}
        action={intent.edit ? tr("saveItem") : intent.transfer?.input ? tr("startDraft") : tr(intent.label)}
        overview={removal && d ? <div className="adj-summary">
          <strong><bdi>{removal.alias || entryTitle(l,removal.id,removal.kind)}</bdi></strong>
          <span><bdi>{postingLabel(removal.line)}</bdi></span>
          <dl><div>
            <dt>{difference || removal.kind==="fixed" ? tr("savedAmount") : tr("target_total")}</dt>
            <dd>{money(d.currency,difference || (removal.kind==="fixed" ? removal.amount : removal.target),difference || removal.kind==="fixed" ? "adjustment" : "total")}</dd>
          </div></dl>
        </div> : intent.transfer?.input ? <p className="entry-review">
          <span className="entry-stage">{tr("draftStep")}</span>
          {intent.transfer.alias && <><bdi>{intent.transfer.alias}</bdi> · </>}{entryLabels(l)[intent.transfer.type]} · {intent.transfer.method!=="fixed"
            ? <bdi>{intent.transfer.input}%</bdi>
            : <Amount currency={intent.transfer.currency} amount={(editKind(intent.transfer.type) === "discount" ? "-" : "") + intent.transfer.input} exact={exact}/>}

          {preview&&first&&<><br/><Amount amount={first.total} currency={first.currency} exact={exact}/> · <Amount amount={preview.delta} currency={first.currency} exact/> → <strong><Amount amount={preview.net} currency={first.currency} exact={exact}/></strong></>}
        </p> : intent.edit && <ChangeSummary edit={intent.edit} l={l}/>}
        rationaleLabel={intent.edit || intent.transfer?.input ? (l==="ko"?"항목 설명 (필수)":l==="ar"?"وصف البند (مطلوب)":"Item description (required)") : undefined}
        target={intent.target}
        fixed={intent.fixed}
        initial={intent.edit ? {reason:intent.label==="once"?"other":"contract_term", rationale:intent.edit.note}
          : intent.transfer ? {rationale:intent.transfer.note} : undefined}
        fields={intent.fields}
        facts={intent.edit ? [] : [
          [tr("month"), page.period],
          [tr(intent.op === "open" ? "candidate" : "draftId"), <bdi>{intent.reference}</bdi>],
          ...(d
            ? ([
                [
                  ["source", "adjustment", "total"].map((k) => tr(k)).join(" / "),
                  <>
                    {money(d.currency, d.source, "source")} {money(d.currency, d.adjustment, "adjustment")}{" "}
                    {money(d.currency, d.total, "total")}
                  </>,
                ],
              ] as [string, React.ReactNode][])
            : []),
        ]}
        refusalTitle={tr("refused")}
        describe={(e) => (
          <>
            {e instanceof AdminError && e.fields.includes("candidate_mismatch") ? tr("candidateMismatch") :
              e instanceof AdminError && e.fields.includes("base_consumed") ? tr("lockedBase") : tr("failed")}
            {e instanceof AdminError && <details><summary>{tr("diagnostics")}</summary><bdi>{[e.code, ...e.fields, e.request].join(" ")}</bdi></details>}
          </>
        )}
        final={() => true}
        onClose={() => begin()}
        onDone={(_, openNote) => {
          if (!intent.transfer?.input) begin();
          if(intent.op==="release" || intent.op==="retire_approve"){released();return;}
          change({ month: page.period, selected: ["open","add","submit","remove"].includes(intent.op)?intent.target:"", after: "" }, true, intent.transfer && openNote && intent.transfer.input ? {...intent.transfer, note:openNote} : intent.transfer);
        }}
      /></>
    );
  return (
    <>
      {used>0 && editable && writable && !stale && !block && <div className="entry-count" role="status">
        <strong>{l==="ko"?"조정 항목":l==="ar"?"بنود التسوية":"Adjustment items"}</strong>
        <bdi dir="ltr">{used} / 100</bdi>
        <span>{l==="ko"?`삭제 포함 · ${remaining}개 추가 가능`:l==="ar"?`يشمل المحذوف · المتبقي ${remaining}`:`Includes removed items · ${remaining} remaining`}</span>
      </div>}
      {!canStart && <div className="adj-tools">
        <Button blocked={unsaved} onClick={() => change(reset)}>{tr("refresh")}</Button>
      </div>}
      {d&&!d.resolution&&!stale&&d.entries.some(e=>e.active)&&<>
        {d.state==="open" && <h4 className="entry-stage">{tr("savedItems")}</h4>}
        <div className="adjustment-ledger">
        {d.entries.filter(e=>e.active).map(e=><div key={e.id}>
          <strong><bdi>{e.alias || entryTitle(l,e.id,e.kind)}</bdi>
            <span className="ledger-reason"><bdi>{e.description || tr(e.reason)}</bdi></span>
          </strong>
          <span><bdi>{postingLabel(e.line)}</bdi></span>
          {(e.alias||e.input_rate)&&<span>{e.alias&&entryTitle(l,e.id,e.kind)}{e.alias&&e.input_rate?" · ":""}{e.input_rate&&e.input_rate+"%"}</span>}
          {money(d.currency,d.differences.find(x=>x.entry===e.id)?.amount||e.amount||e.target,e.kind==="fixed"?"adjustment":"total")}
          {writable&&editable&&action("remove",{...rev,entry:e.id})}
        </div>)}
        <div><strong>{tr(status(d))} · {tr("total")}</strong>{money(d.currency,d.total,"total")}</div>
      </div></>}
      {page.missing ? (
        <p>{tr(mode === "single_enterprise" ? "internal" : "missing")}</p>
      ) : (
        <>
          {page.partial && (
            <p role="alert">
              {tr("unknown")} <bdi>{page.request}</bdi>
            </p>
          )}
          {(page.closed || block === "issued") && (
            <p>
              {tr(page.closed ? "closed" : "issued")}{" "}
              <a href={correctionsHref(params, page.period)}>{tr(mode === "single_enterprise" ? "statement" : "correct")}</a>
            </p>
          )}
          {!d && !page.closed && !page.partial && block === "unknown" && <p role="alert">{tr("unknown")}</p>}
          {block==="waived" && <p>{tr("waived")}</p>}
          {canStart && choice?.c.adjustmentLocked && <p role="status">{tr("lockedBase")}</p>}
          {canStart && choice && !choice.c.adjustmentLocked && <AdjustmentStart rateBase={rateBase} history={{...history,currency:choice.c.convertedCurrency || choice.c.currency}} l={l} total={choice.c.converted || choice.c.total}
            currency={choice.c.convertedCurrency || choice.c.currency} onDirty={dirty => {setUnsaved(dirty); onDirty(dirty);}}
            onContinue={entry => {
              const id = unique();
              setUnsaved(false);
              setIntent({
                op:"open", target:id, label:"new", fields:[],
                fixed:{candidate:choice.c.id,candidate_digest:choice.c.digest},
                reference:[locked.name||choice.customer,choice.contract].join(" · "),
                transfer:{...entry, id, candidate:choice.c.id, digest:choice.c.digest, currency:choice.c.convertedCurrency || choice.c.currency,
                  period:page.period, customer:choice.customer, contract:choice.contract, total:choice.c.converted || choice.c.total},
              });
              onDirty(true);
            }}/>}
          {writable && choice && replace && !block && !choice.c.adjustmentLocked && (
            <div className="adj-tools">
              <Button
                variant="primary"
                blocked={!choice}
                reasonId={!choice ? "adj-choice" : undefined}
                onClick={() =>
                  choice &&
                  begin({
                    op: "open",
                    label: replace ? "replace" : "new",
                    target: unique(),
                    reference: [
                      choice.customer,
                      choice.contract,
                      choice.c.id,
                      choice.c.converted || choice.c.total,
                      choice.c.convertedCurrency || choice.c.currency,
                    ].join(" · "),
                    fixed: {
                      candidate: choice.c.id,
                      candidate_digest: choice.c.digest,
                      ...(replace && d ? { replaces: d.id, replaces_subject: d.subject } : {}),
                    },
                    fields: [],
                  })
                }
              >
                <span aria-hidden="true">+ </span>{tr(replace ? "replace" : "new")}
              </Button>
              {reason(choice ? "" : "choose", "choice")}
            </div>
          )}
          {d && remaining>0 && writable && editable && !stale && !block && (scope ?
            <ScopedEditor history={{...history,currency:d.currency}} initial={initial} key={d.id+"-"+d.revision} l={l} d={d} scope={scope} onReview={add} onDirty={(dirty) => {
              setUnsaved(dirty);
              onDirty(dirty);
            }}/> :
            <p role="alert">{tr("scopeMissing")}</p>)}
          <div className={d ? "adj-split" : "adj-list"}>
            <History className="adj-main" hidden={canStart && !page.rows.length}>
              {canStart && <summary>{tr("history")} · {page.rows.length}</summary>}
              {!page.partial && !!page.totals?.length && (
                <div className="adj-scroll">
                  <table className="adj-rows">
                    <caption>{tr("totals")}</caption>
                    <thead>
                      <tr>{headings}</tr>
                    </thead>
                    <tbody>
                      {page.totals.map((r) => (
                        <tr key={r.currency}>{figures(r)}</tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {!page.rows.length ? (
                !page.partial && <p>{tr("empty")}</p>
              ) : (
                <div className="adj-scroll">
                  <table className="adj-rows">
                    <thead>
                      <tr>
                        <th>
                          {customer} / {tr("contract")}
                        </th>
                        <th>{tr("candidate")}</th>
                        {headings}
                        <th>{tr("state")}</th>
                        <th>{tr("opener")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {page.rows.map((r) => (
                        <tr key={r.id} data-current={d?.id === r.id}>
                          <td>
                            <Button
                              blocked={unsaved}
                              aria-pressed={d?.id === r.id}
                              variant="ghost"
                              onClick={() => change({ month: page.period, selected: r.id })}
                            >
                              <bdi>{r.contract}</bdi>
                            </Button>
                            <small>
                              <bdi>{r.id}</bdi>
                            </small>
                          </td>
                          <td data-label={tr("candidate")}>
                            <bdi>{r.candidate}</bdi>
                          </td>
                          {figures(r)}
                          <td data-label={tr("state")}>
                            {tr(status(r))}
                            <small>{flags(r)}</small>
                          </td>
                          <td data-label={tr("opener")}>
                            <bdi>{r.opener}</bdi>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {after && <Button blocked={unsaved} onClick={() => change(reset)}>{tr("back")}</Button>}
              {page.next && <Button blocked={unsaved} onClick={() => change({ ...reset, after: page.next })}>{tr("next")}</Button>}
            </History>
            {d && (
              <article>
                <header className="adj-status">
                <h3>
                  {tr("total")} · {money(d.currency,d.total,"total")}
                </h3>
                <span>{[tr(status(d)), flags(d)].filter(Boolean).join(" · ")}</span>
                <Button blocked={unsaved} onClick={() => change({ month: page.period, selected: "" })}>{tr("back")}</Button>
                </header>
                <details><summary>{tr("draftId")}</summary><bdi>{d.id} · {d.candidate}</bdi></details>

                <details open={!editable}><summary>{tr("lines")} · {d.lines.length}</summary>
                <div className="adj-scroll">
                  <table className="adj-rows">
                    <caption>{tr("lines")}</caption>
                    <thead>
                      <tr>
                        <th>{tr("line")}</th>
                        <th>{tr("source")}</th>
                        <th>{tr("total")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {d.lines.map((x) => (
                        <tr key={x.id}>
                          <td>
                            <bdi title={x.id}>{service(x.id)}</bdi>
                          </td>
                          <td data-label={tr("source")}>{money(d.currency, x.amount, "source")}</td>
                          <td data-label={tr("total")}>{money(d.currency, x.adjusted, "total")}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                </details>
                <details><summary>{tr("changes")}</summary>
                {d.entries.map((e) => (
                  <div key={e.id}>
                    <div className={e.active ? "" : "adj-removed"}>
                      {e.alias && <><strong><bdi>{e.alias}</bdi></strong> · </>}
                      <bdi title={e.line}>{service(e.line)}</bdi> · {entryTitle(l,e.id,e.kind)} · {tr(e.reason)}
                      {e.description && <div className="adj-description"><bdi>{e.description}</bdi></div>}
                      <div>{money(d.currency, e.amount || e.target, e.kind === "fixed" ? "adjustment" : "total")}</div>
                      <small>
                        <bdi>
                          {e.author} · {e.written_at}
                        </bdi>
                      </small>
                      <bdi>
                        {e.evidence.join(", ")} {e.finding}
                      </bdi>
                    </div>
                    {d.differences
                      .filter((x) => x.entry === e.id)
                      .map((x) => (
                        <p key={x.line}>
                          {tr("adjustment")} {money(d.currency, x.amount, "adjustment")}
                        </p>
                      ))}
                    {!e.active ? (
                      <small>
                        <bdi>
                          {e.removed_by} · {e.removed_at}
                        </bdi>
                      </small>
                    ) : (
                      null
                    )}
                  </div>
                ))}</details>
                {d.check && (
                  <details>
                    <summary>{tr("check")}</summary>
                    {money(d.currency, d.check.final, "total")} <p>{tr("tax")}</p>
                    <p>
                      <bdi>{d.check.tax}</bdi>
                    </p>
                    {tr("allocation")} <bdi>{d.check.allocation}</bdi>
                  </details>
                )}
                <details>
                  <summary>{tr("history")}</summary>
                  {d.history.map((h, i) => (
                    <p key={i}>
                      {tr(h.action === "open" ? "new" : h.action)} ·{" "}
                      <bdi>
                        {h.actor} · {h.at} {h.request}
                      </bdi>
                      <br />
                      {h.reason}
                    </p>
                  ))}
                  <bdi>{d.subject}</bdi>
                </details>
                {(d.replaces || d.replaced_by) && (
                  <details>
                    <summary>{tr("links")}</summary>
                    <bdi>
                      {d.replaces} {d.replaces_subject}
                    </bdi>{" "}
                    <bdi>
                      {d.replaced_by} {d.replaced_by_subject}
                    </bdi>
                  </details>
                )}
                {writable && (
                  <div className="adj-actions">
                    {editable && (
                      <>
                        {!stale && (
                          <>
                            {d.state === "open"
                              ? action("submit", { ...rev, digest: d.digest }, d.entries.some((e) => e.active) ? "" : "edit")
                              : action("release", { ...rev, subject: d.subject }, independent)}
                          </>
                        )}
                        {action("withdraw", rev, user === d.opener ? "" : "owner")}
                        {action("decline", rev, independent)}
                      </>
                    )}
                    {replace && (
                      <>
                        {d.request && (
                          <p>
                            {tr("retry")}{" "}
                            <bdi>
                              {d.requester} · {d.request}
                            </bdi>
                          </p>
                        )}
                        {action("retire_request", { subject: d.subject, request: unique() })}
                        {d.request && action("retire_approve", request, user === d.requester ? "independent" : "")}
                      </>
                    )}
                    {d.request && action("retire_cancel", request, user === d.requester ? "" : "owner")}
                  </div>
                )}
              </article>
            )}
          </div>
        </>
      )}
    </>
  );
}
