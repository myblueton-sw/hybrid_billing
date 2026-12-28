import type {Data,Row,Rule} from "./model"
export const providers=["AWS","Azure","GCP","OCI"]
export function demo(){
 const rows:Row[]=[]
 const add=(provider:string,label:string,product:string,amount:string,tag?:string,month="2026-12",currency="USD")=>{
  rows.push({provider,label,scope:provider+"/"+label,product,amount,tag,month,currency,id:String(rows.length)})
 }
 add("AWS","web-01","Compute","100")
 add("AWS","web-01","Compute credit","-10")
 add("Azure","platform","Support · 60%","18","app=checkout")
 add("Azure","platform","Support · 40%","12","app=analytics")
 add("GCP","data-lab","BigQuery","40")
 add("OCI","sandbox","Storage","5")
 add("OCI","sandbox","Storage","4",undefined,"2026-11")
 add("AWS","web-02","Compute","60",undefined,"2026-11")
 add("Azure","kr-ops","Storage","12000",undefined,"2026-12","KRW")
 const rules:Rule[]=[0,2,3,4].map(i=>({id:"auto"+i,mode:rows[i].tag?"tag":"scope",scope:rows[i].scope,product:rows[i].product,row:rows[i].id,currency:"USD",start:"2026-01",reason:rows[i].tag||rows[i].label,target:i<3?"web":"data",tag:rows[i].tag}))
 const data:Data={snapshot:"demo",revision:0,rows,rules,services:[
 {id:"web",name:"Checkout",owner:"Commerce",center:"CC-10",start:"2026-01",end:""},
 {id:"data",name:"Analytics",owner:"Data",center:"CC-20",start:"2026-01",end:""}]}
 return data
}
