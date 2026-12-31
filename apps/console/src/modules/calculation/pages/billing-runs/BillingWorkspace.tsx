import { operationsSuffix } from "../../../../shared/scope-query";
import { MonthlyRate } from "./MonthlyRate";
import "./monthly-ledger.css";
import { SupplierCompare } from "./SupplierCompare";
import { serviceCharges } from "./service-charges";
import { StatementFees } from "./ServiceCharges";
import { chargeDifference } from "./explain-model";
import { MonthlySetup } from "./MonthlySetup";
import { MonthlyApproval } from "./MonthlyApproval";
import type { Explanation } from "./explain-api";
import Adjustments from "../../../history/pages/credits-cases/Adjustments";
import { useEffect, useMemo, useRef, useState } from "react";
import { useService } from "../../../../service/context";
import type { Locale } from "../../../../shared/types";
import { draftReadClient } from "../../../issuance/pages/approval-inbox/drafts/client";
import { useDrafts } from "../../../issuance/pages/approval-inbox/drafts/use-drafts";
import { DraftActions } from "../../../issuance/pages/approval-inbox/drafts/Actions";
import { DraftFeedback, draftStateLabel } from "../../../issuance/pages/approval-inbox/drafts/display";
import { DraftOutcomes } from "../../../issuance/pages/approval-inbox/drafts/Outcomes";
import { loadDocuments, type DraftReader, type Summary } from "../../../issuance/pages/invoices/api";
import { DetailPage } from "../../../issuance/pages/invoices/Detail";

import { nextAction } from "./runs-model";
import { c } from "./runs-copy";
import { detailHref } from "../../../issuance/pages/invoices/model";
import { contractDocuments, matchingDocument, matchesInspection } from "./workspace";
import { ChargeExplanation } from "./ChargeExplanation";
import { CustomerDetail, NextStep } from "./CustomerDetail";
import { MoneyLines, RowBadge, Amount } from "./RunParts";
import type { MonthProps } from "./MonthPage";
import type { Row, Run } from "./runs-api";
import "../../../issuance/pages/approval-inbox/drafts/screen.css";
import "../../../issuance/pages/invoices/invoices.css";

type Props = Pick<MonthProps,"l"|"api"|"reader"|"names"|"viewer"|"query"|"exact"|"onDirty"> & {
  row: Row; run: Run; title: string; onChanged: (text:string)=>void;
};
const idle = () => {};

function DocumentState({client,item,l}:{client:DraftReader;item:Summary;l:Locale}) {
  const [record,setRecord]=useState<{item:Summary;client:DraftReader;number:string}>();
  useEffect(()=>{
    if(item.review_state!=="approved")return;
    let current=true;
    client.inspect(item.draft).then(detail=>{
      const number = detail.self_number ?? detail.portal_number;
      if(current && matchesInspection(item,detail) && number)
        setRecord({item,client,number});
    }).catch(()=>undefined);
    return ()=>{current=false;};
  },[client,item]);
  if(record?.item===item && record.client===client)
    return <span>{l==="ko"?"발행 기록":l==="ar"?"إصدار مسجّل":"Issue recorded"} · <bdi>{record.number}</bdi></span>;
  return <span>{draftStateLabel(l,item.review_state)}
    {item.review_state==="approved" && (l==="ko"?" · 발행 기록 미확인":l==="ar"?" · لم يتم التحقق من الإصدار":" · Issue unverified")}</span>;
}

function Approval({contract,onApproved,setup,l,doc,onDirty,exact,expanded}:{contract:string;onApproved:()=>void;setup:(terms:boolean)=>void;expanded:boolean;exact:boolean;l:Locale;doc:Summary;onDirty:(d:boolean)=>void}) {
  const binding=useDrafts();
  const {store,state,unresolved}=binding;
  const [editing,setEditing]=useState(false);
  useEffect(()=>{if(store) void store.open(doc.draft);},[store,doc.draft]);
  useEffect(()=>{onDirty(editing||unresolved);return ()=>onDirty(false);},[editing,unresolved,onDirty]);
  const draft=state.inspection.value;
  const entries=state.entries.filter(e=>e.intent.draft===doc.draft && e.intent.draftDigest===doc.digest);
  return <details className="mw-review" open={expanded}>
    <summary>{l==="ko"?"청구서 검토":l==="ar"?"مراجعة الفاتورة":"Invoice review"} · {draftStateLabel(l,draft && matchesInspection(doc,draft) ? draft.review?.state??"none" : doc.review_state)}</summary>
    <div className="b09-drafts">
    <DraftFeedback locale={l} loading={state.inspection.loading||state.context.loading} error={binding.error??state.inspection.error??state.context.error}/>
    {entries.length>0 && <DraftOutcomes locale={l} binding={{...binding,state:{...state,entries}}} onInspect={()=>{if(!editing) void store?.open(doc.draft);}}/>}
    {draft && (matchesInspection(doc,draft) ?
      <>
        <div className="mw-document">

          <Amount currency={draft.currency} amount={draft.total} exact={exact}/>
          <details className="audit-fold"><summary>{l==="ko"?"초안 번호":l==="ar"?"رقم المسودة":"Draft ID"}</summary><bdi dir="ltr">{draft.draft}</bdi></details>
        </div>
        <DraftActions contract={contract} onApproved={onApproved} setup={setup} key={draft.snapshot} locale={l} binding={binding} onDirty={setEditing}/>
      </> : <p role="alert">{l==="ko"?"문서가 변경됐습니다. 다시 조회하세요.":l==="ar"?"تغيّر المستند. أعد التحميل.":"The document changed. Reload to continue."}</p>)}
    </div>
  </details>;
}

export function BillingWorkspace({l,api,reader,names,viewer,query,exact,onDirty,row,run,title,onChanged}:Props) {
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const session=useService()?.session;
  const client=useMemo(()=>session?draftReadClient(session):null,[session]);
  const [explanation,setExplanation]=useState<Explanation|null>();
  const [pricing,setPricing]=useState(false);
  const [expanded,setExpanded]=useState(false);
  const [tab,setTab]=useState(0);
  const steps = useRef<HTMLElement>(null);
  useEffect(() => {
    const nav = steps.current;
    const selected = nav?.querySelector('[aria-pressed="true"]');
    if (!nav || !selected) return;
    const reveal = () => {
      const bounds = nav.getBoundingClientRect();
      const active = selected.getBoundingClientRect();
      if (active.left < bounds.left || active.right > bounds.right) {
        nav.scrollLeft += active.left - bounds.left - (bounds.width - active.width) / 2;
      }
    };
    reveal();
    if (typeof ResizeObserver==="undefined") return;
    const observer = new ResizeObserver(reveal);
    observer.observe(nav);
    return () => observer.disconnect();
  }, [tab]);
  const [reviewing,setReviewing]=useState(false);
  const [preview,setPreview]=useState(false);
  const [busy,setBusy]=useState(false);
  const [recordEditing,setRecordEditing]=useState(false);
  const willDiscard = busy || recordEditing;
  const [invoiceRevision,setInvoiceRevision]=useState(0);
  const [documents,setDocuments]=useState<{client:typeof client; rows:Summary[]|null}>();
  const {period}=run;
  const next=nextAction(row,run.status==="closed");
  const hasAction=next.kind!=="none";
  const needsCalculation=next.kind==="calculate" || next.kind==="recalculate";
  const pendingCharge=next.kind==="decide_approval";
  const refreshed=()=>onChanged(t("처리 결과를 다시 조회했습니다.","Billing refreshed.","تم تحديث الفوترة."));
  useEffect(()=>{document.getElementById("mw-focus")?.focus();},[]);
  const lang=query.get("lang")??l;
  const context = operationsSuffix(query);
  const labels=[t("요금 검토","Review charges","مراجعة الرسوم"),t("검토 및 승인","Review and approve","المراجعة والاعتماد"),t("청구서 및 발행","Invoice and issue","الفاتورة والإصدار"),t("처리 근거","Evidence","الأدلة"),t("고정 요금·조정·할인","Fees and adjustments","الرسوم والتسويات والخصومات"),t("ERP 연동 (선택)","ERP (optional)","نظام تخطيط الموارد (اختياري)")];
  labels.push(t("발행 설정","Issuance settings","إعدادات الإصدار"),t("납부 조건","Payment terms","شروط الدفع"));
  const ctx={l,api,run,lang,exact,onChanged,query};
  useEffect(()=>{onDirty(willDiscard);return ()=>onDirty(false);},[willDiscard,onDirty]);
  useEffect(()=>{
    if(!client||!preview)return;
    let active=true;
    loadDocuments(client).then(d=>{if(active)setDocuments({client,rows:d.rows});},()=>{if(active)setDocuments({client,rows:null});});
    return ()=>{active=false;};
  },[client,tab,invoiceRevision,preview]);
  const rows=documents?.client===client?documents.rows:undefined;
  const related=contractDocuments(period,row,rows??[]);
  const doc=rows&&matchingDocument(period,row,rows);
  const canDiscard=()=>!willDiscard||window.confirm(t("입력한 내용을 버리고 이동할까요?","Discard unsaved input?","تجاهل المدخلات غير المحفوظة؟"));
  const switchTo=(n:number)=>{
    if(n===tab||!canDiscard())return;
    setPricing(false);setReviewing(false);setPreview(false);setExpanded(false);
    setDocuments(undefined);setBusy(false);setRecordEditing(false);setTab(n);
  };
  const showEditor=()=>{
    if(tab!==0 || reviewing || preview || willDiscard) {
      if(!canDiscard())return;
      setPreview(false);setDocuments(undefined);setReviewing(false);
      setBusy(false);
      setRecordEditing(false);
      setTab(0);
    }
    setPricing(false);
    setExpanded(true);
    requestAnimationFrame(()=>{
      const panel=document.getElementById("mw-adjustments");
      panel?.querySelector<HTMLElement>("button:not(:disabled),input:not(:disabled),select:not(:disabled)")?.focus({preventScroll:true});
      panel?.scrollIntoView({block:"nearest"});
    });
  };
  const toggleEditor=()=>{
    if(!expanded)showEditor();
    else if(canDiscard()) {
      setBusy(false);
      setExpanded(false);
    }
  };
  labels.push(t("공급사 대조","Supplier comparison","مطابقة المورد"));
  const source=explanation && explanation.period===period && explanation.top.contract===row.contract &&
    explanation.top.customer===row.customer && row.candidates.length===explanation.top.candidates.length &&
    row.candidates.every(c=>explanation.top.candidates.some(v=>v.id===c.id&&v.digest===c.digest)) ? explanation : null;
  const estimate=preview && !doc && !row.adjustmentBlocked && source?.lines ? serviceCharges(source,source.lines.items,source.lines.next) : null;
  const [sale]=row.charge;
  const [net]=row.adjusted??row.charge;
  const adjustmentNet=net&&sale&&sale.currency===net.currency&&row.charge.length===1&&row.adjusted?.length===1?chargeDifference(net.amount,sale.amount):null;
  const setup=(terms:boolean)=>switchTo(terms?7:6);
  const invoicePreview=estimate && source && sale && net && row.charge.length===1 && (row.adjusted??row.charge).length===1 && sale.currency===net.currency && <section className="bill-estimate">
          <h3>{preview?t("발행 전 · 승인된 조정만 포함","Not issued · approved changes only","قبل الإصدار · التسويات المعتمدة فقط"):t("고객 청구서 미리보기 · 발행 전","Invoice preview · not issued","معاينة الفاتورة قبل الإصدار")}</h3>
          {estimate.map(p=><div key={p.key}><h4><bdi>{p.name}</bdi></h4>
            {p.services.map(s=><div className="statement-fees" key={s.key}><bdi>{s.name}</bdi><Amount amount={s.amount} currency={s.currency} exact={exact}/></div>)}
          </div>)}
          <StatementFees data={source} l={l} providers={estimate} exact={exact}/>
          {adjustmentNet && adjustmentNet!=="0" && <div className="statement-fees">{t("승인된 조정","Approved changes","التسويات المعتمدة")}<Amount amount={adjustmentNet} currency={net.currency} exact={exact}/></div>}
          <div className="statement-subtotal">{t("예상 세전 합계","Estimated subtotal","المجموع قبل الضريبة")}<Amount amount={net.amount} currency={net.currency} exact={exact}/></div>
        </section>;
  const toggleInvoice=()=>{
    if(!canDiscard())return;
    setBusy(false);setRecordEditing(false);setReviewing(false);setExpanded(false);setPricing(false);
    setDocuments(undefined);setPreview(!preview);
  };
  const returnToInvoice=()=>{
    if(!canDiscard())return;
    setBusy(false);setRecordEditing(false);setTab(0);setPreview(true);setDocuments(undefined);
    requestAnimationFrame(()=>document.getElementById("mw-invoice-toggle")?.focus());
  };
  const reopenInvoice=()=>{
    setBusy(false);setRecordEditing(false);setDocuments(undefined);
    setInvoiceRevision(value=>value+1);
  };
  const invoice=<section className="mw-invoice">
    <button type="button" id="mw-invoice-toggle" className="mw-edit" aria-expanded={preview} onClick={toggleInvoice}>
      <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6"><path d={preview?"M3 6l5 5 5-5":l==="ar"?"M10 3L5 8l5 5":"M6 3l5 5-5 5"}/></svg>
      {t("청구서 미리보기 및 발행","Preview and issue invoice","معاينة الفاتورة وإصدارها")}
    </button>
    {preview && (!client || rows===null ? <p role="alert">{t("청구서 조회 권한과 연결을 확인하세요.","Check invoice access and connection.","تحقق من صلاحيات الفاتورة والاتصال.")}</p> :
      !rows ? <p role="status">{t("청구서 조회 중…","Loading invoice…","جارٍ تحميل الفاتورة…")}</p> :
      doc ? <div className="i01-screen">
        <DetailPage key={doc.draft} expected={doc} l={l} client={client} reader={reader} api={api} id={doc.draft} query={query} names={names} user={viewer} onPhase={idle}
          onRecording={setRecordEditing} review={(current,refresh)=><Approval contract={row.contract} setup={setup} expanded exact={exact} l={l} doc={current} onDirty={setBusy} onApproved={refresh}/>}/>
      </div> :
      related.length ? <section className="ledger-documents">
        <h4>{t("계약별 청구서","Contract invoices","فواتير العقد")} ({related.length})</h4>
        <p>{t("계산 내역을 확인할 문서를 선택하세요.","Select a document to check its calculation.","اختر مستندًا لمراجعة حسابه.")}</p>
        <ul>{related.map(item=><li key={item.draft}>
          <bdi>{item.draft}</bdi>
          <DocumentState client={client} item={item} l={l}/>
          <Amount amount={item.total} currency={item.currency} exact={exact}/>
          <a aria-label={t("열기","Open","فتح")+" "+item.draft} href={detailHref(item.draft,new URLSearchParams({...Object.fromEntries(query),period,customer:row.customer}))}>{t("열기","Open","فتح")}</a>
        </li>)}</ul>
      </section> :
      <>
        {invoicePreview}
        {needsCalculation || pendingCharge || next.kind==="request_approval" || row.adjustmentBlocked ?
          <p role="status">{t("요금 계산과 승인을 완료하면 청구서를 만들 수 있습니다.","Complete charge calculation and approval to create the invoice.","أكمل حساب الرسوم واعتمادها لإنشاء الفاتورة.")}</p> :
          <MonthlyApproval openInvoice={reopenInvoice} setup={setup} mode="final" {...{l,row,period}} onDirty={setBusy} reload={refreshed}/>}
      </>)}
  </section>;
  const action=tab===0 && !expanded && !pricing && !preview && hasAction && !needsCalculation &&
      <div id="ledger-action">
        {pendingCharge ? reviewing ?
          <MonthlyApproval mode="charge" {...{l,row,period}} onDirty={setBusy} reload={refreshed}/> :
          <button type="button" className="bill-action" onClick={()=>setReviewing(true)}>{labels[1]}</button>
          : <NextStep act={{l,api,period,cycle:run.cycle,lang,onChanged,query}} row={row} closed={run.status==="closed"}/>}
      </div>;
  const after=<>
    {invoice}
    <details className="ledger-more supplier-review"><summary>{labels[8]}</summary>
      {source ? <SupplierCompare key={JSON.stringify([period,row.contract,row.candidates.map(c=>c.digest)])} data={source} l={l}/> :
        <p role="status">{t("청구 내역에서 계산 결과를 확인하세요.","Check the calculation in Charges.","تحقق من الحساب في الرسوم.")}</p>}
      <a href={"#/reconciliation?"+new URLSearchParams({"bill-month":period,"bill-contract":row.contract,lang:l}) + context}>{t("공급사 대사 열기","Open reconciliation","فتح المطابقة")}</a>
    </details>
  </>;
  const togglePricing=()=>{
    if(!canDiscard())return;
    setPreview(false);setDocuments(undefined);setReviewing(false);setBusy(false);setRecordEditing(false);setExpanded(false);
    setPricing(!pricing);
  };
  const rates=<div className="rate-edit">
    <button type="button" className="mw-edit" aria-expanded={pricing} onClick={togglePricing}>
      {pricing?t("요율 편집 닫기","Close editor","إغلاق المحرر"):t("계약 요율 수정","Edit contract rates","تعديل تعرفة العقد")}
    </button>
    {pricing&&<MonthlyRate key={JSON.stringify([period,row.contract,session?.workspace,session?.user])} l={l} row={row} period={period} dirty={setBusy} done={togglePricing}/>}
  </div>;
  const beforeRetry=()=>{
    if(!canDiscard())return false;
    setPreview(false);setReviewing(false);setDocuments(undefined);
    setBusy(false);setRecordEditing(false);setExplanation(undefined);
    return true;
  };
  const adjustment={beforeRetry,rates,action,totals:<>
    {source && !row.adjustmentBlocked && net && sale && adjustmentNet && !/^[-+]?0(\.0+)?$/.test(adjustmentNet) && source.top.charge.length===1 && source.top.charge[0].currency===sale.currency && source.top.charge[0].amount===sale.amount && <>
      <div className="statement-fees">{t("승인된 조정","Approved adjustments","التسويات المعتمدة")}<Amount amount={adjustmentNet} currency={net.currency} exact={exact}/></div>
      <div className="statement-subtotal">{t("조정 후 세전 합계","Adjusted subtotal","المجموع بعد التسويات قبل الضريبة")}<Amount amount={net.amount} currency={net.currency} exact={exact}/></div>
    </>}
  </>,after,blocked:row.adjustmentBlocked,expanded,toggle:toggleEditor,panel:(
    <section id="mw-adjustments" hidden={!expanded} aria-label={labels[4]}>
    {expanded && <>
      <div className="mw-context">
        <span className="mw-safety">{t("승인된 조정만 세전 금액에 반영됩니다. 발행 준비가 시작되면 조정이 제한됩니다.","Only approved changes affect the subtotal. Changes are restricted once invoice preparation starts.","تُطبق التعديلات المعتمدة فقط قبل الضريبة، وتُقيّد التعديلات عند بدء إعداد الفاتورة.")}</span>
      </div>
      <Adjustments exact={exact} explanation={source} locked={row} released={()=>onChanged(t("조정을 반영했습니다.","Adjustment applied.","تم تطبيق التسوية."))} l={l} params={new URLSearchParams({period,lang})} onDirty={setBusy} onState={idle}/>
    </>}
    </section>
  )};
  return <section className="mw-selected" aria-label={title} onChangeCapture={e=>{
    const field = e.target;
    if (field instanceof HTMLTextAreaElement && field.closest('[data-command="closing.item_complete"]')) {
      setRecordEditing(field.value.length > 0);
    }
  }}>
    <header className="bill-heading">
      <div>
        <div className="bill-scope"><bdi>{period}</bdi><RowBadge l={l} status={row.status}/></div>
        <h3 tabIndex={-1} id="mw-focus">{title}</h3>
      </div>
      <div className="bill-amount">
        <span>{t("고객 청구액","Customer charge","رسوم العميل")}</span>
        {needsCalculation && !row.charge.length ? <strong>—</strong> : row.adjustmentBlocked ? <strong>{t("조정 확인 필요","Check adjustments","تحقق من التسويات")}</strong> :
          <MoneyLines l={l} money={row.adjusted??row.charge} exact={exact}/>}
      </div>
    </header>
    {tab===0 && needsCalculation && <div className="bill-start">
      <strong>{t("청구액을 먼저 계산하세요","Calculate the charge first","احسب الرسوم أولاً")}</strong>
      <a href={"#/rates?"+new URLSearchParams({lang,view:"setup",record:"policy",contract:row.contract,"bill-month":period,"bill-contract":row.contract}) + context}>
        {t("계약 요율 확인","Check contract pricing","تحقق من تسعير العقد")}
      </a>
      <NextStep act={{l,api,period,cycle:run.cycle,lang,onChanged,query}} row={row} closed={run.status==="closed"}/>
    </div>}
    <nav ref={steps} className="mw-steps" aria-label={t("청구 작업","Billing tasks","مهام الفوترة")}>
      {[0,3,6,5].filter(i=>i!==5||!row.candidates.some(c=>c.selfIssue)).map(i=><button type="button" key={i} aria-pressed={tab===i||i===6&&tab===7}
        onClick={()=>switchTo(i)}>{i===0?t("요금 및 청구서","Charges and invoicing","الرسوم والفوترة"):labels[i]}</button>)}
    </nav>
    {(tab===6||tab===7)&&<>
      <div className="mw-setup-bar">
        <button type="button" aria-pressed={tab===6} onClick={()=>setup(false)}>{labels[6]}</button>
        <button type="button" aria-pressed={tab===7} onClick={()=>setup(true)}>{labels[7]}</button>
        <button type="button" onClick={returnToInvoice}>{labels[2]} {l==="ar"?"←":"→"}</button>
      </div>
      <MonthlySetup key={tab} {...{l,row,period}} terms={tab===7} onDirty={setBusy}/>
    </>}
    {tab===5 && <MonthlyApproval mode="erp" {...{l,row,period}} onDirty={setBusy} reload={refreshed}/>}
    <div hidden={tab!==0}><ChargeExplanation adjustment={adjustment} onLoaded={setExplanation} l={l} reader={reader} period={period} contract={row.contract} exact={exact} lang={lang}/></div>
    {tab===0 && explanation===null && after}
    {tab===5&&<div className="mw-next">
      <strong>{c.nextStep(l)}</strong>
      <button type="button" onClick={returnToInvoice}>{labels[2]} {l==="ar"?"←":"→"}</button>
    </div>}
    {tab===3&&<CustomerDetail ctx={ctx} row={row} title={title}/>}
  </section>;
}
