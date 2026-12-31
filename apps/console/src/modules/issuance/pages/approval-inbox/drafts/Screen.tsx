import { useAdminClient } from "../../../../../service/context";
import { detailHref } from "../../invoices/model";
import { DraftActions } from "./Actions";
import { DraftEvidence } from "./Evidence";
import { DraftOutcomes } from "./Outcomes";
import { DraftFeedback,draftStateLabel } from "./display";
import { useEffect,useRef,useState } from "react";
import type { Locale } from "../../../../../shared/types";
import { t } from "../copy";
import { fixedMoney } from "./contract";
import { useDrafts } from "./use-drafts";
import "./screen.css";
import { Button } from "../../../../../shared/controls/Button";
import { lc } from "../../../../../shared/list/list-copy";
const items=["list-scope","list-paging","list-row","inspect","action-state","term-choice","owned-recovery","flow"].map(id=>`B09:draft:${id}`);
const mono=(value:string|number)=><bdi dir="ltr">{value}</bdi>;
export default function DraftScreen({locale:l,onState,onDirty}:{locale:Locale;onState:(state:string,items:string[])=>void;onDirty?:(dirty:boolean)=>void}) {
 const api=useAdminClient();
 const [directory,setDirectory]=useState<{api:typeof api;names:Map<string,string>}>();
 useEffect(()=>{
  let current=true;
  api.organizations({kind:"hierarchy",limit:1}).then(result=>{
   if(current)setDirectory({api,names:new Map(result.parties.filter(p=>p.name).map(p=>[p.id,p.name]))});
  },()=>undefined);
  return ()=>{current=false;};
 },[api]);
 const customer=(r:{customer_id:string;customer_name?:string})=>r.customer_name||(directory?.api===api&&directory.names.get(r.customer_id))||r.customer_id;
 const binding=useDrafts(),{store,state}=binding;
 const [editing,setEditing]=useState(false);
 const [pages,setPages]=useState<string[]>([""]),[lines,setLines]=useState<string[]>([""]);
 const heading=useRef<HTMLHeadingElement>(null),page=state.list.value,draft=state.inspection.value;
 useEffect(()=>{if(store){setPages([""]);setLines([""]);const id=new URLSearchParams(location.hash.split("?")[1]).get("draft-id");let active=true;void store.list().then(()=>{if(active&&id)void store.open(id);});return()=>{active=false;};}},[store]);
 useEffect(()=>{onDirty?.(binding.unresolved||editing);return()=>onDirty?.(false);},[binding.unresolved,editing,onDirty]);
 useEffect(()=>{onState(JSON.stringify({view:"drafts",state:state.inspection.error||state.list.error?"error":state.inspection.loading||state.list.loading?"loading":draft?"draft-detail":"draft-list"}),items);},[state.inspection.error,state.list.error,state.inspection.loading,state.list.loading,draft,onState]);
 useEffect(()=>{if(draft)heading.current?.focus();},[draft]);
 const approved=draft?.review?.state==="approved";
 const completed=approved&&state.entries.length>0&&state.entries.every(e=>e.phase==="recorded"&&e.intent.draft===draft.draft);
 const outcomes=<DraftOutcomes locale={l} binding={binding} onInspect={inspect}/>;
 function discard(){return !editing||window.confirm(t(l,"Discard the unsaved action form?","저장하지 않은 작업 입력을 버릴까요?","هل تريد تجاهل بيانات الإجراء غير المحفوظة؟"));}
 function inspect(id:string){if(discard()){setLines([""]);void store?.open(id);}}
 function refresh(){if(!discard())return;setPages([""]);setLines([""]);void store?.list();}
 function move(after:string,back=false){if(!page||!discard())return;setPages(back?pages.slice(0,-1):[...pages,after]);setLines([""]);void store?.list(after,after?page.snapshot:"");}
 function linePage(after:string,back=false){if(!draft||!discard())return;setLines(back?lines.slice(0,-1):[...lines,after]);void store?.open(draft.draft,after,after?draft.snapshot:"");}
 return <section className="b09-drafts" data-layout="containers" aria-label={t(l,"Issuance drafts","발행 초안","مسودات الإصدار")}>
  <header>
   <h2>{t(l,"Issuance drafts","발행 초안","مسودات الإصدار")}</h2>
   {page&&<span role="status">{t(l,"Drafts","초안","المسودات")} {mono(page.count)}</span>}
   <Button onClick={refresh} blocked={!store||state.list.loading}>{t(l,"Refresh","새로 조회","تحديث")}</Button>
   <p>{t(l,"Demo records. Approving a draft does not issue or deliver the invoice.","데모 기록입니다. 초안 승인 후 발행과 전달은 별도로 진행합니다.","سجلات تجريبية. لا يؤدي اعتماد المسودة إلى إصدار الفاتورة أو تسليمها.")}</p>
  </header>
  {completed?<details><summary>{t(l,"Draft operation results","초안 작업 결과","نتائج عمليات المسودة")} ({state.entries.length})</summary>{outcomes}</details>:outcomes}
  <DraftFeedback locale={l} error={binding.error??state.list.error} loading={state.list.loading}/>
  <div className={"b09-draft-workspace"+(!page?" b09-draft-single":"")}>
   <section aria-label={t(l,"Draft list","초안 목록","قائمة المسودات")}>
    {page?.count===0&&<p>{t(l,"No drafts are retained in this workspace.","이 업무 공간에 보관된 초안이 없습니다.","لا توجد مسودات محفوظة في مساحة العمل هذه.")}</p>}
    <ul className="b09-draft-list">{page?.rows.map(row=><li key={row.draft}><Button aria-pressed={state.selected===row.draft} onClick={()=>inspect(row.draft)}><strong><bdi>{customer(row)}</bdi></strong>
      <span className="draft-value">{mono(`${row.currency} ${fixedMoney(row.total,row.scale)}`)}</span>
      <span>{mono(row.period)}</span>
      <span>{draftStateLabel(l,row.review_state)}</span>
      <span className="visually-hidden">{draftStateLabel(l,row.submission_state)} {mono(row.draft)}</span></Button></li>)}</ul>
    {page&&<nav className="b09-draft-pages" aria-label={t(l,"Draft pages","초안 페이지","صفحات المسودات")}><span>{t(l,"Page","페이지","الصفحة")} {mono(pages.length)}</span><Button blocked={pages.length<2} onClick={()=>move(pages[pages.length-2],true)} reasonId="b09-drafts-1-reason">{t(l,"Previous","이전","السابق")}</Button>{(pages.length<2) && <span id="b09-drafts-1-reason" className="visually-hidden">{lc.atFirst(l)}</span>}<Button blocked={!page.next} onClick={()=>move(page.next)} reasonId="b09-drafts-2-reason">{t(l,"Next","다음","التالي")}</Button>{(!page.next) && <span id="b09-drafts-2-reason" className="visually-hidden">{lc.noNext(l)}</span>}</nav>}
   </section>
   <section className="b09-draft-detail" aria-label={t(l,"Draft details","초안 상세","تفاصيل المسودة")}>
    <DraftFeedback locale={l} loading={state.inspection.loading} error={state.inspection.error}/>
    {!state.selected&&<p>{t(l,"Select a draft to inspect its frozen evidence and latest review.","초안을 선택하여 고정된 근거와 마지막 검토를 확인하세요.","اختر مسودة للاطلاع على أدلتها المثبتة وآخر مراجعة لها.")}</p>}
    {draft&&<>
     <h3 className="draft-heading" tabIndex={-1} ref={heading}>
      <bdi>{customer(draft)}</bdi>
      {mono(`${draft.currency} ${fixedMoney(draft.total,draft.scale)}`)}
     </h3>
     <p>{mono(draft.period)} · {!approved&&<>{draftStateLabel(l,draft.submission_state)} · </>}<span>{draftStateLabel(l,draft.review?.state??"none")}</span></p>
     <p><a href={detailHref(draft.draft,new URLSearchParams({lang:l,customer:draft.customer_id,period:draft.period}))}>{t(l,"View customer invoice","고객 청구서 보기","عرض فاتورة العميل")}</a></p>
    <DraftActions key={draft.snapshot} locale={l} binding={binding} onDirty={setEditing}/>
    <DraftFeedback locale={l} loading={state.context.loading} error={state.context.error}/>
    <details className="draft-reference"><summary>{t(l,"Document references","문서 식별 정보","مراجع المستند")}</summary><dl>
     <dt>{t(l,"Draft ID","초안 ID","معرّف المسودة")}</dt><dd>{mono(draft.draft)}</dd>
     <dt>{t(l,"Customer ID","고객 ID","معرّف العميل")}</dt><dd>{mono(draft.customer_id)}</dd>
     <dt>{t(l,"Billing period","과금 기간","فترة الفوترة")}</dt><dd>{mono(draft.period)}</dd>
     <dt>{t(l,"Total","총액","الإجمالي")}</dt><dd>{mono(`${draft.currency} ${fixedMoney(draft.total,draft.scale)}`)}</dd>
     <dt>{t(l,"Submission","제출 상태","حالة الإرسال")}</dt><dd>{draftStateLabel(l,draft.submission_state)}</dd>
     <dt>{t(l,"Latest review","마지막 검토","آخر مراجعة")}</dt><dd>{draftStateLabel(l,draft.review?.state??"none")}</dd>
     <dt>{t(l,"Submitter ID","제출자 ID","معرّف المرسِل")}</dt><dd>{mono(draft.submitter)}</dd>
     {draft.review&&<><dt>{t(l,"Reviewer ID","검토자 ID","معرّف المراجع")}</dt><dd>{mono(draft.review.actor)}</dd></>}
    </dl></details>
    <h4>{t(l,"Draft lines","초안 항목","بنود المسودة")}</h4><div className="table-wrap" tabIndex={0} role="region" aria-label={t(l,"Draft lines","초안 항목","بنود المسودة")}><table className="data-table row-list"><colgroup><col /><col className="col-amount" /><col className="col-state" /></colgroup><thead><tr><th>{t(l,"Description","항목 설명","الوصف")}</th><th className="cell-num">{t(l,"Amount","금액","المبلغ")}</th><th>{t(l,"Tax line","세금 항목","بند ضريبي")}</th></tr></thead><tbody>{draft.lines.map(line=><tr key={line.index}><th scope="row">{line.text}</th><td className="cell-num" data-label={t(l,"Amount","금액","المبلغ")}>{mono(`${draft.currency} ${fixedMoney(line.amount,draft.scale)}`)}</td><td data-label={t(l,"Tax line","세금 항목","بند ضريبي")}>{line.tax?t(l,"Yes","예","نعم"):t(l,"No","아니요","لا")}</td></tr>)}</tbody></table></div>
    <nav aria-label={t(l,"Line pages","항목 페이지","صفحات البنود")}><Button blocked={lines.length<2} onClick={()=>linePage(lines[lines.length-2],true)} reasonId="b09-drafts-3-reason">{t(l,"Previous","이전","السابق")}</Button>{(lines.length<2) && <span id="b09-drafts-3-reason" className="visually-hidden">{lc.atFirst(l)}</span>}<span>{t(l,"Total lines","전체 항목","إجمالي البنود")}: {mono(draft.count)}</span><Button blocked={!draft.next} onClick={()=>linePage(draft.next)} reasonId="b09-drafts-4-reason">{t(l,"Next","다음","التالي")}</Button>{(!draft.next) && <span id="b09-drafts-4-reason" className="visually-hidden">{lc.noNext(l)}</span>}</nav>
    <DraftEvidence locale={l} draft={draft}/>
    </>}
   </section>
  </div>
 </section>;
}
