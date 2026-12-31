import {Button, RefreshButton} from "../../../../shared/controls/Button";
import {DataTable} from "../../../../shared/table/DataTable";
import {moneyText} from "../../../calculation/pages/billing-runs/runs-model";
import {useEffect, useRef, useState} from "react";
import type {Session} from "../../../../service/api";
import type {Locale} from "../../../../shared/types";
import "./case-panel.css";

type Row = {Reference?:string;Reissued?:string;Customer?:string;Received:string;ID:string; Document:string; Period:string; Contract:string; Recipient:string; Number:string; Draft?:string; Currency:string; Total:string; Topic:string; Kind:string; Reply:string};
type Page = {version?:string;tenant?:string;expires_ms?:number;operator:boolean; canAnswer:boolean; rows:Row[]};
type Command = Pick<Row,"ID"|"Document"> & Partial<Pick<Row,"Kind"|"Topic"|"Reply">>;

export function CasePanel({session,locale,demoQueue,token,issued,scope,archived,replacement,onReissued,onCompleted}:{archived?:boolean;replacement?:boolean;demoQueue?:boolean;onCompleted?:(number:string,token:string)=>void;onReissued?:(number:string)=>void;scope?:{customer:string;period:string};session:Session;locale:Locale;token?:string;issued?:boolean}){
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
  const [status,setStatus]=useState<"loading"|"error"|"replyFailed"|"ready">("loading");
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
        method:command?"POST":"GET",headers:{...(page?.version&&command?{"If-Match":page.version}:{}),"X-HB-Client":"console","X-CSRF-Token":session.csrf,"Content-Type":"application/json"},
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
      if(scope && (!scope.customer || !scope.period || !result.operator || result.rows.some(r=>!r.Customer))) throw Error();
      const rows=scope ? result.rows.filter(r=>r.Customer===scope.customer && r.Period===scope.period)
        : token ? result.rows.filter(r=>r.Document===token) : result.rows;
      const replacement=rows.find(row=>row.Reissued)?.Reissued;
      if(token&&replacement)onCompleted?.(replacement,token);
      setRead({session,page:{...result,rows}});
      setStatus("ready");
    }catch{
      if(!request.signal.aborted){setRead(undefined);setStatus(demoQueue&&command?.Reply?"replyFailed":"error");}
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
  },[session,token,scope?.customer,scope?.period]);
  const [query,setQuery]=useState("");
  const [state,setState]=useState("");
  const [category,setCategory]=useState("");
  const queue=page?.operator && !scope;
  const match=query.trim().toLowerCase();
  const rows=page?.rows.filter(r=>!queue || (
    (!category || r.Topic===category) && (!state || (r.Reply||"received")===state) &&
    (!match || [r.Recipient,r.Customer,r.Period,r.Number,r.ID].some(value=>value?.toLowerCase().includes(match)))
  )).slice().reverse().sort((a,b)=>Number(!!a.Reply)-Number(!!b.Reply))??[];
  const duplicate = !!page?.version && !!token && rows.some(r => r.Kind===kind && r.Topic===topic && r.Reply!=="reviewed");
  const requestLabel=(r:Row)=><span className="case-request">{r.Kind==="dispute"?correction:inquiry} · {topics[r.Topic]}<small><bdi>#{r.ID.slice(0,8)}</bdi></small></span>;
  const [copied,setCopied]=useState("");
  const [manual,setManual]=useState("");
  const copyReference=async(ref:string)=>{
    setManual("");
    setCopied("");
    try{
      await navigator.clipboard.writeText(ref);
      setCopied(ref);
    }catch{setManual(ref);}
  };
  const stateLabel=(r:Row)=>r.Reply==="reissued"?<span className="case-completed">{t("정정 완료","Correction complete","اكتمل التصحيح")}</span>:r.Reply==="reviewed"?reviewed:r.Reply==="correction_review"?reviewing:t("접수됨","Received","تم الاستلام");
  const actions=(row:Row)=><div className="hb-case-actions">
        {row.Reference&&page?.canAnswer&&<>
          <Button onClick={()=>void copyReference(row.Reference!)}>{copied===row.Reference?t("정정 근거 복사됨","Reference copied","تم نسخ المرجع"):t("정정 근거 복사","Copy correction reference","نسخ مرجع التصحيح")}</Button>
          {manual===row.Reference&&<input aria-label={t("정정 근거","Correction reference","مرجع التصحيح")} dir="ltr" readOnly value={row.Reference} onFocus={e=>e.target.select()}/>}
        </>}
        {page?.tenant && row.Customer && row.Number && <a href={"#/invoices?lang="+locale+"&portfolio=msp&cycle-month="+encodeURIComponent(row.Period)+"&unit="+encodeURIComponent(row.Customer)+"&q="+encodeURIComponent(row.Reissued||row.Number)}>{t("청구서 보기","View invoice","عرض الفاتورة")}</a>}
        {row.Contract&&<a href={row.Draft?"#/invoices/"+encodeURIComponent(row.Draft)+"?lang="+locale:"#/billing-runs/"+row.Period+"?lang="+locale+"&row="+encodeURIComponent(row.Contract)}>{row.Draft?t("발행 문서","Issued document","المستند الصادر"):t("월별 청구 검토","Review bill run","مراجعة الفوترة")}</a>}
        {row.Draft&&<a href={"#/invoices?lang="+locale+"&period="+row.Period+"&view=corrections"}>{t("월별 정정 내역","Monthly corrections","تصحيحات الشهر")}</a>}
        {page?.canAnswer&&!row.Reply&&<form onSubmit={e=>{
          e.preventDefault();
          void call({Document:row.Document,ID:row.ID,Reply:String(new FormData(e.currentTarget).get("reply"))});
        }}>
          <select name="reply" required defaultValue="" aria-label={t("고객 답변","Customer reply","الرد على العميل")}>
            <option value="" disabled>{t("답변 선택","Select response","اختر الرد")}</option>
            <option value="reviewed">{reviewed}</option>
            {row.Number&&(!page?.version||row.Kind==="dispute")&&<option value="correction_review">{reviewing}</option>}
          </select>
          <Button type="submit" variant="primary" blocked={busy}>{t("답변 보내기","Send reply","إرسال الرد")}</Button>
        </form>}
      </div>;
  return <section className="hb-cases" aria-busy={busy}>
    <header>
      <h2 tabIndex={-1}>{archived?t("이전 청구서 문의 내역","Previous invoice requests","طلبات الفاتورة السابقة"):token?t("이 문서에 문의하기","Ask about this document","استفسر عن هذا المستند"):t("접수된 고객 문의","Customer inquiries","استفسارات العملاء")}{scope && <bdi dir="ltr">{scope.period}</bdi>}</h2>
      <RefreshButton blocked={busy} busy={busy} type="button" onClick={()=>void call()}>{t("새로 고침","Refresh","تحديث")}</RefreshButton>
    </header>
    {page?.tenant&&<p><bdi>{page.tenant.split("/").at(-1)}</bdi> · <a href={"#/invoices?lang="+locale+"&portfolio=msp&cycle-month="+encodeURIComponent(new URLSearchParams(location.hash.split("?")[1]).get("returnMonth")??"2026-02")}>{t("청구서로 돌아가기","Back to invoices","العودة إلى الفواتير")}</a></p>}
    {status==="replyFailed"&&<p role="alert">{t("답변 전송 여부를 확인할 수 없습니다. 새로 고침으로 문의 상태를 확인한 뒤 다시 시도하세요.","We couldn’t confirm whether your reply was sent. Refresh and check the inquiry before trying again.","تعذر تأكيد إرسال الرد. حدّث الصفحة وتحقق من الاستفسار قبل إعادة المحاولة.")}</p>}
    {status==="error"&&<p role="alert">{demoQueue?t("데모 문의 목록을 불러오지 못했습니다. 고객 포털 공개 설정과 조회 권한을 확인한 뒤 새로 고침을 누르세요.","Unable to load demo inquiries. Check portal publication settings and read access, then select Refresh.","تعذّر تحميل الاستفسارات التجريبية. تحقّق من إعدادات نشر البوابة وصلاحية القراءة ثم اختر تحديث."):t("문서와 접근 권한을 다시 확인하세요.","Check the current document and your access.","تحقق من المستند الحالي وصلاحياتك.")}</p>}
    {page&&token&&!archived&&<form onSubmit={e=>{
      e.preventDefault();
      if(busy||duplicate)return;
      if(!pending.current||pending.current.Kind!==kind||pending.current.Topic!==topic)
        pending.current={Document:token,ID:crypto.randomUUID(),Kind:kind,Topic:topic};
      void call(pending.current);
    }}>
      {issued&&!replacement&&<label>{t("요청 유형","Request","الطلب")}<select value={kind} onChange={e=>setKind(e.target.value)}><option value="inquiry">{inquiry}</option><option value="dispute">{correction}</option></select></label>}
      <label>{t("검토 항목","Review item","بند المراجعة")}<select value={topic} onChange={e=>setTopic(e.target.value)}>{Object.entries(topics).filter(([k])=>issued||!["tax","delivery"].includes(k)).map(([k,v])=><option value={k} key={k}>{v}</option>)}</select></label>
      <Button variant="primary" blocked={busy||duplicate} type="submit">{kind==="dispute"?t("정정 요청 보내기","Request correction","إرسال طلب التصحيح"):t("문의 보내기","Send inquiry","إرسال الاستفسار")}</Button>
    </form>}
    {duplicate&&!archived&&<p role="status">{t("접수된 요청입니다. 아래에서 처리 상태를 확인하세요.","This request is already on file. Check its status below.","تم استلام هذا الطلب من قبل. تحقّق من حالته أدناه.")}</p>}
    {!archived&&kind==="dispute"&&<p>{t("담당자 검토와 승인 전에는 발행 금액이 바뀌지 않습니다.","The invoice stays unchanged until review and approval.","لا تتغير الفاتورة قبل المراجعة والموافقة.")}</p>}
    {queue && page && page.rows.length>0 && <div className="case-filters">
      <label>{t("고객 또는 청구서","Customer or invoice","العميل أو الفاتورة")}<input type="search" value={query} onChange={e=>setQuery(e.target.value)}/></label>
      <label>{t("문의 항목","Topic","الموضوع")}<select value={category} onChange={e=>setCategory(e.target.value)}>
        <option value="">{t("전체","All","الكل")}</option>
        {Object.keys(topics).filter(key=>page.rows.some(row=>row.Topic===key)).map(key=><option key={key} value={key}>{topics[key]}</option>)}
      </select></label>
      <label>{t("처리 상태","Status","الحالة")}<select value={state} onChange={e=>setState(e.target.value)}>
        <option value="">{t("전체","All","الكل")}</option>
        <option value="received">{t("접수됨","Received","تم الاستلام")}</option>
        <option value="reviewed">{reviewed}</option>
        {(!demoQueue||page.rows.some(r=>r.Kind==="dispute")) && <><option value="correction_review">{reviewing}</option><option value="reissued">{t("정정 완료","Correction complete","اكتمل التصحيح")}</option></>}
      </select></label>
      <Button onClick={()=>{setQuery("");setState("");setCategory("")}}>{t("초기화","Reset","إعادة ضبط")}</Button>
      <span role="status">{rows.length} / {page.rows.length}</span>
    </div>}
    {queue&&page&&page.rows.length>0&&!rows.length&&<p>{t("조건에 맞는 문의가 없습니다. 필터를 초기화하세요.","No matching inquiries. Reset the filters.","لا توجد استفسارات مطابقة. أعد ضبط عوامل التصفية.")}</p>}
    {page?.operator&&scope&&!rows.length&&<p>{t("선택한 청구 월에 해당하는 고객 문의가 없습니다.","No inquiries for this customer’s selected billing month.","لا توجد استفسارات لهذا العميل في شهر الفوترة المحدد.")}</p>}
    {page?.operator&&!scope&&!page.rows.length&&<p>{t("조회 가능한 문서에 접수된 문의가 없습니다.","No inquiries for the documents you can access.","لا توجد استفسارات للمستندات المتاحة لك.")}</p>}
    {page?.operator && rows.length>0 && <DataTable<Row> id="case-queue" l={locale} rows={rows} rowKey={r=>r.Document+r.ID}
      label={t("고객 요청","Customer requests","طلبات العملاء")}
      columns={[
        {key:"customer",header:t("고객","Customer","العميل"),cell:(r:Row)=><strong>{r.Recipient}</strong>},
        {key:"document",header:t("청구 문서","Document","المستند"),cell:(r:Row)=><span className="case-document"><bdi>{r.Number||r.Period}</bdi><small><bdi dir="ltr">{moneyText(r.Total,r.Currency,false)}</bdi></small></span>},
        {key:"kind",header:t("문의 유형","Request type","نوع الطلب"),cell:requestLabel},
        {key:"state",header:t("처리 상태","Status","الحالة"),cell:stateLabel},
        {key:"date",header:t("접수 시각 (UTC)","Received (UTC)","وقت الاستلام (UTC)"),cell:(r:Row)=><bdi dir="ltr">{r.Received||"—"}</bdi>},
        {key:"next",header:t("다음 작업","Next action","الإجراء التالي"),col:"case-action-col",cell:actions},
      ].filter(c=>!scope || c.key!=="customer").map(c=>({...c,label:c.header}))}/>}
    {token&&<ul aria-live="polite">{rows.map(row=><li key={row.ID}>
      <div>{requestLabel(row)}{row.Received && <small><bdi dir="ltr">{row.Received} UTC</bdi></small>}</div><div className="case-result"><strong>{stateLabel(row)}</strong>
        {row.Reissued&&onReissued&&<Button onClick={()=>onReissued(row.Reissued!)}>{t("재발행본 보기","View reissued invoice","عرض الفاتورة البديلة")} · <bdi>{row.Reissued}</bdi></Button>}
      </div>
    </li>)}</ul>}
  </section>;
}
