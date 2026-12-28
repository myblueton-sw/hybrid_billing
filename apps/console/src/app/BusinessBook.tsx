import { useState } from "react";
import type { Locale } from "../shared/types";
import { text as t } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import { eligible,validContract,partyName,customerName,bookError,type OwnerLedger,type Contract } from "./owner-book";

export function BusinessBook({id,l,book,save,reload,busy}:{id:string;l:Locale}&OwnerLedger) {
  const [error,setError]=useState("");
  const [selected,setSelected]=useState(book.contracts[0]?.id??"");
  const [saved,setSaved]=useState(false);
  const [currency,setCurrency]=useState("USD");
  const [period,setPeriod]=useState(new Date().toISOString().slice(0,7));
  const customers=id==="O04",contracts=id==="O03";
  const buyer=t(l,"Customer","고객","العميل"),contract=t(l,"Contract","계약","العقد");
  const month=t(l,"Billing month","청구 월","شهر الفوترة");
  const price=t(l,"Monthly fee","월 고정액","الرسم الشهري");
  const drafts=t(l,"Invoice drafts","청구서 초안","مسودات الفواتير");
  const link=(path:string)=>"#/"+path+"?lang="+l+"&billing=business";
  const c=book.contracts.find(x=>x.id===selected)??book.contracts[0];
  const available=customers || (contracts?book.customers.length>0:!!c);
  const money=(row:Contract)=>{
    const [whole,fraction=""]=row.price.split(".");
    return <bdi dir="ltr">{row.currency} {new Intl.NumberFormat("en-US").format(BigInt(whole))}{row.currency==="KRW"?"":"."+fraction.padEnd(2,"0")}</bdi>;
  };
  return <section className="owner-sheet">
    <header><p>{t(l,"Saved on the workspace server. Drafts are not issued or sent.","이 작업 공간의 서버에 저장됩니다. 초안은 발행되거나 전송되지 않습니다.","تُحفظ البيانات على خادم مساحة العمل دون إصدار المسودات أو إرسالها.")}</p>
      <Button blocked={busy} onClick={()=>{setSaved(false);setError("");void reload();}}>{t(l,"Reload","다시 불러오기","إعادة التحميل")}</Button></header>
    <nav aria-label={t(l,"Billing steps","청구 순서","خطوات الفوترة")}>
      {["customers","contracts","invoices"].map((path,i)=><a key={path} aria-current={i===(customers?0:contracts?1:2)?"step":undefined} href={link(path)}>{i+1}. {[buyer,contract,drafts][i]}</a>)}
    </nav>
    <h2>{customers?t(l,"Who are you billing?","청구할 고객을 등록하세요","من هو العميل؟"):contracts?t(l,"Set the monthly fee and term","월 고정액과 계약 기간을 설정하세요","حدّد الرسم الشهري ومدة العقد"):t(l,"Review the monthly charge","계약과 청구 월을 확인하세요","راجع العقد وشهر الفوترة")}</h2>
    {customers&&<p>{t(l,"For multiple accounts, enter the same customer with a different billing account name.","고객 한 곳에 청구 계정이 여러 개라면 고객명은 그대로 두고 계정명을 다르게 등록하세요.","لإضافة حسابات للعميل نفسه استخدم اسمًا مختلفًا لكل حساب فوترة.")}</p>}
    {!available?<a href={link(book.customers.length?"contracts":"customers")}>{book.customers.length?t(l,"Add a contract first","먼저 계약 등록하기","أضف عقدًا أولًا"):t(l,"Add a customer first","먼저 고객 등록하기","أضف عميلًا أولًا")}</a>:
      <form autoComplete="off" onChange={()=>{setError("");setSaved(false);}} onSubmit={async e=>{
        e.preventDefault();
        const form=e.currentTarget;
        const fields=new FormData(form);
        const field=(key:string)=>String(fields.get(key)??"").normalize("NFC").trim().replace(/\s+/gu," ");
        const name=field("name");
        if(busy)return;
        setSaved(false);
        try{
        const duplicate=t(l,"Already registered.","이미 등록된 항목입니다.","مسجل بالفعل.");
        if(customers){
          if(!name)return setError(t(l,"Enter a customer name.","고객명을 입력하세요.","أدخل اسم العميل."));
          const alias=field("alias");
          await save("customer",{name,alias});
          form.reset();
        }else if(contracts){
          const next={customer:field("customer"),name,currency,price:field("price"),start:field("start"),end:field("end")};
          if(!book.customers.some(x=>x.id===next.customer)||!validContract(next))return setError(t(l,"Check the term and positive monthly fee. KRW uses whole numbers, USD and EUR up to two decimals.","계약 기간과 0보다 큰 월 고정액을 확인하세요. 원화는 정수, 달러와 유로는 소수 둘째 자리까지 입력하세요.","تحقق من المدة والرسم الموجب. الوون عدد صحيح والدولار واليورو حتى منزلتين عشريتين."));
          if(book.contracts.some(x=>x.name===name&&x.customer===next.customer))return setError(duplicate);
          await save("contract",next);
          form.reset();
        }else{
          if(!eligible(c,period))return setError(t(l,"Choose a month within the contract term.","계약 기간 안의 월을 선택하세요.","اختر شهرًا ضمن مدة العقد."));
          if(book.drafts.some(d=>d.contract.id===c.id&&d.period===period))return setError(duplicate);
          await save("draft",{contract:c.id,period});
        }
        setError("");setSaved(true);
        }catch(e){setError(bookError(l,e));}
      }}>
        {contracts&&<label>{buyer}<select name="customer">{book.customers.map(x=><option key={x.id} value={x.id}>{partyName(x)}</option>)}</select></label>}
        {customers||contracts?<label>{customers?t(l,"Customer name","고객명","اسم العميل"):t(l,"Contract name","계약명","اسم العقد")}<input required name="name" maxLength={96}/></label>:<>
          <label>{buyer} · {contract}<select value={c.id} onChange={e=>setSelected(e.target.value)}>{book.contracts.map(x=><option key={x.id} value={x.id}>{customerName(book,x.customer)} · {x.name}</option>)}</select></label>
          <label>{month}<input required type="month" value={period} min={c.start} max={c.end||undefined} onChange={e=>setPeriod(e.target.value)}/></label>
          <div><strong>{money(c)}</strong><p>{c.start} – {c.end||t(l,"Ongoing","종료일 없음","مستمر")} · {t(l,"Tax not calculated","세금 미계산","لم تُحسب الضريبة")}</p></div>
        </>}
        {customers&&<label>{t(l,"Billing account (optional)","청구 계정명 (선택)","اسم حساب الفوترة (اختياري)")}<input name="alias" maxLength={64}/></label>}
        {contracts&&<>
          <label>{t(l,"Start month","시작 월","شهر البدء")}<input required name="start" type="month" defaultValue={period}/></label>
          <label>{t(l,"End month (optional)","종료 월 (선택)","شهر الانتهاء (اختياري)")}<input name="end" type="month"/></label>
          <label>{t(l,"Currency","통화","العملة")}<select value={currency} onChange={e=>setCurrency(e.target.value)}>{["USD","KRW","EUR"].map(x=><option key={x} value={x}>{x}</option>)}</select></label>
          <label>{price}<input required name="price" inputMode="decimal" maxLength={18} placeholder={currency==="KRW"?"0":"0.00"}/></label>
        </>}
        <Button blocked={busy} type="submit" variant="primary">{customers?t(l,"Add customer","고객 등록","إضافة عميل"):contracts?t(l,"Add contract","계약 등록","إضافة عقد"):t(l,"Create draft","초안 작성","إنشاء مسودة")}</Button>
      </form>}
    {saved&&<p role="status">{t(l,"Saved","저장했습니다.","تم الحفظ")}</p>}
    {error&&<p role="alert">{error}</p>}
    {customers&&book.customers.length>0&&<>
      <a href={link("contracts")}>{t(l,"Next · Add contract","다음 단계 · 계약 등록","التالي · إضافة عقد")}</a>
      <ul>{book.customers.map(x=><li key={x.id}><bdi>{partyName(x)}</bdi></li>)}</ul>
    </>}
    {contracts&&book.contracts.length>0&&<a href={link("invoices")}>{t(l,"Next · Create draft","다음 단계 · 청구서 초안 작성","التالي · إنشاء مسودة")}</a>}
    {!customers&&(contracts?book.contracts.length:book.drafts.length)>0&&<>
      <h2>{contracts?contract:t(l,"Unissued drafts · tax not calculated","미발행 초안 · 세금 미계산","مسودات غير صادرة · لم تُحسب الضريبة")}</h2>
      <table><thead><tr><th scope="col">{buyer} · {contract}</th><th scope="col">{contracts?t(l,"Term","기간","المدة"):month}</th><th scope="col">{price}</th></tr></thead>
        <tbody>{(contracts?book.contracts.map(x=>({contract:x,period:x.start+" – "+(x.end||t(l,"Ongoing","종료일 없음","مستمر"))})):book.drafts).map((d,i)=><tr key={i}>
          <th scope="row"><bdi>{customerName(book,d.contract.customer)}</bdi> · <bdi>{d.contract.name}</bdi></th><td><bdi>{d.period}</bdi></td><td>{money(d.contract)}</td>
        </tr>)}</tbody>
      </table>
    </>}
  </section>;
}
