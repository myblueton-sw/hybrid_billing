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
import { loadDocuments, type Summary } from "../../../issuance/pages/invoices/api";
import { DetailPage } from "../../../issuance/pages/invoices/Detail";

import { nextAction } from "./runs-model";
import { c } from "./runs-copy";
import { matchingDocument, matchesInspection } from "./workspace";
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

function Approval({setup,l,doc,onDirty,exact,expanded}:{setup:(terms:boolean)=>void;expanded:boolean;exact:boolean;l:Locale;doc:Summary;onDirty:(d:boolean)=>void}) {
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
          <bdi dir="ltr">{draft.draft}</bdi>
        </div>
        <DraftActions setup={setup} key={draft.snapshot} locale={l} binding={binding} onDirty={setEditing}/>
      </> : <p role="alert">{l==="ko"?"문서가 변경됐습니다. 다시 조회하세요.":l==="ar"?"تغيّر المستند. أعد التحميل.":"The document changed. Reload to continue."}</p>)}
    </div>
  </details>;
}

export function BillingWorkspace({l,api,reader,names,viewer,query,exact,onDirty,row,run,title,onChanged}:Props) {
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const session=useService()?.session;
  const client=useMemo(()=>session?draftReadClient(session):null,[session]);
  const [explanation,setExplanation]=useState<Explanation|null>(null);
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
  const [preview,setPreview]=useState(false);
  const [busy,setBusy]=useState(false);
  const [recordEditing,setRecordEditing]=useState(false);
  const willDiscard = busy || recordEditing;
  const [documents,setDocuments]=useState<{client:typeof client; rows:Summary[]|null}>();
  const {period}=run;
  const next=nextAction(row,run.status==="closed");
  const hasAction=next.kind!=="none";
  const needsCalculation=next.kind==="calculate" || next.kind==="recalculate";
  const pendingCharge=next.kind==="decide_approval";
  const refreshed=()=>onChanged(t("처리 결과를 다시 조회했습니다.","Billing refreshed.","تم تحديث الفوترة."));
  const closing=next.kind==="record_approval";
  const recordLabel=t("마감에 승인 기록","Record approval for closing","تسجيل الاعتماد للإقفال");

  useEffect(()=>{document.getElementById("mw-focus")?.focus();},[]);
  const lang=query.get("lang")??l;
  const labels=[t("요금 검토","Review charges","مراجعة الرسوم"),t("검토 및 승인","Review and approve","المراجعة والاعتماد"),t("청구서 및 발행","Invoice and issue","الفاتورة والإصدار"),t("처리 근거","Evidence","الأدلة"),t("고정 요금·조정·할인","Fees and adjustments","الرسوم والتسويات والخصومات"),t("ERP 연동","ERP","نظام تخطيط الموارد")];
  labels.push(t("발행 설정","Issuance settings","إعدادات الإصدار"),t("납부 조건","Payment terms","شروط الدفع"));
  const ctx={l,api,run,lang,exact,onChanged,query};
  useEffect(()=>{onDirty(willDiscard||preview);return ()=>onDirty(false);},[willDiscard,preview,onDirty]);
  useEffect(()=>{
    if(!client||tab!==1&&tab!==2)return;
    let active=true;
    loadDocuments(client).then(d=>{if(active)setDocuments({client,rows:d.rows});},()=>{if(active)setDocuments({client,rows:null});});
    return ()=>{active=false;};
  },[client,tab]);
  const rows=documents?.client===client?documents.rows:undefined;
  const doc=rows&&matchingDocument(period,row,rows);
  const canDiscard=()=>!willDiscard||window.confirm(t("입력한 내용을 버리고 이동할까요?","Discard unsaved input?","تجاهل المدخلات غير المحفوظة؟"));
  const switchTo=(n:number)=>{
    if(n===tab||!canDiscard())return;
    setExpanded(false);
    setDocuments(undefined);setBusy(false);setRecordEditing(false);setTab(n);
  };
  const showEditor=()=>{
    if(tab!==0) {
      if(!canDiscard())return;
      setDocuments(undefined);
      setBusy(false);
      setRecordEditing(false);
      setTab(0);
    }
    setExpanded(true);
    requestAnimationFrame(()=>{
      const panel=document.getElementById("mw-adjustments");
      panel?.focus({preventScroll:true});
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
  const adjustment={blocked:row.adjustmentBlocked,expanded,toggle:toggleEditor,panel:(
    <section id="mw-adjustments" tabIndex={-1} hidden={!expanded} aria-label={labels[4]}>
    {expanded && <>
      <div className="mw-context">
        <strong><bdi>{period}</bdi></strong>
        {explanation?.layers.map(layer=><span key={layer.candidate}><bdi>{layer.providerName||layer.provider}</bdi> · <bdi>{layer.account}</bdi></span>)}
        <span className="mw-safety">{t("승인된 조정만 세전 금액에 반영됩니다. ERP 제출 준비 후에는 변경할 수 없습니다.","Only approved changes affect the subtotal. ERP preparation locks changes.","تُطبق التعديلات المعتمدة فقط قبل الضريبة، وتتوقف التعديلات عند تجهيز الإرسال.")}</span>
      </div>
      <Adjustments exact={exact} explanation={explanation} locked={row} released={()=>onChanged(t("조정을 반영했습니다.","Adjustment applied.","تم تطبيق التسوية."))} l={l} params={new URLSearchParams({period,lang})} onDirty={setBusy} onState={idle}/>
    </>}
    </section>
  )};
  const setup=(terms:boolean)=>switchTo(terms?7:6);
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
      {hasAction && !needsCalculation && tab===0 &&
        <button className="bill-action" type="button" onClick={()=>switchTo(1)}>
          {closing?recordLabel:pendingCharge?labels[1]:t("다음 작업 확인","View next task","عرض المهمة التالية")}
        </button>}
    </header>
    {tab===0 && needsCalculation && <div className="bill-start">
      <strong>{t("청구액을 먼저 계산하세요","Calculate the charge first","احسب الرسوم أولاً")}</strong>
      <a href={"#/rates?"+new URLSearchParams({lang,view:"setup",record:"policy",contract:row.contract,"bill-month":period,"bill-contract":row.contract})}>
        {t("계약 요율 확인","Check contract pricing","تحقق من تسعير العقد")}
      </a>
      <NextStep act={{l,api,period,cycle:run.cycle,lang,onChanged}} row={row} closed={run.status==="closed"}/>
    </div>}
    <nav ref={steps} className="mw-steps" aria-label={t("청구 작업","Billing tasks","مهام الفوترة")}>
      {[0,1,5,2,3,6].map(i=><button type="button" key={i} aria-pressed={tab===i||i===6&&tab===7}
        onClick={()=>switchTo(i)}>{i===0?t("요금 및 조정","Charges and adjustments","الرسوم والتسويات"):labels[i]}</button>)}
    </nav>
    {(tab===6||tab===7)&&<>
      <div className="mw-setup-bar">
        <button type="button" aria-pressed={tab===6} onClick={()=>setup(false)}>{labels[6]}</button>
        <button type="button" aria-pressed={tab===7} onClick={()=>setup(true)}>{labels[7]}</button>
        <button type="button" onClick={()=>switchTo(2)}>{labels[2]} {l==="ar"?"←":"→"}</button>
      </div>
      <MonthlySetup key={tab} {...{l,row,period}} terms={tab===7} onDirty={setBusy}/>
    </>}
    {tab===5 && <MonthlyApproval mode="erp" {...{l,row,period}} onDirty={setBusy} reload={refreshed}/>}
    {tab===0 && row.adjusted?.some(a=>!row.charge.some(c=>c.currency===a.currency && c.amount===a.amount)) && !row.adjustmentBlocked && <p>{t("위 금액은 승인된 조정을 포함합니다. 아래는 조정 전 계산 내역입니다.","The total above includes approved adjustments. The calculation below shows the original charges.","يشمل الإجمالي أعلاه التسويات المعتمدة. تعرض التفاصيل أدناه الرسوم الأصلية.")}</p>}
    <div hidden={tab!==0} onChangeCapture={e=>{if((e.target as Element).closest(".charge-review"))setPreview(true);}}><ChargeExplanation adjustment={adjustment} onLoaded={setExplanation} l={l} reader={reader} period={period} contract={row.contract} exact={exact} lang={lang}/></div>
    {(tab===5 || tab===1 && !hasAction)&&<div className="mw-next">
      <strong>{c.nextStep(l)}</strong>
      <button type="button" onClick={()=>switchTo(tab===1?5:2)}>{labels[tab===1?5:2]} {l==="ar"?"←":"→"}</button>
    </div>}
    {tab===3&&<CustomerDetail ctx={ctx} row={row} title={title}/>}
    {tab===1&&pendingCharge&&<MonthlyApproval mode="charge" {...{l,row,period}} onDirty={setBusy} reload={refreshed}/>}
    {tab===1&&hasAction&&!needsCalculation&&!pendingCharge&&<NextStep act={{l,api,period,cycle:run.cycle,lang,onChanged}} row={row} closed={run.status==="closed"}/>}
    {(tab===1||tab===2)&&(!client || rows===null ? <p role="alert">{t("청구서 조회 권한 또는 연결을 확인하세요.","Check invoice access or connection.","تحقق من صلاحية الوصول أو الاتصال.")}</p> :
      !rows ? <p role="status">{t("청구서 조회 중…","Loading invoice…","جارٍ تحميل الفاتورة…")}</p> :
      !doc ? tab===1 ? (needsCalculation || !hasAction ? <div className="bill-start">
        <span>{needsCalculation?t("청구액 계산 후 승인을 요청할 수 있습니다.","Calculate charges before requesting approval.","احسب الرسوم قبل طلب الاعتماد."):t("현재 검토할 요청이 없습니다.","No requests to review.","لا توجد طلبات للمراجعة.")}</span>
        <button type="button" className="mw-edit" onClick={()=>switchTo(0)}>{t("요금 및 조정으로 돌아가기","Return to charges","العودة إلى الرسوم")}</button>
      </div> : null) : rows.some(r=>r.customer_id===row.customer&&r.period===period&&r.contract===row.contract) ?
        <p role="alert">{t("일치하는 청구서를 하나로 확정할 수 없습니다.","Cannot identify a unique matching invoice.","تعذر تحديد فاتورة مطابقة واحدة.")}</p> :
        <MonthlyApproval setup={setup} mode="final" {...{l,row,period}} onDirty={setBusy} reload={refreshed}/> :
      tab===1?<Approval setup={setup} expanded={!hasAction} exact={exact} l={l} doc={doc} onDirty={setBusy}/>:
      <div className="i01-screen" onChangeCapture={()=>setBusy(true)}>
        <DetailPage key={doc.draft} expected={doc} l={l} client={client} reader={reader} api={api} id={doc.draft} query={query} names={names} user={viewer} onPhase={idle}/>
      </div>)}
  </section>;
}
