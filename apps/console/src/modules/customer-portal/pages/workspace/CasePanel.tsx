import {Button} from "../../../../shared/controls/Button";
import {DataTable} from "../../../../shared/table/DataTable";
import {moneyText} from "../../../calculation/pages/billing-runs/runs-model";
import {useEffect, useRef, useState} from "react";
import type {Session} from "../../../../service/api";
import type {Locale} from "../../../../shared/types";
import "./case-panel.css";

type Row = {Received:string;ID:string; Document:string; Period:string; Contract:string; Recipient:string; Number:string; Draft?:string; Currency:string; Total:string; Topic:string; Kind:string; Reply:string};
type Page = {expires_ms?:number;operator:boolean; canAnswer:boolean; rows:Row[]};
type Command = Pick<Row,"ID"|"Document"> & Partial<Pick<Row,"Kind"|"Topic"|"Reply">>;

export function CasePanel({session,locale,token,issued}:{session:Session;locale:Locale;token?:string;issued?:boolean}){
  const t=(ko:string,en:string,ar:string)=>locale==="ko"?ko:locale==="ar"?ar:en;
  const topics:Record<string,string>={
    amount:t("청구 금액","Amount","المبلغ"),quantity:t("사용량","Usage","الاستخدام"),
    rate:t("계약 요율","Contract rate","التعرفة التعاقدية"),credit:t("할인·크레딧","Discount or credit","الخصم أو الرصيد الدائن"),
    tax:t("세금","Tax","الضريبة"),delivery:t("청구서 수신","Delivery","التسليم"),other:t("기타","Other","أخرى")
  };
  const inquiry=t("문의","Inquiry","استفسار"), correction=t("정정 요청","Correction request","طلب تصحيح");
  const reviewed=t("검토 완료 · 금액 변경 없음","Reviewed · no change","تمت المراجعة دون تعديل");
  const reviewing=t("정정 검토 중","Under review for correction","قيد مراجعة التصحيح");
  const [read,setRead]=useState<{session:Session;page:Page}>();
  const [status,setStatus]=useState<"loading"|"error"|"ready">("loading");
  const [topic,setTopic]=useState("amount");
  const [kind,setKind]=useState("inquiry");
  const expiry=useRef<number | undefined>(undefined);
  const controller=useRef<AbortController | undefined>(undefined);
  const pending=useRef<Command | undefined>(undefined);
  const page=read?.session===session?read.page:undefined;
  const busy=status==="loading";
  async function call(command?:Command){
    controller.current?.abort();
    const start=performance.now();
    const request=new AbortController();
    controller.current=request;
    setStatus("loading");
    try{
      const response=await fetch("/api/v1/portal/cases",{
        method:command?"POST":"GET",headers:{"X-HB-Client":"console","X-CSRF-Token":session.csrf,"Content-Type":"application/json"},
        credentials:"same-origin",cache:"no-store",redirect:"error",signal:request.signal,body:command?JSON.stringify(command):undefined,
      });
      if(!response.ok) throw Error();
      const result:Page=await response.json();
      if(result.operator!==(token===undefined)||!Array.isArray(result.rows)) throw Error();
      if(request.signal.aborted)return;
      const remaining=Math.min(60000,result.expires_ms??60000)-(performance.now()-start);
      if(!(remaining>0))throw Error();
      window.clearTimeout(expiry.current);
      expiry.current=window.setTimeout(()=>{setRead(undefined);if(!document.hidden)void call();},remaining);
      if(command || result.rows.some(r=>r.ID===pending.current?.ID)) pending.current=undefined;
      setRead({session,page:token ? {...result, rows:result.rows.filter(r=>r.Document===token)} : result});
      setStatus("ready");
    }catch{
      if(!request.signal.aborted){setRead(undefined);setStatus("error");}
    }
  }
  useEffect(()=>{
    pending.current=undefined;
    void call();
    const hide=()=>{controller.current?.abort();window.clearTimeout(expiry.current);setRead(undefined);};
    const resume=()=>{hide();if(!document.hidden)void call();};
    window.addEventListener("pagehide",hide);
    window.addEventListener("pageshow",resume);
    document.addEventListener("visibilitychange",resume);
    return ()=>{
      controller.current?.abort();
      window.clearTimeout(expiry.current);
      window.removeEventListener("pagehide",hide);
      window.removeEventListener("pageshow",resume);
      document.removeEventListener("visibilitychange",resume);
    };
  },[session,token]);
  const rows=page?.rows.slice().reverse().sort((a,b)=>Number(!!a.Reply)-Number(!!b.Reply))??[];
  const requestLabel=(r:Row)=><>{r.Kind==="dispute"?correction:inquiry} · {topics[r.Topic]}<small><bdi>#{r.ID.slice(0,8)}</bdi></small></>;
  const stateLabel=(r:Row)=>r.Reply==="reviewed"?reviewed:r.Reply==="correction_review"?reviewing:t("접수됨","Received","تم الاستلام");
  const actions=(row:Row)=><div className="hb-case-actions">
        {row.Contract&&<a href={row.Draft?"#/invoices/"+encodeURIComponent(row.Draft)+"?lang="+locale:"#/billing-runs/"+row.Period+"?lang="+locale+"&row="+encodeURIComponent(row.Contract)}>{row.Draft?t("발행 문서","Issued document","المستند الصادر"):t("월별 청구 검토","Review bill run","مراجعة الفوترة")}</a>}
        {row.Draft&&<a href={"#/invoices?lang="+locale+"&period="+row.Period+"&view=corrections"}>{t("월별 정정 내역","Monthly corrections","تصحيحات الشهر")}</a>}
        {page?.canAnswer&&!row.Reply&&<form onSubmit={e=>{
          e.preventDefault();
          void call({Document:row.Document,ID:row.ID,Reply:String(new FormData(e.currentTarget).get("reply"))});
        }}>
          <select name="reply" required defaultValue="" aria-label={t("고객 답변","Customer reply","الرد على العميل")}>
            <option value="" disabled>{t("답변 선택","Select response","اختر الرد")}</option>
            <option value="reviewed">{reviewed}</option>
            {row.Number&&<option value="correction_review">{reviewing}</option>}
          </select>
          <Button type="submit" variant="primary" blocked={busy}>{t("답변 보내기","Send reply","إرسال الرد")}</Button>
        </form>}
      </div>;
  return <section className="hb-cases" aria-busy={busy}>
    <header>
      <h2>{token?t("이 문서에 문의하기","Ask about this document","استفسر عن هذا المستند"):t("접수된 고객 문의","Customer inquiries","استفسارات العملاء")}</h2>
      <Button blocked={busy} type="button" onClick={()=>void call()}>{t("새로고침","Refresh","تحديث")}</Button>
    </header>
    {status==="error"&&<p role="alert">{t("문서와 접근 권한을 다시 확인하세요.","Check the current document and your access.","تحقق من المستند الحالي وصلاحياتك.")}</p>}
    {page&&token&&<form onSubmit={e=>{
      e.preventDefault();
      if(busy)return;
      if(!pending.current||pending.current.Kind!==kind||pending.current.Topic!==topic)
        pending.current={Document:token,ID:crypto.randomUUID(),Kind:kind,Topic:topic};
      void call(pending.current);
    }}>
      {issued&&<label>{t("요청 유형","Request","الطلب")}<select value={kind} onChange={e=>setKind(e.target.value)}><option value="inquiry">{inquiry}</option><option value="dispute">{correction}</option></select></label>}
      <label>{t("검토 항목","Review item","بند المراجعة")}<select value={topic} onChange={e=>setTopic(e.target.value)}>{Object.entries(topics).filter(([k])=>issued||!["tax","delivery"].includes(k)).map(([k,v])=><option value={k} key={k}>{v}</option>)}</select></label>
      <Button variant="primary" blocked={busy} type="submit">{kind==="dispute"?t("정정 요청 보내기","Request correction","إرسال طلب التصحيح"):t("문의 보내기","Send inquiry","إرسال الاستفسار")}</Button>
    </form>}
    {kind==="dispute"&&<p>{t("담당자 검토와 승인 전에는 발행 금액이 바뀌지 않습니다.","The invoice stays unchanged until review and approval.","لا تتغير الفاتورة قبل المراجعة والموافقة.")}</p>}
    {page?.operator&&!rows.length&&<p>{t("조회 가능한 문서에 접수된 문의가 없습니다.","No inquiries for the documents you can access.","لا توجد استفسارات للمستندات المتاحة لك.")}</p>}
    {page?.operator && rows.length>0 && <DataTable<Row> id="case-queue" l={locale} rows={rows} rowKey={r=>r.Document+r.ID}
      label={t("고객 요청","Customer requests","طلبات العملاء")}
      columns={[
        {key:"customer",header:t("고객","Customer","العميل"),cell:(r:Row)=><strong>{r.Recipient}</strong>},
        {key:"document",header:t("청구 문서","Document","المستند"),cell:(r:Row)=><><bdi>{r.Number||r.Period}</bdi><small><bdi dir="ltr">{moneyText(r.Total,r.Currency,false)}</bdi></small></>},
        {key:"kind",header:t("문의 유형","Request type","نوع الطلب"),cell:requestLabel},
        {key:"state",header:t("처리 상태","Status","الحالة"),cell:stateLabel},
        {key:"date",header:t("접수 시각 (UTC)","Received (UTC)","وقت الاستلام (UTC)"),cell:(r:Row)=><bdi dir="ltr">{r.Received||"—"}</bdi>},
        {key:"next",header:t("다음 작업","Next action","الإجراء التالي"),col:"case-action-col",cell:actions},
      ].map(c=>({...c,label:c.header}))}/>}
    {token&&<ul aria-live="polite">{rows.map(row=><li key={row.ID}>
      <div>{requestLabel(row)}</div><strong>{stateLabel(row)}</strong>
    </li>)}</ul>}
  </section>;
}
