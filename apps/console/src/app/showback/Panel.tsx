import {useEffect,useState} from "react"
import {Button} from "../../shared/controls/Button"
import {text as t} from "../../shared/copy"
import type {Locale} from "../../shared/types"
import {bookError,type OwnerLedger} from "../owner-book"
import {Monthly} from "./Settlement"
import {Showback} from "./Showback"
import {demo} from "./demo"
import {change,type Data,type Change} from "./model"

export function DemoPanel({l}:{l:Locale}){
 const [data,set]=useState(demo)
 return <section className="owner-sheet">
 <p>{t(l,"Demo only. Changes reset on exit. Azure support is already split. No billing.","데모 전용 · 화면을 나가면 변경 내용이 초기화됩니다. Azure 지원 비용은 배분된 예시이며 청구에 반영되지 않습니다.","تجربة مؤقتة. دعم Azure موزع مسبقاً. لا فوترة.")}</p>
 <Showback l={l} data={data} save={async c=>{set(change(data,c));return true}}/>
 </section>
}

export function PrivatePanel({l,ledger,initial,settlement,params}:{l:Locale;ledger:OwnerLedger;initial:string;settlement?:boolean;params?:URLSearchParams}){
 const [source,pick]=useState(initial)
 const initialScope=source===initial&&params?params:new URLSearchParams()
 const label=source?ledger.sources.find(s=>s.id===source)?.label??"":t(l,"AWS · Primary account","AWS · 기본 계정","AWS · الحساب الرئيسي")
 const [data,set]=useState<Data>()
 const [error,warn]=useState("")
 const [refresh,reload]=useState(0)
 const [version,bump]=useState(0)
 useEffect(()=>{
  let current=true
  warn("");set(undefined)
  ledger.save("show",{source}).then(r=>{
   if(!r.showback)throw Error()
   if(current)set({...r.showback,services:r.showback.services??[],rules:r.showback.rules??[]})
  }).catch(()=>{if(current)warn(t(l,"Check collection status and try again.","수집 완료된 연결을 선택하세요. 연결에서 수집 상태를 확인할 수 있습니다.","تحقق من حالة الجمع."))})
  return ()=>{current=false}
 },[source,refresh])
 const save=async(c:Change)=>{
  if(!data)return false
  const fields:Record<string,string>=c.op==="assign"?{id:c.rule.row,reason:c.rule.reason,target:c.rule.target,mode:c.rule.mode}:c.op==="withdraw"?{id:c.id}:{...c.service,id:data.services.some(s=>s.id===c.service.id)?c.service.id:""}
  try{
   const r=await ledger.save(c.op,{...fields,source,snapshot:data.snapshot,revision:data.revision})
   if(!r.showback)throw Error()
   set({...r.showback,rules:r.showback.rules??[],services:r.showback.services??[]});warn("");return true
  }catch(e){warn(bookError(l,e));return false}
 }
 return <section className="owner-sheet">
 <div className="sb-line sb-connection"><label>{t(l,"Connection","연결","الاتصال")}<select disabled={ledger.busy} value={source} onChange={e=>{set(undefined);pick(e.target.value)}}><option value="">{t(l,"AWS · Primary account","AWS · 기본 계정","AWS · الحساب الرئيسي")}</option>
 {ledger.sources.map(s=><option key={s.id} value={s.id} disabled={s.state!=="received"}>{s.provider.toUpperCase()} · {s.label}</option>)}</select></label>
 <Button blocked={ledger.busy} onClick={()=>{reload(refresh+1);bump(version+1)}}>{t(l,"Refresh","새로 고침","تحديث")}</Button>
 <a href={"#/connections?lang="+l}>{t(l,"Connections","연결 상태","الاتصالات")}</a></div>
 {!settlement&&<p>{t(l,"Provisional net costs for one connection. AWS shows the connected account. No posting.","연결별 순액으로 보는 잠정 명세입니다. AWS는 연결 계정 기준입니다. 실제 청구에는 반영되지 않습니다.","صافي مؤقت لاتصال واحد. يعرض AWS الحساب المتصل. لا فوترة.")}</p>}
 {error&&<p role="alert">{error}</p>}
 {!data&&!error&&<p role="status">{t(l,"Loading…","불러오는 중…","جارٍ التحميل…")}</p>}
 {data&&settlement&&<Monthly key={source+version} l={l} ledger={ledger} source={source} label={label} data={data} initial={initialScope}/>}
 {data&&!settlement&&<Showback source={source} initial={initialScope} key={source+version} l={l} data={data} save={save} busy={ledger.busy}/>}
 </section>
}
