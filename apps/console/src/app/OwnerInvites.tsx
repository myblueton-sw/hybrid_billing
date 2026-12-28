import {useState} from "react";
import {text as t} from "../shared/copy";
import type {Locale} from "../shared/types";
import {Button} from "../shared/controls/Button";
import {customerName,bookError,type OwnerLedger} from "./owner-book";

export function OwnerInvites({l,book,save,reload,busy}:{l:Locale}&OwnerLedger){
 const [issued,setIssued]=useState<{url:string;draft:string;email:string}>();
 const link=issued&&book.invites.some(i=>i.email===issued.email&&i.draft===issued.draft&&i.state==="pending")?issued.url:"";
 const [message,setMessage]=useState("");
 const draftName=(id:string)=>{
   const d=book.drafts.find(x=>x.id===id)!;
   return [customerName(book,d.contract.customer),d.contract.name,d.period,d.contract.currency,d.contract.price].join(" · ");
 };
 const states:Record<string,string>={
   pending:t(l,"Pending","수락 대기","معلّقة"),accepted:t(l,"Accepted","수락됨","مقبولة"),
   revoked:t(l,"Revoked","철회됨","ملغاة"),expired:t(l,"Expired","만료됨","منتهية")
 };
 return <>
  <header><h2>{t(l,"Invite a draft viewer","초안 열람자 초대","دعوة لقراءة مسودة")}</h2>
    <Button blocked={busy} onClick={()=>void reload()}>{t(l,"Refresh","새로 고침","تحديث")}</Button>
  </header>
  <p>{t(l,"Anyone with this single-use link can read one draft for 8 hours. Open in another browser profile on this computer within 24 hours. Email is for your records only.","링크를 가진 사람은 초안 한 건을 8시간 동안 읽을 수 있습니다. 24시간 안에 이 컴퓨터의 다른 브라우저 프로필에서 한 번만 수락할 수 있습니다. 이메일은 기록용이며 자동 발송되지 않습니다.","من يملك الرابط يمكنه عرض مسودة واحدة لثماني ساعات. يُقبل مرة واحدة خلال 24 ساعة من ملف متصفح آخر على هذا الجهاز. البريد للتسجيل فقط.")}</p>
  {!book.drafts.length?<a href={"#/invoices?billing=business&lang="+l}>{t(l,"Create an invoice draft first","먼저 청구서 초안 작성하기","أنشئ مسودة أولًا")}</a>:
   <form autoComplete="off" onChange={()=>{setIssued(undefined);setMessage("")}} onSubmit={async e=>{
     e.preventDefault();const form=e.currentTarget;const fields=new FormData(form);
     setMessage("");setIssued(undefined);
     try{
      const draft=String(fields.get("draft")),email=String(fields.get("email")).trim();
      const res=await save("invite",{draft,email});
      if(!res.link)throw Error();
      setIssued({url:location.origin+res.link,draft,email});
     }catch(e){setMessage(bookError(l,e))}
   }}>
    <label>{t(l,"Invoice draft","청구서 초안","المسودة")}<select disabled={busy} name="draft">{book.drafts.map(d=><option key={d.id} value={d.id}>{draftName(d.id)}</option>)}</select></label>
    <label>{t(l,"Recipient email","받는 사람 이메일","البريد الإلكتروني")}<input disabled={busy} type="email" required maxLength={254} name="email"/></label>
    <Button type="submit" variant="primary" blocked={busy}>{t(l,"Create invitation link","초대 링크 만들기","إنشاء رابط دعوة")}</Button>
   </form>}
   {issued&&link&&<div className="invite-link"><label><strong><bdi>{issued.email}</bdi> · <bdi>{draftName(issued.draft)}</bdi></strong><br/>{t(l,"Copy before leaving this screen","화면을 나가기 전에 링크를 복사하세요","انسخ الرابط قبل مغادرة الصفحة")}<input dir="ltr" readOnly value={link} onFocus={e=>e.target.select()}/></label>
     <Button onClick={async()=>{try{await navigator.clipboard.writeText(link);setMessage(t(l,"Copied","복사했습니다.","تم النسخ"))}catch{setMessage(t(l,"Select and copy the link","링크를 선택해 복사하세요.","حدد الرابط وانسخه"))}}}>{t(l,"Copy link","링크 복사","نسخ الرابط")}</Button></div>}
   {message&&<p role="status">{message}</p>}
   {book.invites.map(i=><div key={i.id} className="owner-record">
     <div><strong><bdi>{i.email}</bdi> · {states[i.state]}</strong><p>{draftName(i.draft)}</p></div>
     {["pending","accepted"].includes(i.state)&&<Button blocked={busy} onClick={async()=>{try{await save("revoke",{id:i.id});setIssued(undefined);setMessage(t(l,"Access revoked","열람 권한을 철회했습니다.","تم إلغاء الوصول"))}catch(e){setMessage(bookError(l,e))}}}>{t(l,"Revoke","초대 철회","إلغاء")}</Button>}
   </div>)}
 </>;
}
