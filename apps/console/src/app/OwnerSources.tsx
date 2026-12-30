import {useEffect,useState} from "react";
import {text as t} from "../shared/copy";
import type {Locale} from "../shared/types";
import {Button} from "../shared/controls/Button";
import {bookError,type OwnerLedger,type Subscription} from "./owner-book";
import type {FileSource,FileMonth} from "./focus-file";

import {ProviderSetup,names,type Provider} from "./ProviderSetup";
type Props={l:Locale;setup?:boolean;provider?:Provider}&OwnerLedger;
function sourceMessage(l:Locale,state:string){
 const states:Record<string,string>={
  scheduled:t(l,"Scheduled","수집 예정","مجدول"),checking:t(l,"Checking","확인 중","قيد الفحص"),
  received:t(l,"Collected","수집 완료","تم الجمع"),paused:t(l,"Paused","일시 정지","متوقف"),
  waiting:t(l,"Waiting for export","파일 도착 대기","بانتظار الملف"),
  cli:t(l,"Install the provider CLI on the collector.","수집 서버에 해당 공급사의 CLI를 설치하세요.","ثبّت أداة المزوّد على الخادم."),
  login:t(l,"Check the additional account CLI installation and sign-in.","수집 서버에서 추가 계정의 CLI 설치와 로그인 상태를 확인하세요.","تحقق من تثبيت الأداة وتسجيل الدخول للحساب الإضافي."),
  scope:t(l,"Source identity changed. Check the connection.","연결 대상이나 권한을 확인하세요.","تحقق من المصدر والصلاحيات."),
  source:t(l,"No additional compatible export found. Check the export settings.","연결 가능한 대상을 찾지 못했습니다. 새 계정 연결의 설정 안내를 확인하세요.","لم يُعثر على تصدير متوافق إضافي."),
  invalid:t(l,"Check the export format and billing period.","내보내기 형식과 청구 기간을 확인하세요.","تحقق من الصيغة وفترة الفوترة.")
 };
 return states[state]??t(l,"Check the connection and retry.","연결 설정을 확인한 뒤 다시 시도하세요.","تحقق من الاتصال وأعد المحاولة.");
}
export function OwnerSources({l,update,save,sources,busy,reload,setup,ready,provider="aws"}:Props){

 const [notice,setNotice]=useState("");
 const [choices,setChoices]=useState<{id:string;label:string}[]>([]);
 const [reading,setReading]=useState(false);
 const reset=()=>{setChoices([]);setNotice("")};
 useEffect(()=>{
   if(!sources.length||busy)return;
   const timer=setInterval(()=>{if(!document.hidden)void reload()},sources.some(x=>["checking","scheduled"].includes(x.state))?6000:60000);
   return ()=>clearInterval(timer);
 },[sources,busy,reload]);
 async function discover(){
   setNotice("");setChoices([]);setReading(true);
   try{
    const res=await save("discover",{provider});
    if(!res.choices?.length)setNotice(sourceMessage(l,"source"));
    else setChoices(res.choices);
   }catch(e){setNotice(sourceMessage(l,e instanceof Error?e.message:"failed"))}
   finally{setReading(false)}
 }
 async function change(op:string,id:string){
   setNotice("");
   try{
     await save(op,{id});
     if(op==="connect"){
       setChoices(old=>old.filter(x=>x.id!==id));
       setNotice(t(l,"Collection scheduled. See status below.","수집을 예약했습니다. 아래에서 상태를 확인하세요.","تمت جدولة الجمع. راجع الحالة أدناه."));
     }
   }catch(e){setNotice(bookError(l,e))}
 }
 async function view(s:Subscription){
   setNotice("");
   try{
    const {lines}=await save("results",{id:s.id});
    if(!lines?.length)throw Error();
    const groups=new Map<string,FileSource>();
    const months=new Map<string,FileMonth>();
    for(const x of lines){
     const key=x.key+"|"+x.currency;
     let source=groups.get(key);
     if(!source){
      source={provider:names[s.provider as Provider],serviceProvider:false,currency:x.currency,suffix:x.account.replace(/^••••/,"")+(s.provider!=="aws"&&x.sub.length>4?" / "+x.sub:""),months:[]};
      groups.set(key,source);
     }
     let month=months.get(key+x.period);
     if(!month){month={period:x.period,sum:0n,rows:0,services:new Map(),counts:new Map()};months.set(key+x.period,month);source.months.push(month)}
     if(!/^-?\d{1,40}(?:\.\d{1,18})?$/.test(x.amount))throw Error();
     const [whole,fraction=""]=x.amount.split(".");
     const n=BigInt(whole+fraction.padEnd(18,"0"));
     month.counts.set(x.service,(month.counts.get(x.service)??0)+1);
     month.sum+=n;month.rows++;month.services.set(x.service,(month.services.get(x.service)??0n)+n);
    }
    for(const source of groups.values())source.months.sort((a,b)=>b.period.localeCompare(a.period));
    const list=[...groups.values()];
    update({sources:list,selection:0,period:list[0].months[0].period,collected:s.label,checked:s.received});
    location.hash="#/source-data?view=overview&lang="+l;
   }catch(e){setNotice(bookError(l,e))}
 }
 const stamp=(s:string)=>new Date(s).toISOString().slice(0,16).replace("T"," ")+" UTC";
 return <>
  {setup&&<>
    <ProviderSetup l={l} provider={provider} busy={busy} reading={reading} discover={discover} reset={reset} ready={ready}/>
    {choices.length>0&&<p>{provider==="aws"?t(l,"Every 15 minutes","15분마다","كل 15 دقيقة"):t(l,"Hourly","1시간마다","كل ساعة")} · {t(l,"Reads the current UTC month. Storage requests and queries may incur charges.","UTC 기준 이번 달을 읽습니다. 스토리지 요청과 쿼리 비용이 발생할 수 있습니다.","تُقرأ بيانات الشهر الحالي بتوقيت UTC. قد تطبق رسوم التخزين والاستعلامات.")}</p>}
    {choices.map(x=><div className="owner-record" key={x.id}><span><bdi>{x.label}</bdi>{provider==="aws"&&t(l," · Stack verified"," · 스택 확인됨"," · تم التحقق من المكدس")}</span><Button blocked={busy} onClick={()=>change("connect",x.id)}>{t(l,"Start automatic collection","자동 수집 시작","بدء الجمع التلقائي")}</Button></div>)}
  </>}
  {notice&&<p role="status">{notice}</p>}
  {sources.length>0&&<h2>{t(l,"Additional connections","추가 연결","الاتصالات الإضافية")}</h2>}
  {sources.map(s=><div className="owner-record" key={s.id}>
    <div><strong>{names[s.provider as Provider]} · <bdi>{s.label}</bdi></strong><p>{sourceMessage(l,s.state)}</p>
      {s.received&&<p>{t(l,"Last collected","마지막 수집","آخر جمع")} <bdi>{s.period} · {stamp(s.received)}</bdi></p>}
      {s.state!=="paused"&&<p>{t(l,"Next check","다음 확인","التحقق التالي")} <bdi>{stamp(s.next)}</bdi></p>}
    </div>
    <div className="provider-strip">
      {s.state==="received"&&<a href={"#/allocations?lang="+l+"&source="+encodeURIComponent(s.id)}>{t(l,"Costs by service","서비스별 비용","التكاليف حسب الخدمة")}</a>}
      {s.received&&<Button blocked={busy} onClick={()=>view(s)}>{t(l,"View costs","비용 보기","عرض التكاليف")}</Button>}
      {s.state!=="paused"&&s.state!=="checking"&&<Button blocked={busy} onClick={()=>change("refresh",s.id)}>{t(l,"Check now","지금 확인","تحقق الآن")}</Button>}
      <Button blocked={busy} onClick={()=>change(s.state==="paused"?"resume":"pause",s.id)}>{s.state==="paused"?t(l,"Resume","재개","استئناف"):t(l,"Pause","일시 정지","إيقاف مؤقت")}</Button>
    </div>
  </div>)}
 </>;
}
