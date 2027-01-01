import {useEffect,useState} from "react"
import {Button} from "../../shared/controls/Button"
import {text} from "../../shared/copy"
import type {Locale} from "../../shared/types"
import {bookError,type OwnerLedger} from "../owner-book"
import {money,units,type Data,type Service} from "./model"

type Line={row:string;product:string;amount:string;service?:Service}
type Statement={source:string;period:string;currency:string;total:string;missing:number;lines:Line[];fingerprint:string;version:number;saved?:string}
export type Result={current:Statement;saved?:Statement;eligible:boolean;revision:number}
type Scope={source:string;period:string;currency:string}
type Props={l:Locale;ledger:OwnerLedger;label:string}

export const monthTitle=(l:Locale)=>text(l,"Monthly settlement","월 정산","التسوية الشهرية")
const options=(values:string[])=>[...new Set(values)].sort()
const amount=(value:string)=>money(units(value))

export function Monthly({l,ledger,source,label,data,initial}:Props & {source:string;data:Data;initial:URLSearchParams}){
 const t=(a:string,b:string,c:string)=>text(l,a,b,c)
 const months=options(data.rows.map(r=>r.month)).reverse()
 const [period,select]=useState(initial.get("period")||months[0])
 const currencies=options(data.rows.filter(r=>r.month===period).map(r=>r.currency))
 const [selected,choose]=useState(initial.get("currency")||"")
 const currency=selected||currencies[0]
 if(!months.length)return <p role="status">{t("No collected costs.","수집된 비용이 없습니다.","لا توجد تكاليف مجمعة.")}</p>
 const scope={source,period,currency}
 const valid=months.includes(period)&&currencies.includes(currency)
 return <div className="sb">
  <div className="sb-line">
   <label>{t("Month","정산 월","الشهر")}<select value={period} onChange={e=>{select(e.target.value);choose("")}}>
    {!months.includes(period)&&<option value={period}>{period}</option>}
    {months.map(m=><option key={m}>{m}</option>)}
   </select></label>
   {currencies.length>1?<label>{t("Currency","통화","العملة")}<select value={currency} onChange={e=>choose(e.target.value)}>{currencies.map(c=><option key={c}>{c}</option>)}</select></label>:<bdi>{currencies[0]}</bdi>}
   {valid&&<a href={"#/allocations?"+new URLSearchParams({...scope,lang:l})}>{t("Cost mapping","비용 매핑","ربط التكاليف")}</a>}
  </div>
  {valid?<Review key={JSON.stringify(scope)} l={l} ledger={ledger} label={label} scope={scope}/>:<div role="alert">{t("Scope unavailable","조회할 수 없는 범위입니다.","النطاق غير متاح")} <Button onClick={()=>{select(months[0]);choose("")}}>{t("Latest period","최근 월 보기","أحدث شهر")}</Button></div>}
 </div>
}

function Review({l,ledger,label,scope}:Props & {scope:Scope}){
 const t=(a:string,b:string,c:string)=>text(l,a,b,c)
 const [result,set]=useState<Result>()
 const [error,warn]=useState("")
 const [confirm,ask]=useState(false)
 const [checked,check]=useState(false)
 const {period,currency}=scope
 const accept=(value?:Result)=>{
  if(!value||value.current.source!==scope.source||value.current.period!==period||value.current.currency!==currency)throw Error()
  set(value)
 }
 useEffect(()=>{
  let active=true
  ledger.save("settlement",scope).then(r=>{if(active)accept(r.settlement)}).catch(e=>{if(active)warn(bookError(l,e))})
  return ()=>{active=false}
 },[scope.source,period,currency])
 if(error)return <p role="alert">{error}</p>
 if(!result)return <p role="status">{t("Calculating…","계산 중…","جارٍ الحساب…")}</p>
 const {current,saved,eligible,revision}=result
 const same=saved?.fingerprint===current.fingerprint
 const save=async()=>{
  if(!checked||!confirm||ledger.busy||!eligible)return
  try{
   const r=await ledger.save("settle",{...scope,revision,snapshot:current.fingerprint})
   if(!r.settlement?.saved||r.settlement.saved.fingerprint!==current.fingerprint)throw Error()
   accept(r.settlement);ask(false);check(false)
  }catch(e){warn(bookError(l,e))}
 }
 const savedLabel=t("Internal statement · saved version","내부 정산 · 저장 버전","التسوية الداخلية · الإصدار المحفوظ")
 const time=new Intl.DateTimeFormat(l,{dateStyle:"medium",timeStyle:"short",timeZone:"UTC"})
 const savedTime=(saved:string)=>{
  const date=new Date(saved)
  if(l!=="ar")return <bdi>{time.format(date)} UTC</bdi>
  const day=new Intl.DateTimeFormat("ar-AE",{dateStyle:"long",timeZone:"UTC"}).format(date)
  return <time dateTime={saved} dir="rtl"><span dir="rtl">{day}</span> · <bdi dir="ltr">{date.toISOString().slice(11,16)} UTC</bdi></time>
 }
 const table=(m:Statement)=><table>
  <caption>{m.saved?savedTime(m.saved):t("Internal allocation preview","내부 정산 미리보기","معاينة التسوية الداخلية")}</caption>
  <thead><tr><th>{t("Organization","담당 조직","المؤسسة")}<small>{t("Cost center","비용 센터","مركز التكلفة")}</small></th><th>{t("Service","서비스","الخدمة")}</th><th>{currency}</th></tr></thead>
  <tbody>{m.lines.map(v=><tr key={v.row}><td>{v.service?.owner||t("Needs review","확인 필요","للمراجعة")}<small>{v.service?.center}</small></td><td>{v.service?.name}<small>{v.product}</small></td><td><bdi>{amount(v.amount)}</bdi></td></tr>)}</tbody>
  <tfoot><tr><th colSpan={2}>{t("Total","합계","المجموع")}</th><th><bdi>{amount(m.total)}</bdi></th></tr></tfoot>
 </table>
 return <>
  <div className="sb-stats">
   <span role="status">{same?savedLabel+" "+saved.version:current.missing?t("Assign remaining costs","미배정 비용을 먼저 매핑하세요.","عيّن التكاليف المتبقية")+" · "+current.missing:eligible?t("Ready to save","저장 가능","جاهز للحفظ"):t("Current month · Preview only","진행 중인 월 · 조회만 가능","الشهر الحالي · للمعاينة فقط")}</span>
   <bdi>{amount(current.total)} {currency}</bdi>
  </div>
  {eligible&&(confirm?<div className="sb-editor">
   <strong>{label} · {period} · <bdi>{amount(current.total)} {currency}</bdi></strong>
   <label><span><input type="checkbox" checked={checked} onChange={e=>check(e.target.checked)}/> {t("I reviewed the internal allocations. No customer invoice will be issued.","조직별 배분액을 확인했습니다. 고객 청구서는 발행되지 않습니다.","راجعت التوزيع الداخلي. لن تُصدر فاتورة للعميل.")}</span></label>
   <div className="sb-line"><Button blocked={!checked||ledger.busy} variant="primary" onClick={save}>{t("Save","저장","حفظ")}</Button>
   <Button blocked={ledger.busy} onClick={()=>{ask(false);check(false)}}>{t("Cancel","취소","إلغاء")}</Button></div>
  </div>:<div><Button variant="primary" onClick={()=>ask(true)}>{t("Save internal statement","내부 정산 내역 저장","حفظ كشف التسوية الداخلية")}</Button></div>)}
  {table(same?saved:current)}
  {saved&&!same&&<details><summary>{t("Previous statement","이전 저장 내역","الكشف السابق")} · {saved.version}</summary>{table(saved)}</details>}
 </>
}
