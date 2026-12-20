import { type ReactNode, useEffect, useMemo, useState } from "react";
import { useService } from "../../../../service/context";
import type { Locale } from "../../../../shared/types";
import { draftReadClient } from "../../../issuance/pages/approval-inbox/drafts/client";
import { useDrafts } from "../../../issuance/pages/approval-inbox/drafts/use-drafts";
import { DraftActions } from "../../../issuance/pages/approval-inbox/drafts/Actions";
import { DraftFeedback, draftStateLabel } from "../../../issuance/pages/approval-inbox/drafts/display";
import { DraftOutcomes } from "../../../issuance/pages/approval-inbox/drafts/Outcomes";
import { loadDocuments, type Summary } from "../../../issuance/pages/invoices/api";
import { DetailPage } from "../../../issuance/pages/invoices/Detail";
import { listHref } from "../../../issuance/pages/invoices/model";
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
  row: Row; run: Run; blocker: ReactNode; title: string; onChanged: (text:string)=>void;
};
const idle = () => {};

function Approval({l,doc,onDirty,exact,expanded}:{expanded:boolean;exact:boolean;l:Locale;doc:Summary;onDirty:(d:boolean)=>void}) {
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
        <DraftActions key={draft.snapshot} locale={l} binding={binding} onDirty={setEditing}/>
      </> : <p role="alert">{l==="ko"?"문서가 변경됐습니다. 다시 조회하세요.":l==="ar"?"تغيّر المستند. أعد التحميل.":"The document changed. Reload to continue."}</p>)}
    </div>
  </details>;
}

export function BillingWorkspace({l,api,reader,names,viewer,query,exact,onDirty,row,run,title,onChanged,blocker}:Props) {
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const session=useService()?.session;
  const client=useMemo(()=>session?draftReadClient(session):null,[session]);
  const [tab,setTab]=useState(0);
  const [preview,setPreview]=useState(false);
  const [busy,setBusy]=useState(false);
  const [recordEditing,setRecordEditing]=useState(false);
  const willDiscard = busy || recordEditing;
  const [documents,setDocuments]=useState<{client:typeof client; rows:Summary[]|null}>();
  const {period}=run;
  const next=nextAction(row,run.status==="closed");
  const hasAction=next.kind!=="none";
  const closing=next.kind==="record_approval";
  const recordLabel=t("마감에 승인 기록","Record approval for closing","تسجيل الاعتماد للإقفال");

  useEffect(()=>{document.getElementById("mw-focus")?.focus();},[]);
  const lang=query.get("lang")??l;
  const labels=[t("요금 검토","Review charges","مراجعة الرسوم"),t("검토 및 승인","Review and approve","المراجعة والاعتماد"),t("청구서 및 발행","Invoice and issue","الفاتورة والإصدار"),t("처리 근거","Evidence","الأدلة")];
  const ctx={l,api,run,lang,exact,onChanged,query};
  useEffect(()=>{onDirty(willDiscard||preview);return ()=>onDirty(false);},[willDiscard,preview,onDirty]);
  useEffect(()=>{
    if(!client||tab===0||tab===3)return;
    let active=true;
    loadDocuments(client).then(d=>{if(active)setDocuments({client,rows:d.rows});},()=>{if(active)setDocuments({client,rows:null});});
    return ()=>{active=false;};
  },[client,tab]);
  const rows=documents?.client===client?documents.rows:undefined;
  const doc=rows&&matchingDocument(period,row,rows);
  const switchTo=(n:number)=>{
    if(n===tab||willDiscard&&!window.confirm(t("입력한 내용을 버리고 이동할까요?","Discard unsaved input?","تجاهل المدخلات غير المحفوظة؟")))return;
    setDocuments(undefined);setBusy(false);setRecordEditing(false);setTab(n);
  };
  return <section className="mw-selected" aria-label={title} onChangeCapture={e=>{
    const field = e.target;
    if (field instanceof HTMLTextAreaElement && field.closest('[data-command="closing.item_complete"]')) {
      setRecordEditing(field.value.length > 0);
    }
  }}>
    <header><h3 tabIndex={-1} id="mw-focus">{title}</h3>
      <span className="mw-state">{t("요금 상태","Charge status","حالة الرسوم")} <RowBadge l={l} status={row.status}/></span><MoneyLines l={l} money={row.charge} exact={exact}/>
    </header>
    {hasAction && tab!==1 && tab!==3 && <div className="mw-next">
      <strong>{c.nextStep(l)}</strong>
      <span>{blocker}</span>
      <button type="button" onClick={()=>switchTo(1)}>{closing?recordLabel:labels[1]} {l==="ar"?"←":"→"}</button>
    </div>}
    <nav className="mw-steps" aria-label={t("청구 작업","Billing tasks","مهام الفوترة")}>
      {labels.map((label,i)=><button type="button" key={i} aria-pressed={tab===i} onClick={()=>switchTo(i)}>{label}</button>)}
    </nav>
    <div hidden={tab!==0} onChangeCapture={e=>{if((e.target as Element).closest(".charge-review"))setPreview(true);}}><ChargeExplanation l={l} reader={reader} period={period} contract={row.contract} exact={exact} lang={lang}/></div>
    {tab===3&&<CustomerDetail ctx={ctx} row={row} title={title}/>}
    {tab===1&&hasAction&&<NextStep act={{l,api,cycle:run.cycle,lang,onChanged}} row={row} closed={run.status==="closed"}/>}
    {(tab===1||tab===2)&&(!client || rows===null ? <p role="alert">{t("청구서 조회 권한 또는 연결을 확인하세요.","Check invoice access or connection.","تحقق من صلاحية الوصول أو الاتصال.")}</p> :
      !rows ? <p role="status">{t("청구서 조회 중…","Loading invoice…","جارٍ تحميل الفاتورة…")}</p> :
      !doc ? <p>{t("자동으로 연결할 수 있는 단일 청구서가 없습니다.","No single matching invoice is available.","لا توجد فاتورة واحدة مطابقة.")} <a href={listHref(query,{period,customer:row.customer})}>{t("해당 월 청구서 확인","Check this month’s invoices","عرض فواتير الشهر")}</a></p> :
      tab===1?<Approval expanded={!hasAction} exact={exact} l={l} doc={doc} onDirty={setBusy}/>:
      <div className="i01-screen" onChangeCapture={()=>setBusy(true)}>
        <DetailPage key={doc.draft} expected={doc} l={l} client={client} reader={reader} api={api} id={doc.draft} query={query} names={names} user={viewer} onPhase={idle}/>
      </div>)}
  </section>;
}
