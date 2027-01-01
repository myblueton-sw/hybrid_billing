import type { FileView } from "./focus-file";
import { useEffect, useState,useRef,useCallback } from "react";
import { request,ServiceError } from "../modules/sources/pages/live-imports/api";
import { text as t } from "../shared/copy";
import type { Locale } from "../shared/types";

export type Contract={customer:string;name:string;start:string;end:string;price:string;currency:string};
type Customer={id:string;name:string;alias:string};
type Stored=Contract&{id:string};
type Draft={id:string;contract:Stored;period:string;created:string};
export type Subscription={id:string;provider:string;label:string;state:string;next:string;checked:string;received?:string;period?:string;rows?:number};
type Invite={id:string;email:string;draft:string;state:string;until:string};
export type Book={file?:FileView;revision:number;invites:Invite[];customers:Customer[];contracts:Stored[];drafts:Draft[]};
type Line={account:string;sub:string;key:string;period:string;currency:string;amount:string;service:string};
type Result={settlement?:import("./showback/Settlement").Result;showback?:import("./showback/model").Data;book?:Omit<Book,"drafts">&{drafts:(Omit<Draft,"contract">&{contract:string})[]};sources?:Subscription[];link?:string;choices?:{id:string;label:string}[];lines?:Line[]};
const empty:Book={revision:0,invites:[],customers:[],contracts:[],drafts:[]};
export const partyName=(x:Customer)=>x.alias?x.name+" · "+x.alias:x.name;
export const customerName=(book:Book,id:string)=>partyName(book.customers.find(x=>x.id===id)!);
export const monthValid=(s:string)=>/^[1-9]\d{3}-(0[1-9]|1[0-2])$/.test(s);
export function validContract(c:Contract) {
  return c.name.trim().length>0 && c.customer.trim().length>0 && monthValid(c.start) &&
    (!c.end || monthValid(c.end) && c.start<=c.end) && ["USD","EUR","KRW"].includes(c.currency) &&
    (c.currency==="KRW"?/^[1-9]\d{0,14}$/:/^(0|[1-9]\d{0,14})(\.\d{1,2})?$/).test(c.price) && /[1-9]/.test(c.price);
}
export function eligible(c:Contract,period:string) {
  return monthValid(period) && c.start<=period && (!c.end || period<=c.end);
}
export function useOwnerBook(identity?:string) {
  const [state,set]=useState<{identity?:string;book:Book;sources:Subscription[];ready:boolean;error:string}>({identity,book:empty,sources:[],ready:false,error:""});
  const [busy,setBusy]=useState(false);
  const generation=useRef(0);
  const call=useCallback(async (body:Record<string,unknown>)=>{
    if(!identity)throw new Error("denied");
    const n=++generation.current;
    setBusy(true);
    try{
      const result=await request<Result>("",AbortSignal.timeout(80000),{method:"POST",headers:{"Content-Type":"application/json","X-CSRF-Token":identity},body:JSON.stringify(body)},"/api/owner/work");
      if(n!==generation.current)throw new Error("superseded");
      const b=result.book;
      if(b){
        const drafts=b.drafts.map(x=>({...x,contract:b.contracts.find(c=>c.id===x.contract)!}));
        if(drafts.some(x=>!x.contract)||b.contracts.some(c=>!b.customers.some(p=>p.id===c.customer)))throw new Error("invalid");
        set(old=>({identity,book:{...b,drafts,file:old.identity===identity?old.book.file:undefined},sources:result.sources??[],ready:true,error:""}));
      }
      return result;
    }catch(e){
      const code=e instanceof ServiceError?e.code:"unavailable";
      if(n===generation.current&&(body.op==="read"||code==="denied"))set(old=>({identity,book:{...empty,file:old.identity===identity?old.book.file:undefined},sources:[],ready:false,error:code}));
      throw new Error(code);
    }finally{if(n===generation.current)setBusy(false);}
  },[identity]);
  const reload=useCallback(()=>call({op:"read"}).catch(()=>undefined),[call]);
  useEffect(()=>{
    set(old=>old.identity===identity?old:{identity,book:empty,sources:[],ready:false,error:""});
    setBusy(false);
    return ()=>{generation.current++};
  },[identity]);
  const current=state.identity===identity;
  const book=current?state.book:empty;
  const save=async(op:string,fields:Record<string,string|number>={}):Promise<Result>=>{
    if(op==="revoke"){
      const {book:latest}=await call({op:"read"});
      const invitation=latest?.invites.find(i=>i.id===fields.id);
      if(!latest||!invitation)throw new Error("conflict");
      if(invitation.state==="revoked"||invitation.state==="expired")return {};
      return call({op,id:invitation.id,revision:latest.revision});
    }
    return call({op,revision:book.revision,...fields});
  };
  return {book,save,reload,busy,ready:current&&state.ready,error:current?state.error:"",sources:current?state.sources:[],
    update:(file?:FileView)=>set(old=>old.identity===identity?{...old,book:{...old.book,file}}:old)};
}
export type OwnerLedger=ReturnType<typeof useOwnerBook>;
export function bookError(l:Locale,e:unknown){
  const code=e instanceof Error?e.message:"";
  if(code==="conflict")return t(l,"Records changed. Reload before retrying.","다른 화면에서 변경되었습니다. 다시 불러온 뒤 확인하세요.","تغيرت البيانات. أعد تحميلها.");
  if(code==="duplicate")return t(l,"Already registered.","이미 등록된 항목입니다.","مسجل بالفعل.");
  if(code==="invalid")return t(l,"Check your entries and try again.","입력값을 확인하고 다시 시도하세요.","تحقق من البيانات.");
  return t(l,"Cannot confirm the result. Reload before retrying.","처리 결과를 확인할 수 없습니다. 다시 불러온 뒤 확인하세요.","تعذر تأكيد النتيجة. أعد التحميل.");
}
export const businessPage=(id:string,params:URLSearchParams)=>id==="O04" || id==="O03" || (id==="I01" || id==="S02") && params.get("billing")==="business";
export const invoiceTitle=(l:Locale,business:boolean)=>business?t(l,"Invoice drafts","청구서 초안","مسودات الفواتير"):t(l,"My statements","내 비용 명세","كشوف تكاليفي");
export const analysisTitle=(l:Locale)=>t(l,"Cost analysis","비용 분석","تحليل التكلفة");
