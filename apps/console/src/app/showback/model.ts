export type Row={id:string;month:string;provider:string;scope:string;label:string;currency:string;product:string;amount:string;tag?:string}
export type Service={id:string;name:string;owner:string;center:string;start:string;end:string}
export type Mode="once"|"product"|"scope"|"tag"
export type Rule={id:string;mode:Mode;row:string;scope:string;product:string;currency:string;start:string;reason:string;target:string;withdrawn?:boolean;tag?:string}
export type Data={snapshot:string;revision:number;services:Service[];rules:Rule[];rows:Row[]}
export type Change={op:"service";service:Service}|{op:"assign";rule:Rule}|{op:"withdraw";id:string}
const precision=38
export function units(value:string){
 if(!/^-?\d+(\.\d{1,38})?$/.test(value))throw Error("invalid")
 const [whole,part=""]=value.split(".")
 return BigInt(whole+part.padEnd(precision,"0"))
}
export function money(amount:bigint){
 const s=(amount<0n?-amount:amount).toString().padStart(precision+1,"0")
 return (amount<0n?"−":"")+s.slice(0,-precision).replace(/\B(?=(\d{3})+(?!\d))/g,",")+"."+s.slice(-precision).replace(/0+$/,"").padEnd(2,"0")
}
export function active(services:Service[],month:string){
 const map=new Map<string,Service>()
 for(const s of services)if(s.start<=month&&(map.get(s.id)?.start??"")<s.start)map.set(s.id,s)
 return [...map.values()].filter(s=>!s.end||s.end>=month)
}
const rank={once:4,product:3,scope:2,tag:1}
export function decide(row:Row,services:Service[],rules:Rule[]){
 const hits=rules.filter(r=>!r.withdrawn&&r.scope===row.scope&&r.currency===row.currency&&r.start<=row.month&&
 (r.mode==="once"?r.row===row.id:r.mode==="product"?r.product===row.product:r.mode==="scope"?true:r.mode==="tag"&&!!r.tag&&row.tag===r.tag))
 .sort((a,b)=>rank[b.mode]-rank[a.mode])
 const winners=hits.filter(r=>r.mode===hits[0].mode)
 const conflict=new Set(winners.map(r=>r.target)).size>1
 const service=conflict?undefined:services.find(s=>s.id===winners[0]?.target)
 return {row,hits,service,conflict,amount:units(row.amount)}
}
export type Entry=ReturnType<typeof decide>
export const sum=(items:Entry[],absolute=false)=>items.reduce((a,x)=>a+(absolute&&x.amount<0n?-x.amount:x.amount),0n)
export function group(items:Entry[],key:(e:Entry)=>string){
 const map=new Map<string,Entry[]>()
 for(const x of items){const k=key(x);if(!map.has(k))map.set(k,[]);map.get(k)!.push(x)}
 return [...map.entries()]
}
export function change(data:Data,c:Change):Data{
 if(c.op==="withdraw")return {...data,rules:data.rules.map(r=>r.id===c.id?{...r,withdrawn:true}:r)}
 if(c.op==="assign")return {...data,rules:[...data.rules,c.rule]}
 return {...data,services:[...data.services,c.service]}
}
