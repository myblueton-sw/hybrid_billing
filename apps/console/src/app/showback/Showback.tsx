import {useState,Fragment} from "react"
import {monthTitle} from "./Settlement"
import {Button} from "../../shared/controls/Button"
import {text} from "../../shared/copy"
import type {Locale} from "../../shared/types"
import {active,decide,group,money,sum,change,type Service,type Entry,type Change,type Data,type Mode} from "./model"
import "./showback.css"

const distinct=(a:string[])=>[...new Set(a)].sort()
type Props={initial?:URLSearchParams;source?:string;l:Locale;data:Data;save:(c:Change)=>Promise<boolean>;busy?:boolean}
export function Showback({l,data,save,busy,source,initial}:Props){
 const t=(a:string,b:string,c:string)=>text(l,a,b,c)
 const months=distinct(data.rows.map(r=>r.month)).reverse()
 const [month,setMonth]=useState(initial?.get("period")||months[0])
 const [unit,setUnit]=useState(initial?.get("currency")||"")
 const [tab,setTab]=useState(0)
 const [all,setAll]=useState(false)
 const [edit,setEdit]=useState<Service>()
 const [id,setId]=useState("")
 const [target,to]=useState("")
 const [mode,setMode]=useState<Mode>("once")
 const [reason,setReason]=useState("")
 const [org,setOrg]=useState("")
 const [open,expand]=useState("")
 const [query,search]=useState("")
 const [notice,say]=useState("")
 const [withdraw,cancelRule]=useState("")
 const units=distinct(data.rows.filter(x=>x.month===month).map(x=>x.currency))
 const currency=unit||(units.includes("USD")?"USD":units[0])
 const services=active(data.services,month)
 const rows=data.rows.filter(x=>x.month===month&&x.currency===currency)
 const items=rows.map(r=>decide(r,services,data.rules))
 const pending=items.filter(x=>!x.service)
 const selected=items.find(x=>x.row.id===id)
 const tabs=[t("Cost mapping","비용 매핑","ربط التكاليف"),t("Services","서비스 관리","الخدمات"),t("Costs by service","서비스별 비용","التكاليف حسب الخدمة")]
 const names={once:t("This revision only","이번 수집분만","هذه النسخة فقط"),product:t("Same scope and product","같은 범위와 상품","نفس النطاق والمنتج"),scope:t("Entire scope","범위 전체","النطاق بالكامل"),tag:t("Exact tag","동일 태그","الوسم المطابق")}
 const unassigned=t("Unassigned","미지정","غير معين")
 const state=(x:Entry)=>x.conflict?t("Conflict","규칙 충돌","تعارض"):x.service?.name||(x.hits.length?t("Expired","기간 확인","راجع الفترة"):unassigned)
 const clear=()=>{setId("");to("");setMode("once");setReason("");setEdit(undefined);expand("");setOrg("");search("");say("");cancelRule("")}
 const run=async(c:Change)=>{
  if(c.op==="service"){
   const s=c.service
   if(data.services.some(x=>x.id!==s.id&&x.name.toLowerCase()===s.name.toLowerCase())){say(t("Name already in use","이미 등록된 서비스명입니다.","الاسم مستخدم"));return}
  }
  if(await save(c)){clear();say(t("Saved","저장했습니다.","تم الحفظ"))}
 }
 const saveText=t("Save","저장","حفظ")
 const close=t("Cancel","취소","إلغاء")
 const scope=t("Provider and scope","공급사 · 범위","المزوّد والنطاق")
 const cost=t("Billed cost","청구 비용","التكلفة")
 const svc=t("Service","서비스","الخدمة")
 const owner=t("Organization","담당 조직","المؤسسة")
 const center=t("Cost center","비용 센터","مركز التكلفة")
 const start=t("From","시작 월","من")
 const end=t("Through (optional)","종료 월 (선택)","حتى (اختياري)")
 const pendingText=t("Needs review","확인 필요","للمراجعة")
 const empty=t("No costs collected. Check your connections.","수집된 비용이 없습니다. 연결 상태를 확인하세요.","تحقق من الاتصال.")
 const filters=[t("All organizations","전체 조직","كل المؤسسات"),...distinct(services.map(s=>s.owner))]
 const visible=(all?items:pending).filter(({row:r,service:s})=>[r.provider,r.product,r.label,s?.name].join(" ").toLowerCase().includes(query.trim().toLowerCase()))
 const report=items.filter(x=>!org||x.service?.owner===org)
 function impact(c:Change){
  const next=change(data,c)
  const deltas=new Map<string,bigint>()
  for(const r of data.rows){
   const a=decide(r,active(data.services,r.month),data.rules)
   const b=decide(r,active(next.services,r.month),next.rules)
   if(a.service?.id===b.service?.id&&a.conflict===b.conflict&&a.service?.owner===b.service?.owner&&a.service?.center===b.service?.center)continue
   for(const x of [a,b]){
    const k=[r.month,r.currency,x.service?.owner,x.service?.center,state(x)].filter(Boolean).join(" · ")
    deltas.set(k,(deltas.get(k)??0n)+(x===a?-x.amount:x.amount))
   }
  }
  return <div className="sb-impact" aria-live="polite"><strong>{t("Impact on collected costs","수집된 비용의 변동 예상","الأثر المتوقع")}</strong>
   {deltas.size?[...deltas].map(([key,v])=><div key={key}>{key} <bdi>{v>0n?"+":""}{money(v)}</bdi></div>):<p>{t("No change to totals","현재 합계 변동 없음","لا تغيير في الإجمالي")}</p>}</div>
 }
 function editor(x:Entry){
  const r=x.row
  const c:Change={op:"assign",rule:{id:crypto.randomUUID(),mode,target,scope:r.scope,product:r.product,currency,start:month,row:r.id,reason:reason.trim(),tag:r.tag}}
  return <div className="sb-editor">
   <strong>{r.provider} · {r.product} · {r.label}</strong>
   {x.hits.map(h=><div key={h.id}>{names[h.mode]} · {data.services.filter(s=>s.id===h.target&&s.start<=month).at(-1)?.name} · {h.reason}
    <Button size="compact" variant="ghost" onClick={()=>cancelRule(h.id)}>{t("Withdraw","규칙 해제","إلغاء القاعدة")}</Button></div>)}
   {withdraw?<>{impact({op:"withdraw",id:withdraw})}<div className="sb-line"><Button blocked={busy} onClick={()=>run({op:"withdraw",id:withdraw})}>{t("Confirm withdrawal","해제 확정","تأكيد الإلغاء")}</Button><Button onClick={()=>cancelRule("")}>{close}</Button></div></>:<>
   <div className="sb-line"><label>{svc}<select value={target} onChange={e=>to(e.target.value)}><option value="">{t("Choose service","서비스 선택","اختر خدمة")}</option>{services.map(s=><option key={s.id} value={s.id}>{s.name} · {s.owner}</option>)}</select></label>
    <Button onClick={()=>{setTab(1);setEdit({name:"",id:"",owner:"",center:"",start:month,end:""})}}>{t("Add service","서비스 추가","إضافة خدمة")}</Button></div>
   {target&&<><div className="sb-line">{(Object.keys(names) as Mode[]).filter(m=>m!=="tag"||r.tag).map(m=><label key={m} className="sb-radio"><input type="radio" name="mode" checked={mode===m} onChange={()=>setMode(m)}/>{names[m]} {m==="tag"&&r.tag}</label>)}</div>
    {mode!=="once"&&<p>{month} · {currency} · {r.label} — {t("Applies automatically from this month onward within this scope.","이 범위와 통화에 이번 달부터 매월 자동 적용합니다.","يطبق تلقائياً من هذا الشهر ضمن النطاق والعملة.")}</p>}
    <label>{t("Reason","지정 사유","السبب")}<input maxLength={200} value={reason} onChange={e=>setReason(e.target.value)}/></label>
    {impact(c)}</>}
   <div className="sb-line"><Button variant="primary" blocked={busy||!target||!reason.trim()} onClick={()=>run(c)}>{saveText}</Button><Button onClick={clear}>{close}</Button></div></>}
  </div>
 }
 if(!months.length)return <p>{empty}</p>
 if(!rows.length)return <div role="alert">{t("Scope unavailable","조회할 수 없는 범위입니다.","النطاق غير متاح")} <Button onClick={()=>{clear();setMonth(months[0]);setUnit("")}}>{t("Latest period","최근 월 보기","أحدث شهر")}</Button></div>
 return <div className="sb">
 <div className="sb-line">
 {[[t("Month","청구 월","الشهر"),month,months,setMonth],[t("Currency","통화","العملة"),currency,units,setUnit]].map(([title,value,list,update])=><label key={String(title)}>{String(title)}<select value={String(value)} onChange={e=>{clear();if(update===setMonth)setUnit("");(update as (v:string)=>void)(e.target.value)}}>{(list as string[]).map(m=><option key={m}>{m}</option>)}</select></label>)}
 {source!==undefined&&<a href={"#/billing-runs?"+new URLSearchParams({source,period:month,currency,lang:l})}>{monthTitle(l)}</a>}
 <div className="sb-total"><span>{pendingText} · {pending.length}</span><bdi>{currency} {money(sum(pending))}</bdi></div>
 </div>
 <div className="sb-stats"><span>{cost} <bdi>{money(sum(items))}</bdi></span><span>{t("Assigned","배정 완료","تم التعيين")} <bdi>{money(sum(items)-sum(pending))}</bdi></span><span>{t("Absolute net groups under review","확인 필요 그룹 순액의 절댓값 합계","مجموع القيم المطلقة للمجموعات قيد المراجعة")} <bdi>{money(sum(pending,true))}</bdi></span></div>
 <div className="sb-tabs">{tabs.map((s,i)=><button key={s} aria-pressed={tab===i} onClick={()=>{clear();setTab(i)}}>{s}</button>)}</div>
 {notice&&<p role="status">{notice}</p>}
 {tab===0&&<>
 <div className="sb-line"><Button onClick={()=>{clear();setAll(!all)}}>{all?t("Needs review only","확인 필요만 보기","للمراجعة فقط"):t("All costs","전체 비용 보기","كل التكاليف")}</Button>
 <input type="search" aria-label={scope} placeholder={t("Provider, scope or product","공급사, 범위, 상품 검색","بحث")} value={query} onChange={e=>{setId("");cancelRule("");search(e.target.value)}}/></div>
 {!visible.length?<p>{!pending.length&&!all?t("All costs assigned. See Costs by service for details.","모든 비용을 배정했습니다. 서비스별 비용에서 내역을 확인하세요.","تم التعيين. راجع التكاليف حسب الخدمة."):t("No matches","검색 결과가 없습니다.","لا نتائج")}</p>:
 <table><thead><tr><th>{scope}</th><th>{svc}</th><th>{cost}</th><th>{t("Action","작업","إجراء")}</th></tr></thead><tbody>
 {visible.map(x=><Fragment key={x.row.id}><tr><td><strong>{x.row.provider} · {x.row.label}</strong><small>{x.row.product}</small></td><td>{state(x)}<small>{x.hits[0]&&names[x.hits[0].mode]}</small></td><td><bdi>{money(x.amount)}</bdi></td><td><Button size="compact" onClick={()=>{to("");setMode("once");setReason("");cancelRule("");setId(id===x.row.id?"":x.row.id)}}>{x.row.id===id?t("Close","닫기","إغلاق"):x.service?t("Review","검토","مراجعة"):t("Assign","지정","تعيين")}</Button></td></tr>
 {selected===x&&<tr><td colSpan={4}>{editor(x)}</td></tr>}</Fragment>)}
 </tbody></table>}
 </>}
 {tab===1&&<>
 <div className="sb-line"><Button variant="primary" onClick={()=>setEdit({id:"",name:"",owner:"",center:"",start:month,end:""})}>{t("Add service","서비스 추가","إضافة خدمة")}</Button></div>
 {edit&&<form className="sb-editor" onSubmit={e=>{e.preventDefault();void run({op:"service",service:{...edit,id:edit.id||crypto.randomUUID(),name:edit.name.trim(),owner:edit.owner.trim(),center:edit.center.trim()}})}}>
 <div className="sb-line">{(["name","owner","center","start","end"] as const).map((k,i)=><label key={k}>{[svc,owner,center,start,end][i]}<input type={i>2?"month":"text"} maxLength={80} required={k!=="end"} min={k==="end"?edit.start:undefined} value={edit[k]} onChange={e=>setEdit({...edit,[k]:e.target.value})}/></label>)}</div>
 {edit.id&&impact({op:"service",service:edit})}
 <div className="sb-line"><Button type="submit" variant="primary" blocked={busy||![edit.name,edit.owner,edit.center].every(x=>x.trim())||data.services.some(s=>s.id===edit.id&&s.start>=edit.start)}>{saveText}</Button><Button onClick={clear}>{close}</Button></div>
 {edit.id&&<p>{t("Start after the latest version. The end month is inclusive.","기존 버전의 시작 월보다 늦은 달을 선택하세요. 종료 월까지 적용합니다.","ابدأ بعد آخر إصدار. يشمل شهر النهاية.")}</p>}
 </form>}
 <table><thead><tr><th>{svc}</th><th>{owner} · {center}</th><th>{start}</th><th>{t("Version","버전","إصدار")}</th></tr></thead><tbody>{data.services.map(s=><tr key={s.id+s.start}><td>{s.name}</td><td>{s.owner}<small>{s.center}</small></td><td>{s.start} {s.end&&" – "+s.end}</td><td>{!data.services.some(x=>x.id===s.id&&x.start>s.start)&&<Button size="compact" onClick={()=>setEdit({...s,start:"",end:""})}>{t("Revise","변경","تعديل")}</Button>}</td></tr>)}</tbody></table>
 </>}
 {tab===2&&<>
 <div className="sb-line"><label>{owner}<select value={org} onChange={e=>{setOrg(e.target.value);expand("")}}>{filters.map((v,i)=><option value={i?v:""} key={i}>{v}</option>)}</select></label><strong>{currency} {money(sum(report))}</strong></div>
 <table><thead><tr><th>{owner}</th><th>{svc}</th><th>{cost}</th></tr></thead><tbody>
 {group(report,x=>x.service?.id??"held").map(([key,list])=><Fragment key={key}><tr><td>{list[0].service?.owner??pendingText}<small>{list[0].service?.center}</small></td><td><button className="sb-link" aria-expanded={open===key} onClick={()=>expand(open===key?"":key)}>{list[0].service?.name??pendingText} {open===key?"−":"+"}</button></td><td><bdi>{money(sum(list))}</bdi></td></tr>
 {open===key&&list.map(x=><tr key={x.row.id}><td>{x.row.provider} · {x.row.label}</td><td>{x.row.product}<small>{x.hits.length?x.hits.map(h=>names[h.mode]+" · "+h.reason).join(" / "):state(x)}</small></td><td><bdi>{money(x.amount)}</bdi></td></tr>)}</Fragment>)}
 </tbody></table></>}
 </div>
}
