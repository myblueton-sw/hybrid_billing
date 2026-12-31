import { useEffect, useState } from "react";
import { Button } from "../../../../shared/controls/Button";
import type { Locale } from "../../../../shared/types";
import { load, query, type Data, type ApprovalRecord } from "../../../issuance/pages/approval-inbox/api";
import { useDecision } from "../../../issuance/pages/approval-inbox/use-decision";
import DecisionPanel from "../../../issuance/pages/approval-inbox/DecisionPanel";
import { useDocuments } from "../../../issuance/pages/approval-inbox/documents/use-documents";
import DocumentPanel from "../../../issuance/pages/approval-inbox/documents/Panel";
import { Attempts } from "../../../issuance/pages/approval-inbox/documents/Review";
import ResultScreen from "../../../issuance/pages/approval-inbox/results/Screen";
import { CreateDraft } from "../../../issuance/pages/approval-inbox/drafts/Create";
import { useDrafts } from "../../../issuance/pages/approval-inbox/drafts/use-drafts";
import { Amount } from "./RunParts";
import type { Row } from "./runs-api";
import "../../../issuance/pages/approval-inbox/screen.css";

type Props = {openInvoice?:()=>void;setup?:(terms:boolean)=>void;l:Locale; row:Row; period:string; mode:"charge"|"erp"|"final"; onDirty:(dirty:boolean)=>void; reload:()=>void};
type Match = {data:Data; record:ApprovalRecord};
const idle = ()=>{};

async function findApproval(row:Row,period:string,final:boolean,signal:AbortSignal) {
  const request=row.candidates[0]?.approval;
  if (!request || row.candidates.length!==1) return;
  const found:Match[]=[];
  { const view="history";
    const params=new URLSearchParams({"approval-origin":"live","approval-kind":final?"final_erp_amount":"billing_result","approval-q":final?"":request});
    const q=query(params,view);
    const seen=new Set<string>();
    for(;;){
      const result=await load(q,signal);
      if(result.kind!=="loaded") throw Error();
      const data=result.data;
      for(const record of data.records){
        if(record.origin==="live" && record.target.customer===row.customer && record.target.period===period &&
          (final ? record.charge_request===request : record.id===request) &&
          (record.status==="pending" || record.status==="approved")) found.push({record,data});
      }
      if(!data.next_cursor)break;
      if(seen.has(data.next_cursor))throw Error();
      seen.add(data.next_cursor);
      q.set("cursor",data.next_cursor);
      q.set("snapshot",data.snapshot);
      q.set("permission_revision",data.permission_revision);
    }
  }
  return found.length===1?found[0]:undefined;
}

export function MonthlyApproval(props:Props) {
  const {row,period,mode,l}=props;
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const [read,setRead]=useState<Match|"error"|"empty">();
  const [turn,refresh]=useState(0);
  useEffect(()=>{
    const c=new AbortController();
    findApproval(row,period,mode==="final" && !row.candidates[0]?.selfIssue,c.signal).then(m=>{if(!c.signal.aborted)setRead(m??"empty");},()=>{if(!c.signal.aborted)setRead("error");});
    return ()=>c.abort();
  },[row,period,mode,turn]);
  if(!read)return <p role="status">{t("승인 요청 조회 중…","Checking approvals…","جارٍ التحقق من الاعتمادات…")}</p>;
  if(typeof read==="string")return <div><p role="status">{read==="error"?t("승인 조회 권한과 연결을 확인하세요.","Check approval access and connection.","تحقق من الاتصال والصلاحية."):mode==="final"?t("계약의 발행 방식과 승인 상태를 확인하세요.","Check the contract issuance method and approval status.","تحقق من طريقة الإصدار وحالة الاعتماد."):t("선택한 요금과 일치하는 승인 요청을 확인하세요.","Check the approval request for this charge.","تحقق من طلب اعتماد الرسوم.")}</p>
    <Button onClick={()=>{setRead(undefined);refresh(v=>v+1);}}>{t("다시 조회","Refresh","تحديث")}</Button></div>;
  return <BoundApproval {...props} {...read}/>;
}

function BoundApproval({openInvoice,setup,l,row,period,mode,reload,onDirty,record,data}:Props&Match){
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const scope=JSON.stringify([record.id,record.evidence.revision,data.snapshot,data.permission_revision]);
  const decision=useDecision(data,record,scope,false,reload);
  const documents=useDocuments(data,mode==="erp"?record:undefined,scope,false);
  const drafts=useDrafts();
  const [editing,setEditing]=useState(false);
  const [resultEditing,setResultEditing]=useState(false);
  const approved=record.status==="approved";
  const digest=record.evidence.revision;
  const final=mode==="final"&&approved;
  const ds=documents.state;
  const pending=decision.state.entries[record.id]?.phase;
  const dirty=editing||resultEditing||!!decision.state.action||pending==="unknown"||pending==="pending"||
    !!ds.draft||!!ds.review||!!documents.rationale||documents.unresolved||drafts.unresolved;
  useEffect(()=>{onDirty(dirty);return ()=>onDirty(false);},[dirty,onDirty]);
  useEffect(()=>{if(final&&digest)void drafts.store?.final(record.id,digest);},[drafts.store,final,record.id,digest]);
  useEffect(()=>{if(documents.enabled)void documents.store?.loadHistory("preparations");},[documents.enabled,documents.store]);
  const preps=ds.preparations.value?.rows.flatMap(r=>"preparation" in r && r.recorded_receipt?[r.preparation]:[])??[];
  const entries=ds.entries.filter(e=>e.scope.request===record.id);
  const amount=record.amounts[0];
  return <section className="mw-approval">
    <div className="mw-document">
      <strong>{mode==="final" && !row.candidates[0]?.selfIssue?t("ERP 최종 승인액","ERP final amount","المبلغ النهائي"):t("조정 전 요금","Original charge","الرسوم قبل التسوية")}</strong>
      {amount?.candidate && <Amount amount={amount.candidate} currency={amount.currency} exact={false}/>}
      <details className="audit-fold"><summary>{t("요청 번호","Request ID","رقم الطلب")}</summary><bdi>{record.id}</bdi></details>
    </div>
    {!approved&&<DecisionPanel locale={l} record={record} binding={decision} surface="desktop" refresh={reload}/>}
    {mode==="erp"&&approved&&<>
      <DocumentPanel locale={l} binding={documents} surface="desktop"/>
      <Attempts locale={l} binding={{...documents,state:{...ds,entries}}}/>
      {preps.length>0&&<ResultScreen key={JSON.stringify(preps)} scope={{customer:row.customer,period,preparations:preps}} locale={l} onDirty={setResultEditing} onState={idle}/>}
    </>}
    {final&&digest&&<CreateDraft contract={row.contract} setup={setup} locale={l} binding={drafts} request={record.id} digest={digest} onDirty={setEditing} onOpen={openInvoice??reload} onCreated={openInvoice}/>}
  </section>;
}
